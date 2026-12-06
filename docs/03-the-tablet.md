# 03 — The tablet

Status: agreed (Jeff, 5 Dec 2026).

## The candidate

Jeff already has a tablet, about 75% likely to be the final one (Jeff,
5 Dec 2026): a **Lenovo Tab M9, model TB310FU** (Wi-Fi only, made
30 Oct 2024), on Android 13 when last seen (Oct 2026). Earlier used as a
Square register. Reset in October 2026 and again since, with Claude's help
(notes outside this repository).

- **Resetting it**: holding buttons never reached recovery. What worked:
  Fastboot from its boot menu with the cable in, then `fastboot` sent it to
  recovery from the computer, and it was wiped there.
- **The first reset asked for no Google account** (it had never had one).
  During the setup after it, a Google account was signed in.

Two tests decide it:

1. **Is it a standard size** for wall-mount kits and in-wall frames?
2. **Its firmware bug**: after a factory reset it locks out PIN use. Device
   Owner can only be set on a tablet with no accounts (doc 04), so this has
   to be got past, or avoided, before anything else. **Avoided** (Jeff,
   5 Dec 2026): the screen lock was removed, and a Device Owner kiosk never
   sets one. Lock task needs no PIN, and the way out of the kiosk is the
   app's own (doc 04), so the bug has nothing to trip on.

And one more, which only the tablet can answer: **does Lenovo's build allow
Device Owner?** **Yes** (5 Dec 2026): the Device Owner proof in doc 04
passed, with lock task and a silent self-update, on this tablet.

If it fails any of these, the fallback model goes here.

### As read over adb, 5 Dec 2026

After Lenovo's update that day (more may follow; Jeff is running them):

| | |
|---|---|
| Android | **13 (API 33)**; it shipped with 12 (API 31) |
| Security patch | 2026-01-05 (was 2025-10-01 before the update) |
| Build | `TB310FU_S000914_260105_ROW` |
| Verified boot | green (a locked, unmodified build) |
| WebView | 158.0.8127.92 |

A patch level eleven months old after updating suggests Lenovo's updates for
this model are ending; if no newer one comes, the tablet stays on Android 13
and doc 14 weighs a device that no longer gets patches. The WebView is
current only because Play updates it through the Google account still on
the tablet; whether it keeps updating once the account is gone (doc 04) is
open question 4.

## What to write

- Model, Android version, security-update support.
- **Where** (Jeff, 6 Dec 2026): on the kitchen's north wall, to the left
  of the balcony door, off to the side of the small appliances, so it is
  seen from the room without being in the way of the counter. The height
  is still to choose: eye level for someone standing, so Done can be
  pressed without reaching. The midday contrast check (doc 06) is made
  there, against the light from the room's windows.
- **The wall**: a mount or enclosure that **covers the USB-C port and is
  held with screws** (Jeff, 6 Dec 2026), so taking the tablet down, or
  reaching its port with a computer, needs a tool and time (doc 14);
  removable for service.
- **Power**: in-wall USB-C or PoE to USB-C; no cable down the wall.
- **Battery** always plugged in: charge limit if the tablet has one, or a
  switched outlet; swelling risk.
- **The screen**: **on at 9 a.m., off at 8 p.m.** (Jeff, 5 and 6 Dec
  2026; open question 5).
  Brightness by time of day; burn-in from a still layout (the Tab M9's
  screen is an LCD, so image retention more than burn-in, to check).
- **The network** it joins: **the Fathers' network**, where Home Assistant
  is (Jeff, 6 Dec 2026). At provisioning it was left on the Wi-Fi it was
  already on, which isn't the Fathers'; with Home Assistant on plain HTTP
  (doc 07), the tablet's token would cross whichever network the tablet is
  on, so **the token goes on the tablet only after the move**. The move is
  the site's (`../shrine-network`): which Wi-Fi, and an address reserved
  for the tablet. The Wi-Fi is set on the tablet over adb, with Jeff's yes
  (Jeff, 6 Dec 2026): `make tablet-wifi`, the password from sexton, which
  the app, as Device Owner, hands to Android (`Wifi.kt`). Adb alone can't:
  on this Android `cmd wifi` has no connect-network, and a network
  suggested from the shell waits for an approval only root gives. Every
  Wi-Fi name the site has puts its clients on the Management network,
  where Home Assistant is, so the move is off a Wi-Fi password the
  visitors know, not onto another network: the token still crosses a flat
  network in clear, as every Home Assistant client's does, until Home
  Assistant speaks HTTPS or the networks are split (doc 14). Wi-Fi, or
  wired through a USB-C adapter (open question 3).

## Open questions

1. ~~Its Android version once updated, its security patch level.~~
   Android 13 (API 33), patch 2026-01-05, read 5 Dec 2026. Whether Lenovo
   still updates it is watched from here on. Read over adb
   (`getprop ro.build.version.release`, `ro.build.version.sdk`,
   `ro.build.version.security_patch`), which changes nothing. It sets the
   app's minimum API level (doc 02) and the emulator CI tests on (doc 13).
2. ~~Can the PIN bug be avoided by never setting a PIN?~~ Yes: no screen
   lock, ever (above).
3. Wired or Wi-Fi? **Agreed** (5 Dec 2026): Wi-Fi first. The tablet has one
   USB-C port and it is needed for power; wired means an adapter that passes
   power through, one more part on the wall to fail. If Wi-Fi in the kitchen
   proves unreliable, the adapter is the fix, and nothing in the app
   changes.
4. Does the WebView keep updating with no Google account on the tablet?
   Watch its version over the first weeks after provisioning. If it stops,
   the risk is small (it only ever shows our own pages, doc 02), but doc 14
   says so.
5. ~~When does the screen come on: a fixed hour (6 a.m.?), or the first
   touch after a set hour, or someone walking in (a motion sensor in Home
   Assistant)?~~ **9 a.m., a fixed hour** (Jeff, 6 Dec 2026), and off at
   8 p.m. Both hours are settings (doc 11), so changing them needs no
   release. The shell turns the screen **on**, not only keeps it on (doc
   04, "Provisioned"), and holds the tablet awake while the screen is off
   (doc 12, open question 5). A shell change, said so in its PR. **Built**
   (MVP PR 6, `Screen.kt`): at the off hour "stay on while plugged in" is
   cleared and the timeout made 15 seconds, so the screen goes dark by
   itself and a touch at night lights it only briefly; at the on hour the
   app is launched again with `setTurnScreenOn`, which lights it. Checked
   on the API 33 emulator as Device Owner: off at the hour, on at the hour,
   and on for an Urgent at night.
