# 14 — Threat model and privacy

Status: outline.

A signed-in device on a kitchen wall, in a house that has guests.

## To write

- **What it can do in HA**, if anyone uses it or takes it: only what its
  user may (doc 07). Getting out of the kiosk (doc 04).
- **On the network**: what it serves (nothing, beyond 127.0.0.1?), what it
  reaches (HA, GitHub for updates), and which network it sits on.
- **adb after provisioning**: on, over USB only, never the network (doc 04,
  Jeff, 5 Dec 2026), as the way back in. To write what it exposes to
  someone who takes the tablet off the wall with a computer: if the "Allow
  USB debugging?" prompt can be reached under lock task, an adb shell can
  start other apps and leave the kiosk, though not read the app's private
  storage (the HA token) or remove its Device Owner. The USB-C port being
  behind the mount, in use for power, is part of the answer.
- **The release signing key** (doc 13): whoever holds it can put code on
  the wall, and the tablet installs it within minutes, by itself. Made and
  held by a person, never an agent; one GitHub secret; its loss means the
  tablet can't take updates until it's reinstalled by hand.
- **A public repository**: anyone can read the code, so the code holds
  nothing about the house (doc 11). Reading it gives no way in; the key is
  what matters.
- **Credentials on the tablet** (doc 11), and what is lost if it's stolen.
- **What it shows to anyone in the kitchen**: house chores and their dates;
  nothing personal.
- Links: `shrine-network/inventory/homeassistant-security.md`.

## Open questions

1. Is losing the tablet a reason to rotate anything besides its HA token?
