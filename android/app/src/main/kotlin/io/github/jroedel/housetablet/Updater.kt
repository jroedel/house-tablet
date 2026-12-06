package io.github.jroedel.housetablet

import android.app.PendingIntent
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.pm.PackageInfo
import android.content.pm.PackageInstaller
import android.content.pm.PackageManager
import android.os.Build
import android.os.SystemClock
import android.util.Log
import org.json.JSONObject
import java.io.File
import java.net.HttpURLConnection
import java.net.URL
import java.security.MessageDigest
import java.util.concurrent.Executors
import java.util.concurrent.TimeUnit

/**
 * The app updating itself from this repository's GitHub releases
 * (docs/12-install-and-update.md, "Updating itself").
 *
 * It lives in the shell, not the Go core, so that it still works when the
 * core doesn't (docs/02, "The updater lives in the shell"): a release that
 * breaks the core is fixed by the next one, and only this can fetch it.
 * Hence it is small, and every step that refuses says why in the log, as a
 * "refused:" line the update test reads (scripts/update-e2e).
 *
 *  1. Ask GitHub for the latest release, every five minutes and at start,
 *     with the last answer's ETag, so an unchanged release costs a 304.
 *  2. Take it only if it is published (not a draft, not a pre-release), its
 *     tag a strict vX.Y.Z, and newer than this app: X*10000 + Y*100 + Z above
 *     our own versionCode, the same sum the build makes (android/app).
 *  3. Download its SHA256SUMS and the APK for this tablet's processor, and
 *     check the APK's SHA-256 against it.
 *  4. Check the APK is this app, at that version, signed with this app's
 *     own key. (Android checks the key again when installing; checking first
 *     means a wrong APK is refused with a reason, not a code.)
 *  5. Wait until nobody has touched the screen for a minute.
 *  6. Install it through PackageInstaller, which asks no one, the app being
 *     Device Owner. Android stops the app; Restart starts it again, and
 *     MainActivity reports whether the new version's core is healthy.
 */
object Updater {
    private const val TAG = "HouseUpdater"
    private const val REPO = "jroedel/house-tablet"
    const val GITHUB_API = "https://api.github.com"

    private val interval = TimeUnit.MINUTES.toMillis(5)
    private val quiet = TimeUnit.MINUTES.toMillis(1)

    // GitHub allows 60 requests an hour without a key, per address, shared
    // by everything behind the router (docs/12). Twelve an hour is ours; on a
    // 403 or 429 we wait as long as we're told, or half an hour.
    private val backOff = TimeUnit.MINUTES.toMillis(30)

    private val thread = Executors.newSingleThreadScheduledExecutor { Thread(it, "updater") }

    @Volatile private var lastTouch = 0L
    @Volatile private var started = false
    private var etag: String? = null
    private var notBefore = 0L

    /** Starts checking: soon, then every five minutes. Once per process. */
    @Synchronized
    fun start(context: Context) {
        if (started) return
        started = true

        val app = context.applicationContext
        thread.scheduleWithFixedDelay({ run(app, force = false) }, 20_000, interval, TimeUnit.MILLISECONDS)
    }

    /** Checks now, ignoring the ETag and any back-off: asked for over adb. */
    fun checkNow(context: Context) {
        val app = context.applicationContext
        thread.execute { run(app, force = true) }
    }

    /** The screen was touched: no installing for a minute (docs/12). */
    fun touched() {
        lastTouch = SystemClock.elapsedRealtime()
    }

    private fun run(app: Context, force: Boolean) {
        try {
            check(app, force)
        } catch (e: Exception) {
            // The network, GitHub, a half-written download: try again at the
            // next check. Nothing here may take the updater down with it.
            Log.w(TAG, "check failed: $e")
        }
    }

