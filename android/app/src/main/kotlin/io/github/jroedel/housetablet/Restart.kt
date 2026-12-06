package io.github.jroedel.housetablet

import android.content.BroadcastReceiver
import android.content.Context
import android.content.Intent
import android.util.Log

/**
 * Starts the app again after the tablet restarts, and after the app has
 * updated itself.
 *
 * Being the home app (Kiosk.kt) brings it back after a restart anyway; after
 * an update it does not: the Device Owner proof found the app stopped and the
 * kiosk unpinned until something started it (docs/12, "After"). A Device
 * Owner may start an activity from the background, which other apps may not.
 */
class Restart : BroadcastReceiver() {
    override fun onReceive(context: Context, intent: Intent) {
        when (intent.action) {
            Intent.ACTION_BOOT_COMPLETED, Intent.ACTION_MY_PACKAGE_REPLACED -> {
                Log.i("HouseKiosk", "starting after ${intent.action}")
                context.startActivity(
                    Intent(context, MainActivity::class.java).addFlags(Intent.FLAG_ACTIVITY_NEW_TASK),
                )
            }
        }
    }
}
