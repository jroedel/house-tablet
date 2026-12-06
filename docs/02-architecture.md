# 02 — Architecture

Status: agreed (Jeff, 5 Dec 2026).

## Go on Android

Jeff writes most things in Go. Two ways to put Go on an Android tablet:

1. **A thin Android shell and a Go core** (the starting point). A small
   Kotlin app does only what Android alone can do: be the Device Owner and
   kiosk (doc 04), start at boot, keep the screen on, install its own
   updates through `PackageInstaller` (doc 12), and show one full-screen
   WebView. The Go core, built with `gomobile bind` into an `.aar` the shell
   loads, holds everything else.
2. **A pure Go app** (Gio's `gogio` or Fyne build an APK). No Kotlin, but
   Device Owner, lock task and package installs are Android APIs, reached
   from Go only through JNI.

A Go binary started from `adb shell` is not an option: Android stops it,
and it can't draw on the screen or come back after a reboot.

## The updater lives in the shell

Android never installs an older version over a newer one, and uninstalling
would lose Device Owner (doc 04), so a bad release can't be rolled back: it
is fixed by the next one (doc 12). That only works if the part that fetches
and installs updates still works when the rest doesn't. So **the updater is
in the Kotlin shell**, which changes rarely and is reviewed as such, and not
in the Go core, where most change happens. A Go core that crashes at start
leaves the shell showing a plain "Something went wrong; a fix is on its way"
screen and still checking for the release that fixes it.

## The build

`gomobile bind` turns the Go core into an `.aar`; Gradle builds the shell
around it into one APK, signed with the release key (doc 13). One APK per
release, for arm64 (the tablet) and x86_64 (the emulator in CI).

## The local web app

As in reconcile-checks (its doc 03): the Go core serves the screens on
`127.0.0.1` inside the app, and the WebView shows them. The screens are
HTML and CSS rendered in Go (doc 05, doc 06).

### Security on localhost

`127.0.0.1` on Android is not private to the app: any other app on the
tablet with the internet permission can connect to it, and the page in the
WebView could in principle be steered elsewhere. In a kiosk there are no
other apps of ours, but the system's own apps are there, and the server can
press Done in Home Assistant. So it keeps reconcile-checks' defences (its
doc 03, "Security of a server on localhost"), changed where Android
differs:

1. **A launch secret, handed over in-process.** The Go core runs inside the
   shell's own process (it is a library, not a second program), so there is
   no `runtime.json` to read: `Start` returns the port and a one-time token
   to the shell directly. The shell opens the WebView at
   `/open?k=<token>`, which the server trades for a session cookie
   (`HttpOnly`, `SameSite=Strict`) and redirects away from. Any other
   caller, without the cookie, gets a bare "not here" page. The token never
   leaves the process, so no other app can read it.
2. **Any free port**, chosen by the core at each start (listening on
   `127.0.0.1:0`). reconcile-checks fixes its port so an open browser tab
   reconnects after an update; here the shell owns the only "tab" and
   reopens it after every start, so a fixed port would buy nothing and
   could collide.
3. **The `Host` header** must be `127.0.0.1:{port}`, against DNS
   rebinding.
4. **Writes come from our own pages**: `Sec-Fetch-Site` and a per-session
   form token, as in reconcile-checks. Done is a write.
5. **A strict Content-Security-Policy**, and the WebView itself is held to
   the core's address: the shell refuses to navigate anywhere else, so a
   link can't take the kiosk to the internet.

Considered and not chosen: **no socket at all**, the WebView's requests
answered by the shell intercepting them (`shouldInterceptRequest`) and
passing each one to Go. It removes the port, but every request then crosses
from Kotlin to Go through bound calls, the core can't be run and tested as
an ordinary Go web server, and reconcile-checks' and Scanner's server code
can't be reused as it is. The launch secret gives the same protection with
far less shell.

## The code's layout

As in the sibling projects (sexton, belfry, reconcile-checks): `app/`,
`business/`, `foundation/`, `cmd/`; plus `android/` for the shell.

## Where files live on the tablet

All in the app's private storage (`/data/data/<package>/`), which no other
app and no adb shell without root can read:

- `files/config/`: the house's configuration and its credentials, put on at
  provisioning (doc 11), encrypted with a key held in the Android Keystore.
  The shell passes the directory to `Start`; the Go core reads it.
- `files/update/`: the updater's state (the last ETag, the version being
  downloaded, versions found bad) and the download itself (doc 12). The
  shell's alone.
- `files/core/`: whatever the Go core keeps between starts, such as the last
  known state of the board, so the screen can show it with its age when
  Home Assistant can't be reached (doc 05).
- Logs: Android's own log (logcat), read over adb when adb is on (doc 04),
  plus a small rotating file in `files/logs/` so the last hours before a
  problem survive a restart. Never a credential in either (doc 11).

An update replaces the APK and keeps all of this; only a factory reset or an
uninstall loses it.

**Nothing about the house is in the code** (the repository is public, Jeff,
5 Dec 2026): the Home Assistant address, the token and which entities to show
are configuration, so one APK serves any house and the release can be
downloaded without a credential.

## Open questions

1. Shell and Go core (1), or pure Go (2)? **Agreed** (5 Dec 2026): (1).
   Everything that makes this a kiosk (Device Owner, lock task, installing
   updates, start at boot) is an Android API, and reaching each through JNI
   from Go would be more code than the Kotlin that calls it directly. The
   toolchain is proven on the development machine (5 Dec 2026): `gomobile
   bind` builds an `.aar` for arm64 and x86_64.
2. How the shell and the core talk? **Agreed** (5 Dec 2026): a few bound
   calls for the core's life (`Start(configDir, dataDir)` returning the port
   and the launch token, `Stop`, `Healthy`), and everything on the screen
   through the local web app. **Built** (PR 1, 5 Dec 2026) in `mobile/`,
   with one change: `Start` takes an `Options` (the two folders, the app's
   version, and the tablet's time zone, which Go inside an Android app can't
   reliably find for itself) and returns a `Session` (`port`, `origin`,
   `openURL`). A second `Start` while the core runs hands back a fresh token
   for the same core, for an activity Android recreated. The updater is all
   in the shell and never calls the core except to ask, after an update,
   whether it is healthy (doc 12). Anything the screens need from Android
   later (dimming at night, doc 03) is a new bound call, which is a shell
   change and said so in its PR.
3. Which Android API level is the minimum? **Agreed** (5 Dec 2026): the
   tablet's own, once its update is finished (doc 03, at least 33 for
   Android 13), and build against the newest platform (36 today). Nothing
   needs more: the Device Owner and lock task calls the kiosk uses are all
   older than Android 13 (to check against the API reference as the shell is
   written). A second tablet on an older Android would mean lowering it,
   which is cheap if it is ever needed.
