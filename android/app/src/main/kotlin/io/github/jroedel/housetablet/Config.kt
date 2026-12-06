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
 * no use copied off the tablet. It holds the update address (for the
 * emulator test, docs/13), Home Assistant's address and the tablet's token
 * (docs/07, docs/11), the house's own description for the screens, the
 * screen's hours (docs/03) and the kiosk's PIN (docs/04).
 */
object Config {
    private const val TAG = "HouseConfig"
    private const val ALIAS = "house-tablet-config"
    private const val IV_BYTES = 12

    /** Settings the shell knows. Anything else sent is ignored and logged. */
    const val UPDATE_API = "update_api"

    /** Home Assistant's address, http:// or https:// (docs/07, open question 2). */
    const val HA_URL = "ha_url"

    /** The tablet's own long-lived token (docs/11, HOMEASSISTANT_TABLET_TOKEN). */
    const val HA_TOKEN = "ha_token"

    /**
     * The house, as the screens need it: a JSON object naming its entities
     * and rates (docs/11, "Configuration, beside the credentials"). The core
     * reads it; the shell only checks that it is a JSON object.
     */
    const val HOUSE = "house"

    /** When the screen comes on and goes off, "HH:MM" (docs/03, question 5). */
    const val SCREEN_ON = "screen_on"
    const val SCREEN_OFF = "screen_off"

    /** The PIN that opens the way out of the kiosk (docs/04). */
    const val KIOSK_PIN = "kiosk_pin"

    /** The settings the Go core is given at start: a change to one restarts it. */
    val forCore = setOf(HA_URL, HA_TOKEN, HOUSE)

    private val known = setOf(UPDATE_API, HA_URL, HA_TOKEN, HOUSE, SCREEN_ON, SCREEN_OFF, KIOSK_PIN)

    /**
     * Why a value can't be taken, or null if it can. Checked as it arrives,
     * so a typo over adb is refused with a reason in the log, never stored
     * to fail later on the wall. The reason never repeats the value: some
     * are credentials.
     */
    fun refusal(name: String, value: String): String? = when (name) {
        UPDATE_API, HA_URL ->
            if (Regex("""^https?://[^\s/]+(/\S*)?$""").matches(value)) null else "not an http:// or https:// address"
        HA_TOKEN -> if (value.isNotBlank() && value.none { it.isWhitespace() }) null else "empty, or has spaces"
        HOUSE -> if (runCatching { JSONObject(value) }.isSuccess) null else "not a JSON object"
        SCREEN_ON, SCREEN_OFF -> if (hhmm(value) != null) null else "not a time as HH:MM"
        KIOSK_PIN -> if (Regex("""^\d{4,8}$""").matches(value)) null else "not 4 to 8 digits"
        else -> null
    }

    /** "09:00" as minutes after midnight, or null. */
    fun hhmm(value: String): Int? {
        val m = Regex("""^([01]\d|2[0-3]):([0-5]\d)$""").matchEntire(value) ?: return null
        return m.groupValues[1].toInt() * 60 + m.groupValues[2].toInt()
    }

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
     * the tablet can change where it updates from, which Home Assistant it
     * talks to, or its PIN. `--es wifi_ssid <name> --es wifi_psk <password>`
     * joins a Wi-Fi network (Wifi.kt), kept by Android and not here.
     * `--es clear <name>` removes a setting; `--ez
     * check true` asks the updater to look now rather than within five
     * minutes. Values are never logged: some are credentials. A change to a
     * setting the core is given restarts the core with it.
     */
    class Receiver : BroadcastReceiver() {
        override fun onReceive(context: Context, intent: Intent) {
            val extras = intent.extras ?: return
            val config = read(context)
            val changed = mutableListOf<String>()

            for (name in extras.keySet()) {
                when (name) {
                    "check" -> {}
                    Wifi.SSID, Wifi.PSK -> {} // after the loop: never stored
                    "clear" -> extras.getString(name)?.let { config.remove(it); changed += "-$it" }
                    in known -> {
                        val value = extras.getString(name).orEmpty()
                        val why = refusal(name, value)
                        if (why != null) {
                            Log.w(TAG, "refused $name: $why")
                        } else {
                            config.put(name, value)
                            changed += name
                        }
                    }
                    else -> Log.w(TAG, "ignored a setting the app doesn't know: $name")
                }
            }

            if (changed.isNotEmpty()) {
                write(context, config)
                Log.i(TAG, "configuration changed: ${changed.joinToString()}")

                if (changed.any { it.removePrefix("-") in forCore }) MainActivity.restartCore(context)
                if (changed.any { it.removePrefix("-") in setOf(SCREEN_ON, SCREEN_OFF) }) Screen.hoursChanged()
            }

            if (extras.containsKey(Wifi.SSID) || extras.containsKey(Wifi.PSK)) {
                val ssid = extras.getString(Wifi.SSID)
                val psk = extras.getString(Wifi.PSK)
                val why = Wifi.refusal(ssid, psk)
                if (why != null) Log.w(TAG, "refused wifi: $why") else Wifi.join(context, ssid!!, psk!!)
            }

            if (intent.getBooleanExtra("check", false)) Updater.checkNow(context)
        }
    }
}
