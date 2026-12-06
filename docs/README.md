# house-tablet documentation

What the kitchen tablet does, decided before it is built. The order is the
order of dependency: what it is for and its shape first, then the device,
then what it shows, then what it talks to, then its three parts
(maintenance, alerts, water and power), then how it reaches the wall and
stays current.

Started 5 December 2026 from Jeff's requests: a tablet fixed permanently to
the kitchen wall in the Fathers' house; our own screens, drawn in Go, with
Home Assistant as the source of data; first installed over adb by Claude,
then updating itself as reconcile-checks and Scanner do, a merge reaching
the wall within minutes; a public repository with nothing about the house in
it; credentials that change
slowly, pulled from somewhere rather than kept in sexton's file.

| Doc | What it decides | Status |
|---|---|---|
| **Foundation** | | |
| [01 Overview](01-overview.md) | What it is for, who uses it, what is in and out, the order of work | **agreed** |
| [02 Architecture](02-architecture.md) | Go on Android, the local web app, the code's layout, where files live on the tablet | **agreed** |
| **The device** | | |
| [03 The tablet](03-the-tablet.md) | The hardware, the wall, power, the screen, the network it joins | **agreed** |
| [04 Provisioning and kiosk](04-provisioning-and-kiosk.md) | Factory reset to a locked kiosk over adb, and getting back in | **agreed** |
| **What it shows** | | |
| [05 Screens](05-screens.md) | The screens, how each behaves, the words on them | **agreed** |
| [06 Brand and look](06-brand-and-look.md) | The Schoenstatt Fathers brand made for this screen | **agreed** |
| **What it talks to** | | |
| [07 Home Assistant](07-home-assistant.md) | Its own user, what it reads, the few actions it may take, offline | **agreed** |
| **The three parts** | | |
| [08 The maintenance board](08-maintenance-board.md) | Tasks, statuses, the dated log | **agreed** |
| [09 Alerts](09-alerts.md) | Three severities, every alert and its severity, how alerts reach the tablet | **agreed** |
| [10 Water and power](10-water-and-power.md) | Use against last month and last year; irrigation apart; how economically heating and cooling are run | **agreed** |
| **Credentials** | | |
| [11 Secrets and credentials](11-secrets-and-credentials.md) | What it holds, where it pulls it from, rotation, keeping it on the tablet | **agreed** |
| **Delivery** | | |
| [12 Install and update](12-install-and-update.md) | First install over adb; the shell's updater; no downgrade, so forward-only fixes | **agreed** |
| [13 Releases and CI](13-releases-and-ci.md) | Push to deploy: PR, checks, merge, signed release, the tablet; the emulator update test; the signing key | **agreed** |
| [14 Threat model and privacy](14-threat-model-and-privacy.md) | A signed-in device on a kitchen wall | **agreed** |
| **Later** | | |
| [15 Later](15-later.md) | What was considered and left out of the first version | **agreed** |

Status is one of **outline** (headings and what is known), **drafting**
(being worked through), or **agreed** (signed off by Jeff).

A document with questions still open ends with its **Open questions**. A
question the documents do not answer goes there, rather than being decided
in code.