    private fun check(app: Context, force: Boolean) {
        val now = SystemClock.elapsedRealtime()
        if (!force && now < notBefore) return

        val api = Config.read(app).optString(Config.UPDATE_API, GITHUB_API).trimEnd('/')
        val conn = open("$api/repos/$REPO/releases/latest")
        conn.setRequestProperty("Accept", "application/vnd.github+json")
        if (!force) etag?.let { conn.setRequestProperty("If-None-Match", it) }

        when (val code = conn.responseCode) {
            HttpURLConnection.HTTP_NOT_MODIFIED -> return
            HttpURLConnection.HTTP_OK -> {}
            403, 429 -> {
                val wait = conn.getHeaderField("Retry-After")?.toLongOrNull()?.let { TimeUnit.SECONDS.toMillis(it) } ?: backOff
                notBefore = now + wait
                Log.w(TAG, "GitHub answered $code; waiting ${wait / 1000} s")
                return
            }
            else -> {
                Log.w(TAG, "GitHub answered $code")
                return
            }
        }

        val release = JSONObject(conn.inputStream.bufferedReader().use { it.readText() })
        etag = conn.getHeaderField("ETag")
        consider(app, release)
    }

    private fun consider(app: Context, release: JSONObject) {
        val tag = release.optString("tag_name")

        if (release.optBoolean("draft") || release.optBoolean("prerelease")) {
            return refuse("$tag is a draft or a pre-release")
        }

        val code = versionCode(tag) ?: return refuse("$tag is not a strict vX.Y.Z")
        val mine = own(app)
        if (code <= mine.longVersionCode) {
            if (code < mine.longVersionCode) refuse("$tag is not newer than ${mine.versionName}")
            return
        }

        if (tag in Bad.read(app)) return refuse("$tag was installed once and its core was not healthy")

        val abi = Build.SUPPORTED_ABIS.first()
        val apkName = "house-tablet-$tag-$abi.apk"
        val assets = release.optJSONArray("assets") ?: return refuse("$tag has no files")
        val urls = (0 until assets.length()).associate { i ->
            assets.getJSONObject(i).let { it.optString("name") to it.optString("browser_download_url") }
        }

        val sumsUrl = urls["SHA256SUMS"] ?: return refuse("$tag has no SHA256SUMS")
        val apkUrl = urls[apkName] ?: return refuse("$tag has no $apkName")

        val expected = open(sumsUrl).inputStream.bufferedReader().useLines { lines ->
            lines.map { it.trim().split(Regex("\\s+"), limit = 2) }
                .firstOrNull { it.size == 2 && it[1].trimStart('*') == apkName }?.get(0)?.lowercase()
        } ?: return refuse("$tag's SHA256SUMS does not list $apkName")

        val dir = File(app.filesDir, "update").apply { mkdirs() }
        dir.listFiles()?.forEach { it.delete() }
        val apk = File(dir, apkName)
        val got = download(apkUrl, apk)

        if (got != expected) {
            apk.delete()
            return refuse("$apkName does not match SHA256SUMS")
        }

        val pm = app.packageManager
        val archive = pm.getPackageArchiveInfo(apk.path, PackageManager.GET_SIGNING_CERTIFICATES)
        when {
            archive == null -> { apk.delete(); return refuse("$apkName is not an APK Android can read") }
            archive.packageName != app.packageName -> { apk.delete(); return refuse("$apkName is another app, ${archive.packageName}") }
            archive.longVersionCode != code -> { apk.delete(); return refuse("$apkName is versionCode ${archive.longVersionCode}, not $code") }
            signers(archive) != signers(mine) -> { apk.delete(); return refuse("$apkName is signed by another key") }
        }

        // The quiet minute: never under a finger, never in the middle of
        // marking a job done (docs/12, open question 2).
        while (SystemClock.elapsedRealtime() - lastTouch < quiet) Thread.sleep(5_000)

        Log.i(TAG, "installing $tag over ${mine.versionName}")
        Bad.pending(app, tag)
        install(app, apk)
    }

    /** X*10000 + Y*100 + Z for a strict vX.Y.Z, as android/app/build.gradle.kts makes it. */
    fun versionCode(tag: String): Long? {
        val m = Regex("""^v(\d+)\.(\d+)\.(\d+)$""").matchEntire(tag) ?: return null
        val (x, y, z) = m.destructured
        if (y.toInt() >= 100 || z.toInt() >= 100) return null
        return x.toLong() * 10000 + y.toLong() * 100 + z.toLong()
    }

    private fun own(app: Context): PackageInfo =
        app.packageManager.getPackageInfo(app.packageName, PackageManager.GET_SIGNING_CERTIFICATES)

    /** The SHA-256 of each certificate the APK is signed with. */
    private fun signers(info: PackageInfo): Set<String> =
        info.signingInfo?.apkContentsSigners.orEmpty().map { hex(sha256(it.toByteArray())) }.toSet()

