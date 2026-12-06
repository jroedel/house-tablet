# 12 — Install and update

Status: agreed (Jeff, 5 Dec 2026).

Follows Scanner's doc 08 and reconcile-checks' doc 10
(`../../reconcile-checks/docs/10-install-update-and-releases.md`), "Installing"
and "Updating itself", wherever Android allows; what differs is written here.

## The first install

By Claude over adb (doc 04): `adb install` the latest release's APK, then
`dpm set-device-owner`. The APK is the same one every later update brings;
nothing is built for one tablet.

## Updating itself (to write)

The updater is in the Kotlin shell (doc 02, "The updater lives in the
shell").

- **When**: every 5 minutes, and at start, so a merge reaches the wall within
  minutes (doc 13). With the ETag of the last answer (an unchanged release
  answers 304), backing off on 403 or 429: GitHub allows 60 requests an hour
  without a key, per address, shared by everything behind the router.
- **What**: the latest release; a strict `vX.Y.Z` newer than this one, never
  a draft or pre-release; its APK for this ABI. The release's files are
  named `house-tablet-vX.Y.Z-<abi>.apk` (`arm64-v8a` for the tablet,
  `x86_64` for the emulator) and `SHA256SUMS`; the release workflow (doc 13)
  names them so. **Built** in the shell (`android/.../Updater.kt`), with
  every refusal logged with its reason.
- **Checking it**: the downloaded APK's SHA-256 against the release's
  `SHA256SUMS`, and **its signing certificate against the app's own** before
  it is handed to Android (Android checks the certificate again, and refuses
  any other). One key: the APK signing key is the release key (doc 13).
- **Installing**: `PackageInstaller`, which as Device Owner asks no one.
  Only when the screen hasn't been touched for a minute (to decide), never in
  the middle of a Done.
- **After**: the app restarts into the new version, and the shell checks the
  Go core answers its health check. **Android does not restart it**: the
  Device Owner proof (doc 04, 5 Dec 2026) found the app not running after
  it updated itself, and lock task off until it started again. So the shell
  starts itself again when its package is replaced (Android's
  `MY_PACKAGE_REPLACED`), and does not rely on being the home app to be
  brought back.

## No downgrade, so no rollback

Android refuses an older `versionCode`, and uninstalling to get round it
would lose Device Owner. So, unlike reconcile-checks:

- **No swap back.** A release that misbehaves is fixed **forward**: a revert
  merged is the next release, on the wall within minutes (doc 13).
- **Probation** means only: if the Go core fails its health check after an
  update, the shell shows a plain screen saying a fix is on its way, keeps
  the updater running, and records the version as bad (open question 3).
- **The shell must never break its own updater.** That is why it's small,
  why a PR that touches it says so, and why the release gate tests the
  updater of the release before it (doc 13).

## Android's own system updates

**Agreed** (5 Dec 2026): as Device Owner the app sets a system update policy
with a nightly window, 2:00 to 4:00, so Lenovo's updates install and restart
the tablet when nobody is in the kitchen, rather than at any time or never.
Never postponed indefinitely: a tablet on the network with a signed-in Home
Assistant user should take its security patches (doc 14). If a Lenovo update
ever breaks the kiosk, the policy can freeze updates for a while, and that
is a release like any other.

## Open questions

1. Five minutes, or less often at night? **Agreed** (5 Dec 2026): five
   minutes always. Twelve requests an hour is well inside GitHub's sixty,
   the 304s cost almost nothing, and a fix merged late at night is on the
   wall by morning either way, so a night schedule would be code with no
   use.
2. The quiet-minute rule before installing: right? **Agreed** (5 Dec 2026):
   yes. An update waits until the screen has been untouched for a minute and
   no Done is in flight, then installs. The restart takes a few seconds and
   the screen comes back on Home, which is where an untouched screen already
   is (doc 05).
3. Who is told when a version fails its health check? **Agreed** (5 Dec
   2026): in the first version, the screen: the plain "a fix is on its way"
   screen also shows the version, small, so a Father can read it to Jeff.
   Telling Jeff by push notification through Home Assistant would be the
   tablet's second write to HA, after Done, and doc 07 allows only Done; it
   can be added when doc 07 decides that.
4. Is Ed25519 over `SHA256SUMS`, as in Scanner, worth keeping as a second
   check beside the APK certificate? **Agreed** (5 Dec 2026): no. Android
   itself refuses an APK not signed by the installed app's key, so a second
   key would guard against nothing the first doesn't, and it would be one
   more secret for a person to keep and not lose.
5. **The hours the screen is off: does the tablet sleep?** Found on the
   first update over the air (doc 04, "Provisioned"): asleep, the updater's
   timer stops, and so would the Go core's connection to Home Assistant,
   which an Urgent alert at night needs, to wake the screen (doc 05).
   **Agreed** (6 Dec 2026): while on power, the shell holds a partial wake
   lock, so the screen goes off at 8 p.m. but the tablet doesn't sleep:
   updates keep arriving overnight, and an Urgent alert can turn the screen
   on. It is on mains power, so the cost is a few watts at most; off power
   it lets go, and sleeps as it did here. To build with the 8 p.m.
   screen-off, which is a shell change. **Built** (MVP PR 6): a partial
   wake lock renewed every five seconds for a minute while on power, so if
   the loop ever stopped the tablet would sleep a minute later, not never.
