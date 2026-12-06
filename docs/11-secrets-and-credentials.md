# 11 — Secrets and credentials

Status: outline.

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

## Keeping them on the tablet

In the app's private storage, encrypted with a key in the Android Keystore,
never in logs or on a screen.

## Open questions

1. Where from (above)? And is the configuration pulled from the same place?
2. Who rotates, how often, and what the tablet shows while a credential is
   wrong.
