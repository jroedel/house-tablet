package io.github.jroedel.housetablet

import android.app.Activity
import android.app.ActivityManager
import android.app.AlertDialog
import android.content.Context
import android.content.Intent
import android.os.Handler
import android.os.Looper
import android.os.SystemClock
import android.provider.Settings
import android.text.InputFilter
import android.text.InputType
import android.util.Log
import android.view.WindowManager
import android.widget.EditText
import android.widget.Toast
import java.security.MessageDigest

/**
 * The way out of the kiosk (docs/04, "Getting back in"): five seconds'
 * press on the screen's bottom-right corner asks for the PIN (`kiosk_pin`,
 * known to Jeff and the maintainers); the right one ends lock task and
 * opens Android's Settings for fifteen minutes, so the Wi-Fi can be fixed
 * without a cable, and then the kiosk comes back by itself.
 *
 * The bottom-right corner, because nothing there is a thing to press on
 * Home or Alerts, and the corner is the same spot on every screen and on
 * the fallback screen: one place to remember. On Maintenance a Done button
 * can scroll under it; a press there shorter than five seconds opens that
 * job's "Done when?" sheet, which still asks before recording anything,
 * and a full hold cancels the press, so nothing is tapped.
 *
 * It was the top-right corner first, chosen because the clock is there on
 * every screen behind Home. On the wall (6 Dec 2026) that put it over the
 * right end of Home's "to see to" button, which opens Alerts: a press a
 * little to the left, or let go too soon, opened Alerts instead, and the
 * way out couldn't be found. Jeff moved it.
 *
 * In the shell, not the core, so a core that won't start doesn't lock
 * anyone out.
 *
 * No PIN set: no way out, said in the log. Five wrong in a row: five
 * minutes before the next try, so a curious finger can't walk through the
 * four-digit PINs. The PIN is never logged.
 */
object WayOut {
    private const val TAG = "HouseWayOut"

    /** How long the corner is pressed, and how big it is. */
    const val HOLD_MS = 5_000L
    const val CORNER_DP = 120

    private const val OPEN_MS = 15 * 60_000L
    private const val TRIES = 5
    private const val LOCKOUT_MS = 5 * 60_000L

    private val main = Handler(Looper.getMainLooper())
    private var openUntil = 0L
    private var wrong = 0
    private var lockedUntil = 0L

    /** Whether the kiosk is open: the activity doesn't pin itself again. */
    fun isOpen(): Boolean = SystemClock.elapsedRealtime() < openUntil

    /** Asks for the PIN, over whatever is on the screen. */
    fun ask(activity: Activity) {
        val pin = Config.read(activity).optString(Config.KIOSK_PIN)
        if (pin.isEmpty()) {
            Log.w(TAG, "the corner was held, but no PIN is set: the way out is closed")
            return
        }
        if (SystemClock.elapsedRealtime() < lockedUntil) {
            Toast.makeText(activity, R.string.way_out_wait, Toast.LENGTH_LONG).show()
            return
        }

        val field = EditText(activity).apply {
            inputType = InputType.TYPE_CLASS_NUMBER or InputType.TYPE_NUMBER_VARIATION_PASSWORD
            filters = arrayOf(InputFilter.LengthFilter(8))
            textSize = 28f
        }

        val dialog = AlertDialog.Builder(activity)
            .setTitle(R.string.way_out_title)
            .setView(field)
            .setPositiveButton(R.string.way_out_open) { _, _ -> tried(activity, field.text.toString(), pin) }
            .setNegativeButton(android.R.string.cancel, null)
            .create()
        dialog.window?.setSoftInputMode(WindowManager.LayoutParams.SOFT_INPUT_STATE_ALWAYS_VISIBLE)
        dialog.show()
        field.requestFocus()
    }

    private fun tried(activity: Activity, given: String, pin: String) {
        // Compared in constant time, though only a finger is guessing.
        if (!MessageDigest.isEqual(given.toByteArray(), pin.toByteArray())) {
            wrong++
            Log.w(TAG, "a wrong PIN ($wrong in a row)")
            if (wrong >= TRIES) {
                wrong = 0
                lockedUntil = SystemClock.elapsedRealtime() + LOCKOUT_MS
            }
            Toast.makeText(activity, R.string.way_out_wrong, Toast.LENGTH_LONG).show()
            return
        }

        wrong = 0
        openUntil = SystemClock.elapsedRealtime() + OPEN_MS
        Log.i(TAG, "the kiosk is open for fifteen minutes")

        val app = activity.applicationContext
        main.removeCallbacksAndMessages(null)
        if (Kiosk.isOwner(activity)) activity.stopLockTask()
        openSettings(app, 30)
        main.postDelayed({ close(app) }, OPEN_MS)
    }

    /**
     * Settings, once lock task has really ended: stopLockTask returns before
     * it has, and Settings started in that moment is refused as a lock-task
     * violation (seen on the API 33 emulator). Asked again every tenth of a
     * second, for at most three.
     */
    private fun openSettings(app: Context, tries: Int) {
        val state = app.getSystemService(ActivityManager::class.java).lockTaskModeState
        if (state != ActivityManager.LOCK_TASK_MODE_NONE && tries > 0) {
            main.postDelayed({ openSettings(app, tries - 1) }, 100)
            return
        }
        app.startActivity(Intent(Settings.ACTION_SETTINGS).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
    }

    /** The kiosk back: the activity to the front, which pins itself. */
    private fun close(context: Context) {
        openUntil = 0
        Log.i(TAG, "the kiosk is closed again")
        context.startActivity(Intent(context, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
    }
}
