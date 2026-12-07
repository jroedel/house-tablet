package io.github.jroedel.housetablet

import android.annotation.SuppressLint
import android.app.Activity
import android.app.ActivityManager
import android.content.Context
import android.content.Intent
import android.graphics.Color
import android.net.Uri
import android.os.Bundle
import android.os.Handler
import android.os.Looper
import android.os.SystemClock
import android.text.SpannableStringBuilder
import android.text.Spanned
import android.text.style.RelativeSizeSpan
import android.util.Log
import android.view.Gravity
import android.view.MotionEvent
import android.view.View
import android.view.WindowInsets
import android.view.WindowInsetsController
import android.webkit.RenderProcessGoneDetail
import android.webkit.WebResourceError
import android.webkit.WebResourceRequest
import android.webkit.WebResourceResponse
import android.webkit.WebSettings
import android.webkit.WebView
import android.webkit.WebViewClient
import android.widget.TextView
import android.window.OnBackInvokedDispatcher
import io.github.jroedel.housetablet.core.mobile.Mobile
import io.github.jroedel.housetablet.core.mobile.Options
import java.io.ByteArrayInputStream
import java.io.File
import java.util.TimeZone

/**
 * The only screen: the Go core's pages in a full-screen WebView
 * (docs/02-architecture.md).
 *
 * It starts the core (mobile.Start), opens the WebView at the launch address
 * the core hands back, and keeps the WebView on the core's own
 * http://127.0.0.1:{port} and nowhere else. If the core won't start, or its
 * page won't load, it shows the plain fallback screen instead: the updater
 * (a later PR) keeps looking for the release that fixes it.
 */
class MainActivity : Activity() {
    private var web: WebView? = null
    private var port = -1

    // The way out (WayOut): the corner held, and the press after it kept
    // from the page.
    private val main = Handler(Looper.getMainLooper())
    private val held = Runnable { cornerHeld() }
    private var holding = false
    private var swallowing = false

    override fun onCreate(savedInstanceState: Bundle?) {
        super.onCreate(savedInstanceState)

        Kiosk.apply(this)

        // The screen comes on whenever this is launched (Screen.wake: its
        // hours beginning, an Urgent at night). Launched for another reason
        // at night (a restart after an update), it comes on too, and the
        // night's short timeout turns it off again within the minute.
        // (API 27)
        setTurnScreenOn(true)
        setShowWhenLocked(true)

        // Back does nothing: there is nowhere to go back to. (Registered,
        // with enableOnBackInvokedCallback in the manifest, because on
        // Android 13 that is the only back handling that is not deprecated.)
        onBackInvokedDispatcher.registerOnBackInvokedCallback(OnBackInvokedDispatcher.PRIORITY_DEFAULT) {}

        window.decorView.setBackgroundColor(SHRINE_BLUE)
        if (intent.getBooleanExtra(EXTRA_RESTART_CORE, false)) restartCoreHere() else startCore()
    }

    // The kiosk can't be stopped from adb (Android brings the home app
    // straight back), so the debug switch also reaches a running screen.
    override fun onNewIntent(intent: Intent) {
        super.onNewIntent(intent)
        if (BuildConfig.DEBUG && intent.getBooleanExtra(EXTRA_FAIL, false)) fallback("told to fail, for testing")

        // The core's settings changed (Config.Receiver): stop it, which waits
        // for requests in flight, and start it again with them. The page
        // reloads with the new core's token.
        if (intent.getBooleanExtra(EXTRA_RESTART_CORE, false)) restartCoreHere()
    }

    /** Stops the core (off the main thread: it waits for requests), then starts it. */
    private fun restartCoreHere() {
        Thread {
            Mobile.stop()
            runOnUiThread { startCore() }
        }.start()
    }

    // Any touch: the updater waits for a quiet minute before installing.
    override fun onUserInteraction() {
        super.onUserInteraction()
        Updater.touched()
    }

    override fun onResume() {
        super.onResume()
        fullScreen()
        pin()
    }

    override fun onDestroy() {
        // The core is the process's, not this activity's: a new activity
        // (Android may recreate this one) asks it for a fresh token.
        web?.destroy()
        web = null
        super.onDestroy()
    }