    private fun refuse(why: String) {
        Log.w(TAG, "refused: $why")
    }

    private fun open(url: String): HttpURLConnection =
        (URL(url).openConnection() as HttpURLConnection).apply {
            connectTimeout = 15_000
            readTimeout = 60_000
            instanceFollowRedirects = true // GitHub's downloads redirect to its file store
            setRequestProperty("User-Agent", "house-tablet-updater")
        }

    /** Downloads to file, answering the SHA-256 of what was written. */
    private fun download(url: String, file: File): String {
        val digest = MessageDigest.getInstance("SHA-256")
        val conn = open(url)
        check(conn.responseCode == HttpURLConnection.HTTP_OK) { "download answered ${conn.responseCode}" }

        conn.inputStream.use { input ->
            file.outputStream().use { output ->
                val buf = ByteArray(64 * 1024)
                while (true) {
                    val n = input.read(buf)
                    if (n < 0) break
                    digest.update(buf, 0, n)
                    output.write(buf, 0, n)
                }
            }
        }

        return hex(digest.digest())
    }

    private fun install(app: Context, apk: File) {
        val installer = app.packageManager.packageInstaller
        val params = PackageInstaller.SessionParams(PackageInstaller.SessionParams.MODE_FULL_INSTALL).apply {
            setAppPackageName(app.packageName)
            setRequireUserAction(PackageInstaller.SessionParams.USER_ACTION_NOT_REQUIRED)
        }

        val id = installer.createSession(params)
        installer.openSession(id).use { session ->
            apk.inputStream().use { input ->
                session.openWrite("base.apk", 0, apk.length()).use { output ->
                    input.copyTo(output)
                    session.fsync(output)
                }
            }

            val done = Intent(app, Installed::class.java)
            val pending = PendingIntent.getBroadcast(app, id, done, PendingIntent.FLAG_MUTABLE or PendingIntent.FLAG_UPDATE_CURRENT)
            session.commit(pending.intentSender)
        }
    }

    /** What PackageInstaller said. On success Android stops the app first. */
    class Installed : BroadcastReceiver() {
        override fun onReceive(context: Context, intent: Intent) {
            val status = intent.getIntExtra(PackageInstaller.EXTRA_STATUS, PackageInstaller.STATUS_FAILURE)
            val message = intent.getStringExtra(PackageInstaller.EXTRA_STATUS_MESSAGE)

            if (status == PackageInstaller.STATUS_SUCCESS) {
                Log.i(TAG, "installed: $message")
            } else {
                // STATUS_PENDING_USER_ACTION would mean Android wants a tap,
                // which a Device Owner's install never should: worth a line.
                Log.e(TAG, "install failed ($status): $message")
                Bad.clearPending(context)
            }
        }
    }

    /**
     * Versions that came up with a core that was not healthy (docs/12,
     * "Probation"): recorded so the fallback screen can say which, and so
     * the updater never fetches one again. Kept as two small files in
     * files/update-state/, beside (not in) the downloads, which are cleared.
     */
    object Bad {
        private fun dir(context: Context) = File(context.filesDir, "update-state").apply { mkdirs() }

        fun read(context: Context): Set<String> =
            File(dir(context), "bad").takeIf { it.exists() }?.readLines()?.filter { it.isNotBlank() }?.toSet().orEmpty()

        fun pending(context: Context, tag: String) = File(dir(context), "pending").writeText(tag)

        fun clearPending(context: Context) {
            File(dir(context), "pending").delete()
        }

        /**
         * Called by MainActivity once the core has started or failed to: if
         * this start is the first of a version the updater installed, it was
         * a good update or a bad one.
         */
        fun afterStart(context: Context, version: String, healthy: Boolean) {
            val pending = File(dir(context), "pending")
            if (!pending.exists() || pending.readText() != version) return
            pending.delete()

            if (healthy) {
                Log.i(TAG, "updated to $version; the core is healthy")
            } else {
                Log.e(TAG, "updated to $version; the core is not healthy: recorded as bad")
                File(dir(context), "bad").appendText("$version\n")
            }
        }
    }

    private fun sha256(b: ByteArray) = MessageDigest.getInstance("SHA-256").digest(b)

    private fun hex(b: ByteArray) = b.joinToString("") { "%02x".format(it) }
}
