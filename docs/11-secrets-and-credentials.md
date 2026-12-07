# 11 — Secrets and credentials

Status: agreed (Jeff, 6 Dec 2026).

The tablet's credentials are handled differently from the site's: they
change slowly and may need to be pulled from somewhere, rather than living
in sexton's file on Jeff's laptop (Jeff, 5 Dec 2026).

## What it holds

- **The HA token** of the tablet's own user (doc 07). Rotated yearly, or at
  once if the tablet is lost or taken.
- **Wi-Fi**, if it's not wired: set at provisioning (doc 04), or pulled?
- Others later (a weather service?).

**Not secrets**: the APK signing certificate's fingerprint (doc 13), built
into the app.

## The tablet's Home Assistant credential: what the site makes

The specification the site works from (Jeff, 6 Dec 2026). It is made in
`../shrine-network`, through the site's loop (dry run, Jeff's yes, apply,
read back, logged in `inventory/changes.md`), as the site's security
proposal 3; this repository never makes or holds it. Names below are the
proposed ones; the site may change them to fit its own, and says so here.

**The user**

| | |
|---|---|
| Display name | Kitchen tablet |
| Username | `kitchen-tablet` |
| Administrator | **no** |
| Can only sign in from the local network | **yes** |
| A person (Settings, People) | **none**: the tablet is not a person, so it never appears among people, presence or the maintainers (doc 09) |
| Password | generated, 32 characters, kept in sexton as `HOMEASSISTANT_TABLET_PASSWORD`; used only to make the token, and never put on the tablet |

**The token**

| | |
|---|---|
| Kind | a long-lived access token, made **signed in as `kitchen-tablet`**, so it carries that user's rights and no more (a token made by the owner would be the owner's) |
| Name in Home Assistant | `house-tablet (kitchen)` |
| Lifetime | 10 years, as the site's own token; it is rotated yearly by the calendar (below), not by expiry, so a forgotten rotation never blanks the screen |
| In sexton | `HOMEASSISTANT_TABLET_TOKEN`, site `../shrine-network`, stored by the tool straight from Home Assistant's answer, never printed or copied |
| On the tablet | only this token, encrypted under a Keystore key (below) |

The Home Assistant address is not a secret, and is already in the site's
inventory; it goes on the tablet with the token (below), and is never in
this repository.

