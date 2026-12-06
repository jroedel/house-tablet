package io.github.jroedel.housetablet

import android.content.Context
import android.net.wifi.WifiConfiguration
import android.net.wifi.WifiManager
import android.util.Log

/**
 * Joins the tablet to a Wi-Fi network, sent over adb like any other
 * setting (`wifi_ssid` and `wifi_psk`, Config.Receiver; docs/03, docs/11).
 *
 * Why the app and not adb: on this tablet's Android (API 33, a user build)
 * `adb shell cmd wifi` has no connect-network, and a network suggested from
 * the shell waits for an approval only root can give. A Device Owner may
 * still add a network itself: `addNetwork` and `enableNetwork` fail for an
 * ordinary app from Android 10 on, and Device Owners are named among the
 * exemptions in both methods' documentation. That is the deprecation
 * suppressed below.
 *
 * The password is handed to Android and kept by Android, as one typed into
 * Settings would be: never written to the app's configuration, never
 * logged. The old network is left saved; forgetting it is its own step,
 * asked of Jeff (`adb shell cmd wifi forget-network`).
 *
 * PSK covers the Fathers' network, a WPA2/WPA3 mixed network: Android joins
 * it as WPA2, and upgrades a saved PSK network to WPA3 by itself where the
 * access point offers both.
 */
object Wifi {
    private const val TAG = "HouseWifi"

    /** The network's name, and its password: one-shot, never stored. */
    const val SSID = "wifi_ssid"
    const val PSK = "wifi_psk"

    /** Why a pair can't be taken, or null. Never repeats the password. */
    fun refusal(ssid: String?, psk: String?): String? = when {
        ssid.isNullOrEmpty() || psk == null -> "wifi_ssid and wifi_psk go together"
        ssid.toByteArray(Charsets.UTF_8).size > 32 -> "the network's name is longer than 32 bytes"
        '"' in ssid -> "the network's name has a double quote"
        psk.length !in 8..63 || psk.any { it.code !in 0x20..0x7e } ->
            "the password is not 8 to 63 printable characters"
        else -> null
    }

    /** Adds the network and switches to it; says which in the log. */
    @Suppress("DEPRECATION") // Allowed for a Device Owner: see above.
    fun join(context: Context, ssid: String, psk: String) {
        val wifi = context.applicationContext.getSystemService(WifiManager::class.java)
        if (wifi == null || !wifi.isWifiEnabled) {
            Log.w(TAG, "refused $ssid: Wi-Fi is off")
            return
        }

        val config = WifiConfiguration().apply {
            setSecurityParams(WifiConfiguration.SECURITY_TYPE_PSK)
            SSID = "\"$ssid\""
            preSharedKey = "\"$psk\""
        }

        val id = wifi.addNetwork(config)
        if (id == -1) {
            Log.w(TAG, "refused $ssid: Android would not add it (is the app still Device Owner?)")
            return
        }
        if (!wifi.enableNetwork(id, true)) {
            Log.w(TAG, "added $ssid as network $id, but Android would not switch to it")
            return
        }
        Log.i(TAG, "added $ssid as network $id; switching to it")
    }
}
