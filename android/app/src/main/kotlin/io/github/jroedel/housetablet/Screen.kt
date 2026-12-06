package io.github.jroedel.housetablet

import android.app.admin.DevicePolicyManager
import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.media.AudioAttributes
import android.media.RingtoneManager
import android.os.BatteryManager
import android.os.Handler
import android.os.Looper
import android.os.PowerManager
import android.provider.Settings
import android.util.Log
import io.github.jroedel.housetablet.core.mobile.Mobile
import java.util.Calendar

/**
 * The screen's hours, and Urgent at any hour (docs/03 question 5, docs/09,
 * docs/12 question 5).
 *
 * On at `screen_on` (09:00), off at `screen_off` (20:00), both settings.
 * While on power the tablet holds a partial wake lock, so it never sleeps:
 * the updater keeps its timer and the core its connection to Home
 * Assistant overnight, and an Urgent alert can turn the screen on. Off
 * power it lets go, and sleeps as it would.
 *
 * Every five seconds it asks the core when the newest Urgent began
 * (mobile.Urgent). A new one turns the screen on at any hour, and keeps it
 * on until it clears; in the screen's hours it chimes once, and never again
 * for the same alert, even across a restart. At night it is silent: the
 * phones of the maintainers are what wake a person (docs/09, question 2).
 *
 * How the screen goes off: Android's "stay on while plugged in" is turned
 * off and the screen's timeout made short, so it goes dark by itself
 * within the minute, and a touch at night lights it only briefly. Tried
 * and rejected: DevicePolicyManager.lockNow, which needs the force-lock
 * policy declared in device_admin.xml; whether Android grants a newly
 * declared policy to an admin already active, on an update rather than a
 * fresh provisioning, isn't something to find out on the wall. Both
 * settings are ones a Device Owner may set (API 28 and older).
 *
 * How it comes on: the activity asks to turn the screen on when it is
 * launched (setTurnScreenOn, API 27), and this starts it again, which a
 * Device Owner may do from the background; the way alarm clocks wake a
 * phone, without the deprecated wake-lock flags.
 */
object Screen {
    private const val TAG = "HouseScreen"
    private const val TICK_MS = 5_000L
    private const val PREFS = "screen"
    private const val CHIMED = "chimed_urgent"

    /** The screen's timeout in its hours, and at night. */
    private const val DAY_TIMEOUT_MS = 10 * 60_000
    private const val NIGHT_TIMEOUT_MS = 15_000

    private val main = Handler(Looper.getMainLooper())
    private var started = false
    private var lock: PowerManager.WakeLock? = null

    /** What was last applied: null until the first tick. */
    private var lit: Boolean? = null
    private var lastUrgent = 0L

    /** The hours, read from the configuration at most once a minute. */
    private var hours = 9 * 60 to 20 * 60
    private var hoursRead = 0L

    /** Starts the loop, once per process. */
    fun start(context: Context) {
        if (started) return
        started = true
        // The application's context, passed down the loop rather than kept
        // in a field: as the updater does, and what lint can see is safe.
        val c = context.applicationContext

        // Power connected or not: the wake lock follows it at once, not at
        // the next tick. Registered here, since these broadcasts reach no
        // manifest receiver (API 26).
        val power = object : BroadcastReceiver() {
            override fun onReceive(context: Context, intent: Intent) = holdWhilePowered(c)
        }
        c.registerReceiver(
            power,
            IntentFilter().apply {
                addAction(Intent.ACTION_POWER_CONNECTED)
                addAction(Intent.ACTION_POWER_DISCONNECTED)
            },
            Context.RECEIVER_NOT_EXPORTED,
        )
        main.post { tick(c) }
    }

    private fun tick(c: Context) {
        try {
            step(c)
        } catch (e: Exception) {
            // The loop outlives any one step that fails: a screen stuck on
            // or off all night is worse than one missed tick.
            Log.e(TAG, "a step of the screen's hours failed: $e")
        }
        main.postDelayed({ tick(c) }, TICK_MS)
    }

