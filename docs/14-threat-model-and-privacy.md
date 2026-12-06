# 14 — Threat model and privacy

Status: agreed (Jeff, 6 Dec 2026).

A signed-in device on a kitchen wall, in a house that has guests. What
could go wrong, what it would cost, what stands in the way, and what is
left. The site's own threat model, for Home Assistant itself, is
`../shrine-network/inventory/homeassistant-security.md`; this one is the
tablet's.

## What is worth protecting

1. **Home Assistant.** The tablet's token can do anything a non-admin user
   can: read every entity, and call any service, which means switching
   anything Home Assistant can switch (doc 07, open question 1). It is the
   most valuable thing on the tablet, and the reason for most of what
   follows.
2. **The wall.** Code on the tablet runs as Device Owner, which can do
   almost anything on it, and whatever it draws is seen in the kitchen.
   Whoever can make a release can put code there within minutes (doc 13).
3. **The house's privacy**: what Home Assistant knows, and what the screen
   shows to whoever stands in front of it.

## Who

- **Someone in the kitchen**: a guest, a visitor, someone working in the
  house. They can touch the screen; they can't work at the tablet with
  tools for long without being seen.
- **Someone who takes the tablet**, or takes it off the wall with a
  screwdriver and a computer.
- **Someone on the same network.**
- **Anyone on the internet**: the code is public (Jeff, 5 Dec 2026), and the
  pipeline that releases it runs on GitHub.
- **Ourselves**: a bad release.

## Threats, and what stands in the way

**At the screen.**

- *Doing harm by touch.* The kiosk is lock task with no system features
  (doc 04): no home, no recent apps, no notifications, no power menu. The
  only act on the screen is **Done**, which takes two taps (doc 05) and
  calls only a Done script; the log can't be cleared from the tablet (doc
  08). **Left**: a job marked done that wasn't. The log shows when, and Jeff
  corrects it in Home Assistant.
- *Leaving the kiosk.* A long press and a PIN known to Jeff and the
  maintainers (doc 04), for 15 minutes. Safe mode, adding users and
  accounts, installing apps from the tablet and factory reset from Settings
  are refused by the app as Device Owner. **Left**: a factory reset from
  recovery, with the hardware buttons, which wipes everything, the token
  included, and takes the kiosk off the wall in plain sight.

**With the tablet in hand.**

- *Reading the token.* It is stored in the app's private storage,
  encrypted under a key in the Android Keystore that never leaves it (doc
  11). The release build isn't debuggable, so even an adb shell can't read
  the app's files. **Left**: someone who can run code as the app; see the
  release key, below.
- *adb, with a computer.* It needs the USB-C port, which the mount covers
  and screws hold (Jeff, 6 Dec 2026, doc 03); and then either the authorized
  computer's adb key, or someone accepting the "Allow USB debugging?" prompt
  on the screen. Whether that prompt can appear at all under lock task is
  still to check (doc 04, step 9). With an adb shell, someone could start
  other apps, leave lock task and read the logs (which hold no token, no
  query strings, no form values: doc 02), but not read the app's storage,
  remove its Device Owner, or uninstall it.
- **If the tablet is lost or taken, revoke its token in Home Assistant at
  once** (doc 11). Nothing else on it is a secret (open question 1).

**On the network.**

- *What the tablet serves*: nothing. The Go core listens on `127.0.0.1`
  only, and adb is off over the network (doc 04).
- *What it reaches*: Home Assistant, and GitHub for updates. GitHub is
  HTTPS. Home Assistant is plain HTTP until the site does HTTPS (doc 07), so
  the token crosses the Wi-Fi in the clear; that is why the tablet moves to
  the Fathers' network, and **the token goes on it only after the move**
  (doc 03). The move takes it off a Wi-Fi password the visitors know; it
  does not take it off the network they share, since every Wi-Fi name the
  site has puts its clients on Management, beside Home Assistant (found 6
  Dec 2026). Anyone on that network who can read its traffic can read the
  token, as they can every Home Assistant client's today. HTTPS on Home
  Assistant, or splitting the networks, closes that for all of them.
- *Other apps on the tablet reaching the core*: there are none to speak of
  (doc 04 hides them, and installing apps is refused), and the core still
  refuses a request without the launch secret's cookie, a wrong `Host`, or
  a write from another origin (doc 02, `writing-go-web`).
- *A web page in the WebView*: it loads only the core's own address and
  refuses to navigate anywhere else; the pages' content security policy
  allows nothing from the internet (doc 02).

**The release.**

- *The release signing key*: whoever holds it can put code on the wall,
  and the tablet installs it within minutes, by itself (doc 13). It is made
  and held by a person: `secrets.env` on Jeff's computer, his password
  vault, and one GitHub secret; agents never touch it (CLAUDE.md, section
  6).
- *Jeff's GitHub account*: whoever controls the repository controls what
  the release workflow signs. Two-factor sign-in on the account (on:
  Jeff, 6 Dec 2026), protection on `main`, and the review of every pull request are what
  stand in the way; the review is the last gate before the wall.
- *The key lost or leaked*: Android installs an update only if it is
  signed with the installed app's key, so a lost key means the tablet takes
  no more updates, and a leaked one means someone else could make one.
  Either way the answer is the same: a new key, and the tablet provisioned
  again by hand (doc 04), since the app can't be replaced with one signed by
  another key without leaving Device Owner. Android's key rotation (APK
  signature scheme v3) needs the old key to sign the new one, so it helps
  with neither case, and isn't set up.
- *What the code depends on*: Go modules, Gradle's, and the GitHub Actions
  the workflows use, which are pinned by commit. Dependabot proposes
  updates and a person merges them; `govulncheck` runs on every pull
  request (doc 13).
- *A bad release of our own*: the gates (doc 13), and the review. Android
  never installs an older version, so a bad release is fixed by the next
  one; a broken updater only by hand, which is why the shell is small and
  said so in its pull requests (doc 12).

**The public repository.** Anyone can read the code, so the code holds
nothing about the house: no addresses, no Home Assistant URL, token or
entity ids, no names (doc 11, CLAUDE.md). Reading it gives no way in.

## Privacy

- **What the screen shows** to anyone in the kitchen: the time, the
  weather, the house's chores and their dates, its alerts, and its water
  and power totals. Nothing personal: no names, no who is home, no who did
  what. A Done is recorded as the tablet's, not a person's (doc 05).
- **What leaves the house**: the tablet asks GitHub for the latest release
  every five minutes, which tells GitHub the house's address on the
  internet and nothing else; it downloads releases from there. Nothing
  else: Home Assistant is in the house, there are no analytics, and the
  pages fetch nothing from the internet.
- **Logs** stay on the tablet, read over adb with a cable, and hold no
  token, query string or form value (doc 02).

## Open questions

1. ~~Is losing the tablet a reason to rotate anything besides its HA
   token?~~ No (6 Dec 2026): the token is the only secret on the tablet.
   The adb key that reaches it lives on Jeff's computer, so losing that
   computer is the site's question (its own tokens), not the tablet's.
2. Can the "Allow USB debugging?" prompt appear under lock task, for a
   computer the tablet hasn't authorized? To check with a second computer
   (doc 04, step 9). If it can, the covered port is what stands in the
   way; if it can't, only the authorized computer can reach the tablet over
   adb.
