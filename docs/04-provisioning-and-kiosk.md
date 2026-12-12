# 04 — Provisioning and kiosk

Status: agreed (Jeff, 5 Dec 2026).

From a tablet out of the box to a locked kiosk, done by Claude over adb, and
how to get back in when it's stuck.

**adb is over USB only, never over the network** (Jeff, 5 Dec 2026): an
adb port open on the Wi-Fi is a way onto the tablet for anything else on
that network (doc 14). **USB debugging stays on** after provisioning (Jeff,
5 Dec 2026), as the way back in if the kiosk's own way out is forgotten or
the shell won't start. Once the app is installed and is Device Owner,
everything else reaches the tablet as an update (doc 12), so adb has no
routine job: it is there for a visit with a cable, to read state and logs
or to recover.

Every step that wipes, resets, reboots, uninstalls or removes Device Owner
is asked of Jeff at the time it is done (CLAUDE.md, section 6).

## The Device Owner proof, first

Before any of the app is written: does this tablet accept a Device Owner at
all (doc 03)? Lenovo's build could refuse, and finding that out after the
skeleton is built would waste it.

The test needs **no factory reset**, if the tablet allows it:

1. Over adb, read what accounts are on it (`dumpsys account`, read only).
   Each one (the Google account signed in at the last setup, any Lenovo ID)
   is removed by Jeff, by hand, in Settings. Removing an account is not a
   reset, and it doesn't wake Google's "verify your account" lock, which
   comes only after a wipe.
2. Install a throwaway test app whose only job is to be a device admin
   (signed with a throwaway key, never the release key).
3. `dpm set-device-owner` to it. Android allows this from adb on a tablet
   already set up, provided it has no accounts and one user.
4. If it takes: call `startLockTask` and see the tablet pinned to it, then
   remove the test app as Device Owner (asked of Jeff) so the real app can
   be the owner later.

If `set-device-owner` refuses for accounts it doesn't show, or because
Lenovo's build refuses device owners, the next try is the same on a
factory-reset tablet with setup finished and no account added. If that
also fails, the tablet fails doc 03.

### Result: passed (5 Dec 2026)

On the TB310FU, Android 13, patch 2026-01-05, with no factory reset:

| | |
|---|---|
| Device Owner, set from adb | yes, once no account was left |
| Lock task | yes (`LOCKED`) |
| The app installs a newer copy of itself through `PackageInstaller`, as Device Owner | yes, no tap (`INSTALL_SUCCEEDED`, version 1 to 2) |
| Device Owner after that update | kept |
| Lock task after that update | off until the app is started again, then back on |
| The app gives up Device Owner itself (`clearDeviceOwnerApp`) | yes, then uninstalled |

Rehearsed first on the emulator (`ht-api33`), the same steps, the same
results. What it taught, for the steps above and for the shell:

- **Every account must be gone, even one no screen shows.** Jeff removed
  the Google account in Settings. Meet's account is not listed there, and
  `set-device-owner` refused with "Non test-only owner can't be installed
  with existing accounts". Uninstalling Meet for user 0 (with Jeff's yes)
  left its account behind, until a **restart** (with Jeff's yes): Android
  purges an account whose app is gone when it starts. A test-only app may
  be set as owner with accounts present, but that is no way round it,
  because:
- **A test-only app can't update itself**: `PackageInstaller` refuses it
  (`INSTALL_FAILED_TEST_ONLY`). The real app is never test-only, so it is
  removed as Device Owner by itself (`clearDeviceOwnerApp`, asked of Jeff
  each time), not by `dpm remove-active-admin`, which works only on
  test-only apps.
- **After it updates itself, the app is not running**, and lock task is
  off until it starts again (doc 12, "After").

The throwaway test app was built outside this repository, signed with a
throwaway key, and is gone from the tablet.

## What was done to the tablet before the proof (5 Dec 2026)

With Jeff's yes, over adb:

- **Uninstalled** the 15 apps someone had installed, from its time as a
  register: seven games, the register app itself, Google Home, Docs, Sheets,
  Slides, News, One and Wallet.
- **Disabled** (for user 0, `pm disable-user`) 28 preinstalled apps: Google's
  media, mail, maps, calendar, messaging, Meet, Kids Space and Assistant;
  Opera; Lenovo's "What's new", its centre, its push-notification service,
  its split screen, sidebar, sound recorder and Landscape Vision; Motorola's
  retail demo. Kept: Play Store and Play Services, the WebView, the
  keyboard, Lenovo's system updater, the launcher, Settings.

A factory reset brings all of it back. Once the app is Device Owner it can
hide the same apps itself (`setApplicationHidden`), and re-apply the list
at every start, so a system update that brings one back is undone; the list
then lives in the shell, and a new provisioning gets it for free.

**Then, for the proof** (5 Dec 2026, each with Jeff's yes): the Google
account removed by Jeff in Settings; Meet uninstalled for user 0
(`pm uninstall --user 0`; `cmd package install-existing` brings it back);
one restart, to purge Meet's orphaned account. No accounts are left.

## Provisioning, in order

1. **A tablet with no accounts and no screen lock.** Either the proof's
   tablet, with the test app gone, or a factory reset with every account
   skipped at setup. Never a screen lock (doc 03, the PIN bug).
2. Developer options, USB debugging, Claude's adb key authorized on the
   tablet's screen.
3. `adb install` the **latest release's APK**, as downloaded from GitHub
   and checked against its `SHA256SUMS` (doc 12). Never a debug build: a
   debug build is signed with a different key, so it could never take an
   update, and replacing it would mean uninstalling the Device Owner.
4. `dpm set-device-owner` to the app.
5. The house's configuration and credentials put on (doc 11).
6. The app, now owner, makes itself the kiosk the first time it starts:
   - lock task, with only itself allowed, and its features chosen so no
     home button, recent apps, notifications or status bar reach the
     screen;
   - started at boot, and the home app, so nothing else is ever on screen;
   - no keyguard;
   - the screen on while powered;
   - Android's own system updates held for a night window (doc 12);
   - the user restrictions that stop the kiosk being undone from the
     tablet: no factory reset from Settings, no adding accounts, no
     installing other apps from the tablet. Debugging features are
     deliberately **not** restricted: that restriction would also shut
     off USB debugging, the way back in.

   **Built** (PR 3 of the plan, `android/.../Kiosk.kt`), applied at every
   start. Two choices made there: lock task with no system features at
   all, so not even the power menu (a restart is over adb, with Jeff's yes,
   or by holding the power button down); and "no installing other apps" as
   the unknown-sources restriction, not `DISALLOW_INSTALL_APPS`, which is
   documented to stop a Device Owner installing too, and the app installs
   its own updates. Also refused: adding a user, and safe mode, which would
   start the tablet without the kiosk.
7. Check from adb that it is as it should be: Device Owner set, lock task
   on, the version, the core healthy (read only).
8. Check it **updates itself**: the first install is a real release, so
   the next merge must arrive on its own. Wait for it before going on.
9. **USB debugging left on**, with Android's automatic revoking of adb
   authorizations turned off (Developer options), so Claude's computer is
   still authorized months later without a tap on a screen the kiosk may
   not show. To check on the tablet: whether the "Allow USB debugging?"
   prompt appears at all under lock task, for a computer not yet
   authorized.

### Provisioned (5 Dec 2026)

The proof's tablet, with the proof's app gone: no accounts, no screen lock.

| Step | What happened |
|---|---|
| 3. Install | v0.1.0's arm64 APK from the GitHub release, its hash checked against `SHA256SUMS` and its signer against `release-cert.sha256` first |
| 4. Device Owner | set, "Affiliated" |
| 6. The kiosk | applied on the first start: 28 of 28 listed apps hidden, the restrictions set |
| 7. Checked | the only owner; v0.1.0 (versionCode 100); lock task `LOCKED`; the core started, `/healthz` 200; Home drawn with its fonts and logo |
| 8. Updates itself | yes: v0.1.1, from the next merge (#12), installed with no tap at 00:01 on 6 Dec; "the core is healthy"; still Device Owner, lock task back on by itself |
| 9. adb authorization | the timeout turned off by Jeff over adb (`settings put global adb_allowed_connection_time 0`, read back as 0, 6 Dec), since the kiosk hides Developer options |

What it taught:

- **The screen doesn't wake by itself.** It was already asleep when the
  app first started, and "stay on while powered" keeps a screen on, but
  doesn't turn it on: a wake key over adb did. When the screen comes on in
  the morning (doc 03, question 5) is the same question, and its answer
  will have to turn the screen on, not only keep it on.
- **The updater says nothing when there is nothing newer.** It logs a
  release it installs or refuses, and a check that fails; a quiet log means
  it is up to date.
- **Lock task comes back after an update by itself.** In the proof it
  stayed off until the app was started again; the shell's restart after
  an update (`Restart.kt`) now does that, and the tablet was `LOCKED` on
  v0.1.1 with nobody touching it.
- **Asleep, the updater waits.** Taken off power after provisioning, the
  tablet's screen went off and the tablet slept. Its five-minute timer
  doesn't run while it sleeps, so v0.1.1, published at 23:16, waited until
  the tablet was back on power and awake, and arrived four minutes after
  that. On the wall it is always on power, so this matters for the hours
  the screen is off (doc 05, 8 p.m.; doc 12, open question 5).

## Going live (MVP PR 7; done 6 Dec 2026)

The plan, in order, each read back before the next (what happened is
"Went live", below):

1. **The site's part** (`../shrine-network`, its loop): the tablet on the
   Fathers' network (`make tablet-wifi`, the password from sexton; doc 03)
   with its address reserved; the maintenance
   attributes and a test task (doc 08); the alert label and attributes on
   the first alert sensors (doc 09); the irrigation, heating and outdoor
   statistics (doc 10). The token goes on only after the network move.
2. **The house setting**, written in `../shrine-network` from its own
   inventory of entity ids, never in this repository.
3. **Jeff's yes**, then `make tablet-config SERIAL=<the tablet's serial>
   HA_URL=<the address in the site's inventory> HOUSE=<the file>`, with the
   tablet on USB. It reads back "connected".
4. **On the wall**: Home connected, with the month's water and the
   weather; Maintenance with the real tasks; Done on the test task, and
   the test task in "What was done" (doc 11, check 5); Alerts reading the
   labelled sensors; the screen off at 8 p.m. and on at 9 a.m.; the way out
   with the PIN (`kiosk_pin`, from sexton: `make tablet-pin`, before
   anything else, so the way out is tried first; doc 11).
5. **Merge to wall, timed**: the next merge after go-live, from the merge
   to the new version on Home's screen, with the tablet awake (doc 13,
   open question 2). A docs-only merge makes no release, so the timing is
   of the app's merges after it.

### Went live (6 Dec 2026)

Times are Central. The site's steps are in its own change log.

| Step | What happened |
|---|---|
| 1. The site's part | 14:26–14:28: the maintenance attributes and a test task; the alert label and the first alert sensors; the tablet onto the Fathers' Wi-Fi with `make tablet-wifi` (the site's loop, Jeff's yes). The address reserved at 18:47 |
| 2. The house setting | written in the site from its inventory: the weather, the water meter, the heating's 0/1 sensors, the outdoor temperature. The cooling added on 7 Dec (#53), the irrigation the same day (#56) |
| 3. `tablet-config` | at 16:44, the address, token, house and PIN in one run, after the visitors' Wi-Fi was forgotten (Jeff's yes), so the tablet can't fall back onto it with the token. Read back "connected" |
| 4. On the wall | Home connected, with the weather and the heating. **The water was wrong**: the meter's whole register as one month's use, over a million gallons, fixed by #49 and #51 and right on the wall from 19:28 (v0.1.15). Maintenance with the real tasks; Done on the test task at 20:20, and the count to see to went down by one; the site removed the test task at 20:23. Alerts with the overdue jobs and none of the labelled sensors on, as they weren't. The screen off at 20:00:04; a touch at night lit it for 15 seconds. The way out's PIN box opened over adb (Jeff's hand test still to do) |
| 5. Merge to wall | measured on #52–#56: doc 13, open question 2 |

What it taught:

- **A statistic's first row can be its register.** The meter's statistic
  began on 3 Dec, and Home Assistant answers the first row a statistic
  ever has as its whole sum, so the month read the meter's lifetime. #49
  left that row out, but its check didn't work against the real Home
  Assistant, which answers a month whole when asked for part of it; the
  test fake didn't, so #49's tests passed. #51 fixed the check and the
  fake. The site's import of the meter's history since 2020 (19:00) gave
  December real history in any case.
- **The meter is late**, a few hours on a weekday and most of a day at a
  weekend (Jeff, 6 Dec). Home said "more than last month so far" against a
  total that hadn't caught up, and nothing said how old it was: #55 made
  the comparison gallons a day over the hours the readings cover, and Home
  says "Last reading …" (doc 10).
- **The way out was hard to find** in the top-right corner, where it lay
  over Home's "to see to" button: Jeff tried every corner without it
  opening. #52 moved it to the bottom right (below).
- **Irrigation is much of the water even in winter**, so a total the
  Fathers don't control says little to them: #56 shows indoor water on
  Home, once the site had the irrigation's own statistic (doc 10).
- **At night the update waited.** #52, merged at 22:16 with the screen off
  for the night, reached the tablet fifteen minutes after its release,
  where by day it takes up to five. The log had rolled over by morning;
  most likely the tablet was asleep, as in "Provisioned", and the timer
  waited for it.

## Getting back in

- **The way out of the kiosk**: a long press on a hidden spot (the
  screen's **bottom-right corner**, five seconds; built in MVP PR 6,
  `WayOut.kt`) asks for a PIN. It was the top-right corner until Jeff
  moved it (6 Dec 2026): there it lay over the right end of Home's "to
  see to" button, so a press a little off, or let go early, opened Alerts
  instead. Five wrong in a row wait five minutes; the right PIN ends lock
  task and
  opens Android's Settings, for 15 minutes, then the kiosk comes back by
  itself. The PIN is configuration (doc 11), never in the code. **Known to
  Jeff and the maintainers** (Jeff, 6 Dec 2026; the maintainers are doc
  09's list), so one of them can fix the Wi-Fi without a cable; kept in
  Jeff's vault, and changed when someone leaves the maintainers.
- **The way out is in the shell**, not the Go core, so a core that won't
  start doesn't lock Jeff out. The shell's fallback screen ("Something went
  wrong; a fix is on its way", doc 02) has the same hidden spot.
- **If the way out is forgotten**, or the shell itself won't start: a
  cable and Claude's authorized computer. Over adb, the shell's state and
  logs can be read, a fixed release installed over it, or (asked of Jeff
  each time) lock task left. Short of that, a factory reset from recovery
  and provisioning again.
- Still, a shell that won't start is fixed only by hand, which is why it is
  small, reviewed as such, and its updater tested on every release
  (doc 13).

## Device Owner and the Google account

`dpm set-device-owner` refuses while any account is on the tablet. The
13 Nov plan (reset, sign in to Google, set no PIN) suits a tablet used by
hand; for a Device Owner kiosk the Google account either isn't added at
all, or is removed before `set-device-owner` (the proof, above). A Device
Owner kiosk needs no screen lock, which also sidesteps the PIN bug (doc 03).
A wipe from recovery still brings up Google's "verify your account" lock if
an account was on it, so a factory reset of this tablet must happen only
with the Google account's password at hand.

## Open questions

1. ~~adb over USB only, or over the network too?~~ USB only (Jeff,
   5 Dec 2026).
2. ~~USB debugging off or on after provisioning?~~ On, as the way back in
   (Jeff, 5 Dec 2026). What that exposes, to someone who takes the tablet
   off the wall with a computer, is in doc 14.
3. ~~The tablet's PIN bug and the order of these steps.~~ No screen lock,
   ever; the order is above.
4. ~~Does the tablet's maker allow Device Owner at all?~~ Yes: the proof
   passed (5 Dec 2026, above).
