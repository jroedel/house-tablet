package io.github.jroedel.housetablet

import android.app.admin.DeviceAdminReceiver
import android.app.admin.DevicePolicyManager
import android.app.admin.SystemUpdatePolicy
import android.content.ComponentName
import android.content.Context
import android.content.Intent
import android.content.IntentFilter
import android.os.BatteryManager
import android.os.UserManager
import android.provider.Settings
import android.util.Log

/** The Device Owner's receiver: `dpm set-device-owner` names this (docs/04). */
class Admin : DeviceAdminReceiver()

/**
 * What the app makes of the tablet once it is Device Owner (docs/04,
 * "Provisioning, in order", step 6). Applied at every start, not once: each
 * call is idempotent, and a system update or a hand in Settings that undid
 * one is undone again by the next start.
 *
 * Every call here is from API 28 or older; the tablet is 33 (docs/03).
 */
object Kiosk {
    private const val TAG = "HouseKiosk"

    /**
     * Apps the kiosk hides (docs/04, "What was done to the tablet before the
     * proof"): the same list Jeff approved disabling by hand, made to last
     * through system updates and kept here so that a new provisioning gets it
     * for free. An app not on this tablet is skipped.
     */
    private val hidden = listOf(
        "com.google.android.youtube",
        "com.google.android.apps.youtube.kids",
        "com.google.android.apps.youtube.music",
        "com.google.android.apps.youtube.music.setupwizard",
        "com.google.android.apps.books",
        "com.google.android.videos",
        "com.google.android.play.games",
        "com.google.android.apps.maps",
        "com.google.android.apps.photos",
        "com.google.android.apps.docs",
        "com.google.android.gm",
        "com.google.android.calendar",
        "com.google.android.apps.messaging",
        "com.google.android.apps.tachyon",
        "com.google.android.apps.fitness",
        "com.google.android.apps.kids.home",
        "com.google.android.apps.mediahome.launcher",
        "com.google.android.apps.adm",
        "com.google.android.googlequicksearchbox",
        "com.opera.preinstall",
        "com.tblenovo.lenovowhatsnew",
        "com.tblenovo.center",
        "com.motorola.demo",
        "com.tblenovo.tabpushout",
        "com.tblenovo.landscapevision.lenovolandscapevision",
        "com.lenovo.screensplit",
        "com.zui.freeform.sidebar",
        "com.tblenovo.soundrecorder",
    )

    /**
     * The user restrictions that stop the kiosk being undone from the tablet.
     *
     * Not DISALLOW_INSTALL_APPS, which reads as "no installing other apps"
     * but is also documented to stop a Device Owner installing, and the app
     * installs its own updates (docs/12): installs from unknown sources are
     * what a person at the tablet could do, so those are what is refused.
     * Not DISALLOW_DEBUGGING_FEATURES either: USB debugging is the way back
     * in (docs/04).
     */
    private val restrictions = listOf(
        UserManager.DISALLOW_FACTORY_RESET,
        UserManager.DISALLOW_MODIFY_ACCOUNTS,
        UserManager.DISALLOW_ADD_USER,
        UserManager.DISALLOW_SAFE_BOOT,
        UserManager.DISALLOW_INSTALL_UNKNOWN_SOURCES_GLOBALLY,
    )

    fun admin(context: Context) = ComponentName(context, Admin::class.java)

    fun isOwner(context: Context): Boolean =
        context.getSystemService(DevicePolicyManager::class.java).isDeviceOwnerApp(context.packageName)

    /**
     * Makes the tablet a kiosk. Does nothing unless the app is Device Owner:
     * a debug build on a development tablet, or the emulator before
     * `dpm set-device-owner`, simply runs as an ordinary app.
     */
    fun apply(context: Context) {
        if (!isOwner(context)) {
            Log.i(TAG, "not Device Owner: running as an ordinary app")
            return
        }

        val dpm = context.getSystemService(DevicePolicyManager::class.java)
        val admin = admin(context)

        // Lock task for this app alone, with nothing of the system's on top:
        // no home button, no recent apps, no notifications, no status bar,
        // no power menu. (API 21; features API 28.)
        dpm.setLockTaskPackages(admin, arrayOf(context.packageName))
        dpm.setLockTaskFeatures(admin, DevicePolicyManager.LOCK_TASK_FEATURE_NONE)

        // The home app, for good: after a restart, and after an update,
        // Android brings this back rather than a launcher. (API 21)
        val home = IntentFilter(Intent.ACTION_MAIN).apply {
            addCategory(Intent.CATEGORY_HOME)
            addCategory(Intent.CATEGORY_DEFAULT)
        }
        dpm.addPersistentPreferredActivity(admin, home, ComponentName(context, MainActivity::class.java))

        // No lock screen, and no status bar to pull down. (API 23)
        dpm.setKeyguardDisabled(admin, true)
        dpm.setStatusBarDisabled(admin, true)

        // The screen stays on while powered. The evening switch-off (docs/05,
        // off at 8 p.m.) is a later PR's. (API 21)
        val anyPower = BatteryManager.BATTERY_PLUGGED_AC or BatteryManager.BATTERY_PLUGGED_USB or
            BatteryManager.BATTERY_PLUGGED_WIRELESS
        dpm.setGlobalSetting(admin, Settings.Global.STAY_ON_WHILE_PLUGGED_IN, anyPower.toString())

        // Android's own updates install between 2:00 and 4:00, when nobody
        // is in the kitchen, and never postponed (docs/12). (API 23)
        dpm.setSystemUpdatePolicy(admin, SystemUpdatePolicy.createWindowedInstallPolicy(2 * 60, 4 * 60))

        for (r in restrictions) dpm.addUserRestriction(admin, r)

        // (API 21) Returns false for an app that isn't on this tablet.
        val gone = hidden.count { dpm.setApplicationHidden(admin, it, true) }

        Log.i(TAG, "kiosk applied; $gone of ${hidden.size} listed apps hidden")
    }
}