**Checked after it is made** (read only, under `sexton secret run`, as the
site's loop reads back):

1. `GET /api/` with the token answers 200, "API running".
2. The websocket accepts it (`auth_ok`).
3. An administrator's command is refused (for example, listing users),
   which shows the user is not an admin.
4. Long-term statistics can be read (`recorder/statistics_during_period`
   for the water meter), which doc 07, open question 1, needs verified.
5. A Done script can be called by it, checked on a test task or not at all
   until the board is built: calling a real one marks a real job done.

The results go in `inventory/changes.md`, and their answers to doc 07's
question 1 come back here.

**Minted** (6 Dec 2026, 00:29 Central; the site's `changes.md`, by
`tools/ha_tablet_user.py`): exactly as above, names unchanged. Jeff made
`HOMEASSISTANT_TABLET_PASSWORD` himself first; the token went straight into
`HOMEASSISTANT_TABLET_TOKEN`, never printed, and the sign-in's own session
was deleted after, so the user's only token is `house-tablet (kitchen)`.
Checks: 1, 2 and 3 passed (the admin command answered `unauthorized`); 4
passed, a water meter's hourly statistics for two days read back; 5 not
run, rightly. Not yet on the tablet: the shell must first know the
settings.

**Put on the tablet** with the tablet on USB, Jeff's yes, by the command in
"How configuration reaches the app" (below), the token read from sexton's
fd 3 into adb's standard input, so it is never in a file or on a command
line on the laptop. Not before the shell knows the setting (`ha_token`,
`ha_url`): a setting the shell doesn't know is ignored.

**Rotated** yearly, beside the site's own token (its proposal 8): a new
token made the same way, stored as `HOMEASSISTANT_TABLET_TOKEN_NEW`, put on
the tablet and checked ("Connected" on the screen), then the old one
deleted in Home Assistant and the new one renamed in sexton. **Revoked at
once** if the tablet is lost or taken: deleting the token in Home Assistant
is enough, since the token can do anything a non-admin user can (doc 07).

## Configuration, beside the credentials

The repository is public (Jeff, 5 Dec 2026), so everything that describes
the real house reaches the tablet the same way as its credentials: the Home
Assistant address, which entities and scripts the screens use, the house's
name on the screen. Not secret, but not in the code.

**The settings** (built, MVP PR 1 and 2), each put on over adb by name
(below): `ha_url`, `ha_token`, `house`, `screen_on`, `screen_off`,
`kiosk_pin`, and `update_api` for the emulator. Each is checked as it
arrives and refused with a reason that never repeats the value. **`house`**
is one JSON object naming what the screens read (invented ids here):

    {
      "weather": "weather.example_home",
      "water": {"meter": "sensor.example_water_meter",
                "irrigation": "sensor.example_irrigation",
                "dollars_per_gallon": 0.0108},
      "heating": ["sensor.example_heating"],
      "cooling": ["sensor.example_cooling"],
      "outdoor": "sensor.example_outdoor_temperature"
    }

`water.meter` and `water.irrigation` are **statistic ids**, counters
that only rise (gallons), read as the month so far with Home Assistant's
long-term statistics; Home Assistant converts their units. Each of
`heating` is a heating system's 0/1 sensor, kept as a measurement: its
hourly means add up to the hours it ran (Jeff, 6 Dec 2026); `cooling`
the same for the cooling. `outdoor` is a temperature's statistic id, whose
hourly means give the month's heating and cooling degree-days. Anything not named isn't
shown. The real one is kept
in `../shrine-network`, never here, and grows as the screens do.

## Where it pulls them from

- Pushed over adb at provisioning and at each rotation, by Claude, from
  sexton (`sexton secret run … -- adb …`), with nothing pulled at all.
- Pulled from a small service on the Fathers' network.
- Pulled from a hosted secret store with a device credential.

Each moves the question to "what does the tablet hold to get the rest";
write that down for whichever is chosen.

With adb over USB only (doc 04, Jeff, 5 Dec 2026), the first means a visit
with a cable at every rotation. Once a year that may be fine; at once, after
a loss, the tablet is gone anyway and only the token needs revoking in Home
Assistant.

### How configuration reaches the app (built 5 Dec 2026, agreed 6 Dec)

Built for the update address the emulator test needs (doc 13), and meant
for everything after it: **pushed over adb**, the first option above.

    adb shell am broadcast -a io.github.jroedel.housetablet.CONFIG \
        -n 'io.github.jroedel.housetablet/.Config$Receiver' \
        --es <setting> <value>

The receiver (`android/.../Config.kt`) is guarded by Android's `DUMP`
permission, which adb's shell holds and no app installed on the tablet can
be granted: so **nothing on the tablet itself can change its configuration**,
only a computer whose adb key the tablet has authorized (doc 04). It knows
its settings by name and ignores any other; `--es clear <setting>` removes
one. Values are never logged.

**Home Assistant, the house and the PIN, in one go** (MVP PR 7):
`make tablet-config SERIAL=… HA_URL=… HOUSE=…` runs `scripts/tablet-config`
under `sexton secret run HOMEASSISTANT_TABLET_TOKEN HOUSE_TABLET_KIOSK_PIN`,
so the token arrives on fd 3 and the PIN on fd 4. Both go into `adb
shell`'s standard input as part of the one command run on the tablet, and
are never in a file or a command line on the computer, nor printed. The
house setting is a file in `../shrine-network`. `--serial` is required,
never guessed, since the emulator and the tablet are often attached
together. It then reads the tablet's log until the core says "connected"
or "the token was refused". `--dry-run` prints what it would send, the
token and the PIN as their lengths.

**The PIN alone**, first, so the way out can be tried before anything
else: `make tablet-pin SERIAL=…`, which reads back the shell's
"configuration changed: kiosk_pin" (the name, never the value). Jeff puts
the PIN in sexton himself (`sexton secret set HOUSE_TABLET_KIOSK_PIN
--stdin`), and keeps it in his vault for the maintainers. `SCREEN_ON=` and
`SCREEN_OFF=` (HH:MM) go with either; unset, the tablet keeps 09:00 and
20:00.

This answers "what does the tablet hold to get the rest" with: nothing.
The cost is the one above, a visit with a cable to change anything. Pulling
from somewhere stays open for credentials that rotate often, if any do.

## Keeping them on the tablet

In the app's private storage, encrypted with a key in the Android Keystore,
never in logs or on a screen. **Built** (`Config.kt`): one JSON object in
`files/config/config.bin`, AES-256-GCM under a Keystore key that never
leaves the Keystore; written beside and renamed over, so a power cut leaves
the old configuration whole; excluded from backups and device transfer. A
file the key can't open is treated as no configuration, logged, rather than
a crash.

## Open questions

1. Where from (above)? And is the configuration pulled from the same place?
   **Agreed** (6 Dec 2026), and built: pushed over adb, configuration and
   credentials alike (above).
2. Who rotates, how often, and what the tablet shows while a credential is
   wrong. **Agreed** (6 Dec 2026): Jeff, yearly, at the same time as
   Claude's own HA token (the site's security proposal 8), and at once if
   the tablet is lost: a new token made through the site's loop, put on over
   adb with a cable (above), the old one revoked in Home Assistant. While a
   token is refused, the tablet shows what it shows when Home Assistant
   can't be reached (doc 05): the last known state with its age, never a
   wrong green, and in the corner "Can't sign in to Home Assistant", so
   whoever reads it to Jeff names the right problem.
3. Wi-Fi: set at provisioning, or pulled? **Agreed** (6 Dec 2026): set by
   hand in Android's Settings at provisioning, before the app is Device
   Owner, as it was (doc 04). **Changed** (Jeff, 6 Dec 2026): from then
   on, over adb, `make tablet-wifi` (doc 03): the password from sexton,
   through `adb shell`'s standard input like the token, handed by the app
   to Android, which keeps it. The app's own configuration never holds it,
   and no log shows it. A changed Wi-Fi password still means a visit with
   a cable, or the way out and Settings.