    /** Lock task, once Device Owner allows it (Kiosk.apply), unless the way out is open. */
    private fun pin() {
        if (!Kiosk.isOwner(this) || WayOut.isOpen()) return
        if (getSystemService(ActivityManager::class.java).lockTaskModeState == ActivityManager.LOCK_TASK_MODE_NONE) {
            startLockTask()
        }
    }

    private fun fullScreen() {
        window.insetsController?.apply {
            hide(WindowInsets.Type.systemBars())
            systemBarsBehavior = WindowInsetsController.BEHAVIOR_SHOW_TRANSIENT_BARS_BY_SWIPE
        }
    }

    /**
     * Starts the core off the main thread (it binds a socket and parses its
     * templates), then shows its page, or the fallback.
     */
    private fun startCore() {
        // A debug build can be told to fail, so the fallback screen can be
        // seen without breaking the core: `am start ... --ez fail true`.
        if (BuildConfig.DEBUG && intent.getBooleanExtra(EXTRA_FAIL, false)) {
            fallback("told to fail, for testing")
            return
        }

        val config = Config.read(this)
        val options = Options().apply {
            configDir = File(filesDir, "config").apply { mkdirs() }.path
            dataDir = File(filesDir, "core").apply { mkdirs() }.path
            version = BuildConfig.VERSION_NAME
            timeZone = TimeZone.getDefault().id

            // Home Assistant and the house (docs/07, docs/11). Empty until
            // provisioning puts them on; the core then says "Not connected
            // yet", which is true.
            hassURL = config.optString(Config.HA_URL)
            hassToken = config.optString(Config.HA_TOKEN)
            house = config.optString(Config.HOUSE)
        }

        Thread {
            val started = runCatching {
                val session = Mobile.start(options)
                check(Mobile.healthy()) { "the core started but does not answer" }
                session
            }

            // The first start of a version the updater installed decides
            // whether that update was good (docs/12, "Probation").
            Updater.Bad.afterStart(this, BuildConfig.VERSION_NAME, started.isSuccess)

            runOnUiThread {
                started.fold(
                    onSuccess = { show(it.port().toInt(), it.openURL()) },
                    onFailure = { fallback("the core did not start: $it") },
                )
            }
        }.start()
    }

    // JavaScript is the page's own: one ES module served by the core on
    // 127.0.0.1, which keeps the clock (and, later, the screens) current. The
    // WebView reaches nothing else (ours(), below, and the core's
    // Content-Security-Policy), so there is no other script it could run.
    @SuppressLint("SetJavaScriptEnabled")
    private fun show(port: Int, openURL: String) {
        if (isFinishing || isDestroyed) return
        this.port = port

        val w = WebView(this)
        w.settings.apply {
            javaScriptEnabled = true
            allowFileAccess = false
            allowContentAccess = false
            domStorageEnabled = false
            setSupportZoom(false)
            builtInZoomControls = false
            mixedContentMode = WebSettings.MIXED_CONTENT_NEVER_ALLOW
            // Safe Browsing checks addresses with Google; this WebView only
            // ever loads 127.0.0.1.
            safeBrowsingEnabled = false
        }

        // A long press is the way out of the kiosk (WayOut, docs/04), not a
        // text-selection menu.
        w.isLongClickable = false
        w.setOnLongClickListener { true }
        w.isHapticFeedbackEnabled = false
        w.overScrollMode = View.OVER_SCROLL_NEVER
        w.setBackgroundColor(SHRINE_BLUE)

        w.webViewClient = object : WebViewClient() {
            override fun shouldOverrideUrlLoading(view: WebView, request: WebResourceRequest): Boolean {
                val ok = ours(request.url)
                if (!ok) Log.w(TAG, "refused to navigate off the core: ${request.url.host}")
                return !ok
            }

            override fun shouldInterceptRequest(view: WebView, request: WebResourceRequest): WebResourceResponse? {
                if (ours(request.url)) return null
                Log.w(TAG, "refused a request off the core: ${request.url.host}")
                return WebResourceResponse("text/plain", "utf-8", 403, "Forbidden", emptyMap(), ByteArrayInputStream(ByteArray(0)))
            }

            override fun onReceivedError(view: WebView, request: WebResourceRequest, error: WebResourceError) {
                if (request.isForMainFrame) fallback("the page did not load: ${error.description}")
            }

            // The WebView's renderer died (it does, under memory pressure):
            // a new WebView, with a fresh token from the core still running.
            override fun onRenderProcessGone(view: WebView, detail: RenderProcessGoneDetail): Boolean {
                Log.w(TAG, "the WebView's renderer stopped; starting it again")
                web?.destroy()
                web = null
                startCore()
                return true
            }
        }

        web?.destroy()
        web = w
        setContentView(w)
        w.loadUrl(openURL)
    }

