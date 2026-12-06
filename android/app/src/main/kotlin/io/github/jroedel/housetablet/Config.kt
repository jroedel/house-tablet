package io.github.jroedel.housetablet

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.security.keystore.KeyGenParameterSpec
import android.security.keystore.KeyProperties
import android.util.Log
import org.json.JSONObject
import java.io.File
import java.security.KeyStore
import javax.crypto.Cipher
import javax.crypto.KeyGenerator
import javax.crypto.SecretKey
import javax.crypto.spec.GCMParameterSpec

/**
 * The tablet's configuration: what it knows about its house and its updates
 * that is not in the code (CLAUDE.md, "This repository is public"; docs/11).
 *
 * One JSON object in files/config/config.bin, encrypted with AES-GCM under a
 * key that lives in the Android Keystore and never leaves it, so the file is
 * no use copied off the tablet. Today it holds only the update address (for
 * the emulator test, docs/13); Home Assistant's address and token join it
 * later, which is why it is encrypted already.
 */
object Config {
    private const val TAG = "HouseConfig"
    private const val ALIAS = "house-tablet-config"
    private const val IV_BYTES = 12

    /** Settings the shell knows. Anything else sent is ignored and logged. */
    const val UPDATE_API = "update_api"

    private val known = setOf(UPDATE_API)

    private fun file(context: Context) = File(context.filesDir, "config/config.bin")

    @Synchronized
    fun read(context: Context): JSONObject {
        val f = file(context)
        if (!f.exists()) return JSONObject()

        return try {
            val bytes = f.readBytes()
            val cipher = Cipher.getInstance("AES/GCM/NoPadding")
            cipher.init(Cipher.DECRYPT_MODE, key(), GCMParameterSpec(128, bytes, 0, IV_BYTES))
            JSONObject(String(cipher.doFinal(bytes, IV_BYTES, bytes.size - IV_BYTES), Charsets.UTF_8))
        } catch (e: Exception) {
            // A file the key can't open (a key lost with a restore, a file
            // copied from another tablet) is no configuration at all, said
            // so in the log, rather than a crash on the kitchen wall.
            Log.e(TAG, "the configuration can't be read; using none: $e")
            JSONObject()
        }
    }

    @Synchronized
    fun write(context: Context, config: JSONObject) {
        val cipher = Cipher.getInstance("AES/GCM/NoPadding")
        cipher.init(Cipher.ENCRYPT_MODE, key())
        val sealed = cipher.iv + cipher.doFinal(config.toString().toByteArray(Charsets.UTF_8))

        // Written beside, then renamed over: a power cut mid-write leaves the
        // old configuration, never half of the new one.
        val f = file(context)
        f.parentFile?.mkdirs()
        val tmp = File(f.parentFile, f.name + ".tmp")
        tmp.writeBytes(sealed)
        check(tmp.renameTo(f)) { "could not replace ${f.name}" }
    }

    private fun key(): SecretKey {
        val store = KeyStore.getInstance("AndroidKeyStore").apply { load(null) }
        (store.getKey(ALIAS, null) as SecretKey?)?.let { return it }

        return KeyGenerator.getInstance(KeyProperties.KEY_ALGORITHM_AES, "AndroidKeyStore").run {
            init(
                KeyGenParameterSpec.Builder(ALIAS, KeyProperties.PURPOSE_ENCRYPT or KeyProperties.PURPOSE_DECRYPT)
                    .setBlockModes(KeyProperties.BLOCK_MODE_GCM)
                    .setEncryptionPaddings(KeyProperties.ENCRYPTION_PADDING_NONE)
                    .setKeySize(256)
                    .build(),
            )
            generateKey()
        }
    }

    /**
     * Receives configuration over adb, and only over adb (docs/11):
     *
     *     adb shell am broadcast -a io.github.jroedel.housetablet.CONFIG \
     *         -n io.github.jroedel.housetablet/.Config\$Receiver \
     *         --es update_api http://127.0.0.1:8787 --ez check true
     *
     * The manifest guards it with android.permission.DUMP, which adb's shell
     * holds and no app installed on the tablet can be granted, so nothing on
     * the tablet can change where it updates from or, later, which Home
     * Assistant it talks to. `--es clear <name>` removes a setting; `--ez
     * check true` asks the updater to look now rather than within five
     * minutes. Values are never logged: later ones will be credentials.
     */
    class Receiver : BroadcastReceiver() {
        override fun onReceive(context: Context, intent: Intent) {
            val extras = intent.extras ?: return
            val config = read(context)
            val changed = mutableListOf<String>()

            for (name in extras.keySet()) {
                when (name) {
                    "check" -> {}
                    "clear" -> extras.getString(name)?.let { config.remove(it); changed += "-$it" }
                    in known -> { config.put(name, extras.getString(name)); changed += name }
                    else -> Log.w(TAG, "ignored a setting the app doesn't know: $name")
                }
            }

            if (changed.isNotEmpty()) {
                write(context, config)
                Log.i(TAG, "configuration changed: ${changed.joinToString()}")
            }

            if (intent.getBooleanExtra("check", false)) Updater.checkNow(context)
        }
    }
}
