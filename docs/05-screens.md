# 05 — Screens

Status: agreed (Jeff, 6 Dec 2026).

Our own screens (Jeff, 5 Dec 2026), drawn by the Go local web app (doc 02)
from Home Assistant's data (doc 07). This doc decides what is on them and
how they behave; doc 06 decides how they look.

The idea pool is Jeff's dashboard ideas document, outside this repository;
what is decided moves here.

## What the screens must hold

Not their layout: that is the front-end design's (doc 06), made from this
list. Three parts (doc 01), and a Home that sums them up.

- **Home**: calm. From across the kitchen it should look fine 95% of the
  time (Jeff, 5 Dec 2026): the time and date; today's weather, the
  forecast's high and low and its sky in a word or an icon, brought into
  the first version from doc 15 (Jeff, 6 Dec 2026); this month's water (indoor water, when the irrigation
  is measured; doc 10), with a day's use against last month's and the
  newest reading's time, heating or cooling in season (both in spring and autumn; doc 10), and
  power to one side; in a corner, a quiet "all well", or a
  small amber triangle and a count when something needs seeing to this
  week; quiet ways into Maintenance and Alerts. Only an Urgent alert changes the whole
  screen (doc 09).
- **Alerts** (doc 09): what is wrong now, by severity, each with what to
  check and since when; the alerts of the last days that have cleared.
- **Maintenance** (doc 08):
  - by room, each room the worst of its tasks;
  - a room: its tasks, each with its status, when it was last done and when
    it's next due; **Done** on each;
  - Done: today, or another date (a past date never moves "last done"
    back);
  - the log: what was done when, with nothing that can clear it.
- **Water and power** (doc 10): this month so far, and a day's use against
  last month's and last year's, in gallons, kWh and dollars; when the
  newest reading is from; indoor and irrigation
  water apart; the day's use; heating and cooling run time against the
  weather, and later the rating.
- Later (doc 15): the thermostats, the meeting-space calendar, laundry.

## Behaviour (to write)

- An Urgent alert shows over whatever screen is open (doc 09).

- Back to Home after a minute untouched.
- **On from 9 a.m., off at 8 p.m.** (Jeff, 5 and 6 Dec 2026; doc 03,
  open question 5). An Urgent alert wakes it
  at any hour.
- Dimming through the day (doc 03); no night look, since it is off
  (doc 06).
- **When Home Assistant can't be reached**: say so plainly, show the last
  known state with its age, never a wrong green.

## Words

Short, plain, in English; the job's own description shown with it (from
`maintenance_tasks.yaml`'s `how`).

## Open questions

1. English only, or Spanish and German as well for some Fathers? **Agreed**
   (Jeff, 6 Dec 2026): English only in the first version. The words live in
   the templates, one place, so a second language is a later pull request
   and costs the first version nothing; the screens are mostly numbers,
   times and a few short words, which carry across languages better than
   sentences do.
2. Who can press Done: anyone at the tablet? **Agreed** (6 Dec 2026): yes.
   The tablet is in the Fathers' own kitchen, and whoever cleaned the lint
   housing is the one standing there. Home Assistant records it as done by
   the tablet's user; the log says when, not who, and a name to pick from
   would be one more step for no use the board has.
3. Is a confirmation needed before Done is recorded? **Agreed** (6 Dec
   2026): the date choice is the confirmation. **Done** never records
   anything by itself: it opens "Done today?" with **Today** (large),
   **Another date** and **Cancel**. A stray touch, a sleeve or a child's
   finger, records nothing; a deliberate Done is two taps. No undo after
   that: undoing would mean the tablet deleting from the log, a second write
   to Home Assistant that doc 07 doesn't allow, and the log is meant to be
   the record nobody can clear.