    private fun step(c: Context) {
        holdWhilePowered(c)

        val now = System.currentTimeMillis()
        if (now - hoursRead > 60_000) {
            val config = Config.read(c)
            hours = (Config.hhmm(config.optString(Config.SCREEN_ON)) ?: (9 * 60)) to
                (Config.hhmm(config.optString(Config.SCREEN_OFF)) ?: (20 * 60))
            hoursRead = now
        }
        val day = inHours(minuteOfDay(), hours.first, hours.second)

        val newest = runCatching { Mobile.urgent() }.getOrDefault(0L)
        val urgent = newest > 0
        val began = newest > lastUrgent
        lastUrgent = newest

        val want = day || urgent
        if (want != lit) {
            Log.i(TAG, if (want) "screen on (${if (day) "its hours" else "urgent"})" else "screen off for the night")
            apply(c, want)
            if (want && lit == false) wake(c)
            lit = want
        } else if (began && urgent) {
            // A new Urgent with the screen already lit: bring the app to the
            // front, in case Settings is open over it.
            wake(c)
        }

        if (began && urgent && day) chimeOnce(c, newest)
    }

    /** "Stay on while plugged in" and the timeout, for day or night. */
    private fun apply(c: Context, lit: Boolean) {
        val dpm = c.getSystemService(DevicePolicyManager::class.java)
        if (!dpm.isDeviceOwnerApp(c.packageName)) return
        val admin = Kiosk.admin(c)

        val anyPower = BatteryManager.BATTERY_PLUGGED_AC or BatteryManager.BATTERY_PLUGGED_USB or
            BatteryManager.BATTERY_PLUGGED_WIRELESS
        dpm.setGlobalSetting(admin, Settings.Global.STAY_ON_WHILE_PLUGGED_IN, if (lit) anyPower.toString() else "0")
        dpm.setSystemSetting(admin, Settings.System.SCREEN_OFF_TIMEOUT, (if (lit) DAY_TIMEOUT_MS else NIGHT_TIMEOUT_MS).toString())
    }

    /** Turns the screen on: the activity, launched again, turns it on. */
    private fun wake(c: Context) {
        c.startActivity(Intent(c, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK))
    }

    /**
     * One chime for this Urgent, if it hasn't had one: remembered on disk,
     * so the core restarting (an update, a setting) mid-alert doesn't chime
     * it again. On the alarm stream, which a kitchen's notification volume
     * left at zero doesn't silence.
     */
    private fun chimeOnce(c: Context, began: Long) {
        val prefs = c.getSharedPreferences(PREFS, Context.MODE_PRIVATE)
        if (began <= prefs.getLong(CHIMED, 0L)) return
        prefs.edit().putLong(CHIMED, began).apply()

        val tone = RingtoneManager.getRingtone(c, RingtoneManager.getDefaultUri(RingtoneManager.TYPE_NOTIFICATION)) ?: return
        tone.audioAttributes = AudioAttributes.Builder()
            .setUsage(AudioAttributes.USAGE_ALARM)
            .setContentType(AudioAttributes.CONTENT_TYPE_SONIFICATION)
            .build()
        tone.play()
        Log.i(TAG, "chimed for an Urgent alert")
    }

    /**
     * The wake lock, renewed every tick for a minute while on power, which
     * on the wall is always (docs/12, question 5). A minute, not for ever:
     * if this loop ever stopped, the tablet would sleep a minute later
     * rather than never, and a lock with no timeout is what lint rightly
     * warns of. Not reference-counted, so each acquire moves the timeout on.
     */
    private fun holdWhilePowered(c: Context) {
        val battery = c.registerReceiver(null, IntentFilter(Intent.ACTION_BATTERY_CHANGED))
        val powered = (battery?.getIntExtra(BatteryManager.EXTRA_PLUGGED, 0) ?: 0) != 0

        val l = lock ?: c.getSystemService(PowerManager::class.java)
            .newWakeLock(PowerManager.PARTIAL_WAKE_LOCK, "house:awake")
            .apply { setReferenceCounted(false) }
            .also { lock = it }

        val held = l.isHeld
        if (powered) {
            l.acquire(60_000L)
            if (!held) Log.i(TAG, "on power: holding the tablet awake")
        } else if (held) {
            l.release()
            Log.i(TAG, "off power: letting the tablet sleep")
        }
    }

    private fun minuteOfDay(): Int {
        val now = Calendar.getInstance()
        return now.get(Calendar.HOUR_OF_DAY) * 60 + now.get(Calendar.MINUTE)
    }

    /** A setting of the hours changed: read them at the next tick. */
    fun hoursChanged() {
        hoursRead = 0
    }

    /** Whether minute is in [on, off), the hours wrapping midnight if off < on. */
    fun inHours(minute: Int, on: Int, off: Int): Boolean = when {
        on == off -> true
        on < off -> minute in on until off
        else -> minute >= on || minute < off
    }
}
