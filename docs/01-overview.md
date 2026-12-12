# 01 — Overview

Status: agreed (Jeff, 5 Dec 2026).

## What it is for

The Fathers' house at a glance, on the kitchen wall, in three parts (Jeff,
5 Dec 2026):

1. **Water and power** (doc 10): how much the house uses, this month
   against last month and last year, irrigation apart from indoor water,
   and in time how economically the heating and cooling are run. Jeff
   calls it ecological monitoring.
2. **Maintenance** (doc 08): what needs doing in the house, and marking it
   done, with a dated record of every time it was.
3. **Alerts** (doc 09): whether the house is all right. Three severities:
   Urgent, Attention, Info.

A Father walking past sees at once whether anything needs him; a tap shows
why, and marks a job done.

## Who uses it

- **The Fathers**, in passing, in the kitchen. Not technical; large text,
  few words, nothing to set up.
- **Jeff**, who looks after it, and **Claude**, who builds, installs and
  maintains it.
- Guests in the kitchen will see it (doc 14).

## One job, end to end

Five days before the washer clean is due, its sensor in Home Assistant
(`sensor.<task>`, doc 08) turns to "due soon", and within a second the
Laundry tile on the kitchen wall shows it coming due, in words as well as
colour (doc 06, doc 09). A Father walking past sees it. Later he runs the washer's
cleaning cycle, then taps the Laundry tile: the room's tasks, the washer
clean among them, with how to do it and when it was last done. He taps
**Done**. The tablet calls the task's `script.<task>_done`; Home Assistant moves
"last done" to today and adds a dated, completed entry to the maintenance
log; the sensor turns to "ok"; the tile turns green. A minute later the
screen goes back to Home by itself (doc 05).

Nothing in that path is the tablet's own record. Home Assistant holds the
dates and the log, so the tablet can be wiped, replaced or unplugged without
losing anything, and the same job can still be marked done from a phone.

## In the first version

- The three parts above, drawn by our own screens (doc 05, doc 06).
- Fixed to the wall, always on, updating itself (docs 03, 04, 12).

## Out of the first version

See doc 15: changing the thermostats, the meeting-space calendar, laundry
status, the weather, and the rest of the ideas.

## The order of work

1. Agree docs 01–04: can this tablet be a Device Owner kiosk at all? That
   is answered on the tablet, not on paper: the **Device Owner proof** (doc
   04) comes before any code, because if Lenovo's build refuses it, the
   tablet changes (doc 03) and everything after waits for the new one.
2. **The skeleton and push to deploy** (docs 12, 13), as Scanner's first
   milestone: the shell as Device Owner, a Go core serving one page, and the
   whole pipeline working, PR to release to the tablet updating itself. Every
   later change then reaches the wall within minutes of its merge.
3. Docs 05–11. Then **the front-end design** (doc 06): the brand made for
   this screen, from the three parts and their contents as docs 08–10
   describe them, before any screen is built.
4. The screens in the order their data exists: maintenance (built in Home
   Assistant), then alerts (partly built; doc 09 says what changes), then
   water and power (water now; power once the utility's data is in).
5. Doc 14 agreed before it goes on the wall.

**Where it stands** (11 Dec 2026): all of it done. The tablet went live on
the wall on 6 Dec 2026 with all three parts (doc 04, "Went live"); power
waits for the utility's data (doc 10). What comes next is in the docs'
open questions and doc 15.

## Open questions

1. Where in the kitchen, and at what height? Where: on the north wall,
   left of the balcony door, beside the small appliances (Jeff, 6 Dec
   2026; doc 03). The height is still open; it decides the mount and the
   power, doc 03.
2. Is the first version all three parts? **Agreed** (5 Dec 2026): yes, built
   in the order above; the maintenance board alone proves the whole path
   (reading Home Assistant, writing to it, the look, updates reaching the
   wall), and each part after it is a pull request on a pipeline that
   already works.
