package io.github.jroedel.housetablet

import android.app.Application

/**
 * The process. Starts the updater and the screen's hours here, not in the
 * activity, so that they run whatever the screen is doing, the fallback
 * screen included (docs/02, "The updater lives in the shell").
 */
class HouseApp : Application() {
    override fun onCreate() {
        super.onCreate()
        Updater.start(this)
        Screen.start(this)
    }
}
