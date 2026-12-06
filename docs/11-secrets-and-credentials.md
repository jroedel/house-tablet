# 11 — Secrets and credentials

Status: drafting.

The tablet's credentials are handled differently from the site's: they
change slowly and may need to be pulled from somewhere, rather than living
in sexton's file on Jeff's laptop (Jeff, 5 Dec 2026).

## What it holds (to write)

- **The HA token** of the tablet's own user (doc 07). Rotated yearly, or at
  once if the tablet is lost or taken.
- **Wi-Fi**, if it's not wired: set at provisioning (doc 04), or pulled?
- Others later (a weather service?).

**Not secrets**: the APK signing certificate's fingerprint (doc 13), built
into the app.

## Configuration, beside the credentials

The repository is public (Jeff, 5 Dec 2026), so everything that describes
the real house reaches the tablet the same way as its credentials: the Home
Assistant address, which entities and scripts the screens use, the house's
name on the screen. Not secret, but not in the code.

## Where it pulls them from (to decide)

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

### How configuration reaches the app (built, 5 Dec 2026; to agree)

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
   **Proposed, and built:** pushed over adb, configuration and credentials
   alike (above).
2. Who rotates, how often, and what the tablet shows while a credential is
   wrong. **Proposed:** Jeff, yearly, at the same time as Claude's own HA
   token (the site's security proposal 8), and at once if the tablet is
   lost: a new token made through the site's loop, put on over adb with a
   cable (above), the old one revoked in Home Assistant. While a token is
   refused, the tablet shows what it shows when Home Assistant can't be
   reached (doc 05): the last known state with its age, never a wrong
   green, and in the corner "Can't sign in to Home Assistant", so whoever
   reads it to Jeff names the right problem.
3. Wi-Fi: set at provisioning, or pulled? **Proposed:** set by hand in
   Android's Settings at provisioning, before the app is Device Owner, as
   it was (doc 04); the app holds no Wi-Fi password. A changed Wi-Fi
   password means a visit with a cable either way.