    /**
     * Watches for the corner held for five seconds (WayOut), on whatever is
     * showing, the fallback screen included. Until then every touch goes to
     * the page as usual; once it fires, the page is told its press was
     * cancelled, so letting go doesn't tap what was under the finger.
     */
    override fun dispatchTouchEvent(ev: MotionEvent): Boolean {
        if (swallowing) {
            if (ev.actionMasked == MotionEvent.ACTION_UP || ev.actionMasked == MotionEvent.ACTION_CANCEL) swallowing = false
            return true
        }

        when (ev.actionMasked) {
            MotionEvent.ACTION_DOWN -> if (inCorner(ev)) {
                holding = true
                main.postDelayed(held, WayOut.HOLD_MS)
            }
            MotionEvent.ACTION_MOVE -> if (holding && !inCorner(ev)) stopHolding()
            MotionEvent.ACTION_UP, MotionEvent.ACTION_CANCEL, MotionEvent.ACTION_POINTER_DOWN -> stopHolding()
        }
        return super.dispatchTouchEvent(ev)
    }

    private fun inCorner(ev: MotionEvent): Boolean {
        val size = WayOut.CORNER_DP * resources.displayMetrics.density
        val view = window.decorView
        return ev.x >= view.width - size && ev.y >= view.height - size
    }

    private fun stopHolding() {
        holding = false
        main.removeCallbacks(held)
    }

    private fun cornerHeld() {
        holding = false
        swallowing = true

        val now = SystemClock.uptimeMillis()
        val cancel = MotionEvent.obtain(now, now, MotionEvent.ACTION_CANCEL, 0f, 0f, 0)
        super.dispatchTouchEvent(cancel)
        cancel.recycle()

        WayOut.ask(this)
    }

    /** Only the core's own address: http, 127.0.0.1, its port. */
    private fun ours(url: Uri): Boolean = url.scheme == "http" && url.host == "127.0.0.1" && url.port == port

    /** The plain screen for when the core can't be shown (docs/02). */
    private fun fallback(why: String) {
        Log.e(TAG, "fallback screen: $why")
        if (isFinishing || isDestroyed) return

        web?.destroy()
        web = null

        setContentView(
            TextView(this).apply {
                // The version, small, so a Father can read it to Jeff
                // (docs/12, open question 3).
                text = SpannableStringBuilder(getString(R.string.fallback)).append(
                    "\n\nVersion ${BuildConfig.VERSION_NAME}",
                    RelativeSizeSpan(0.45f),
                    Spanned.SPAN_EXCLUSIVE_EXCLUSIVE,
                )
                textSize = 40f
                setTextColor(Color.WHITE)
                setBackgroundColor(SHRINE_BLUE)
                gravity = Gravity.CENTER
            },
        )
    }

    companion object {
        private const val TAG = "HouseShell"
        private const val EXTRA_FAIL = "fail"
        private const val EXTRA_RESTART_CORE = "restart_core"

        /**
         * Restarts the core with the configuration as it now is. The
         * activity is singleTask, so this reaches the running one (its
         * onNewIntent); if none is running, the new one starts the core
         * itself. A Device Owner may start an activity from the background.
         */
        fun restartCore(context: Context) {
            context.startActivity(
                Intent(context, MainActivity::class.java)
                    .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK)
                    .putExtra(EXTRA_RESTART_CORE, true),
            )
        }

        /** The brand's Shrine blue (docs/06): no white flash before the page. */
        private val SHRINE_BLUE = Color.rgb(0x29, 0x38, 0x96)
    }
}
