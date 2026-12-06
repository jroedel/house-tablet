# 05 — Screens

Status: outline.

Our own screens (Jeff, 5 Dec 2026), drawn by the Go local web app (doc 02)
from Home Assistant's data (doc 07). This doc decides what is on them and
how they behave; doc 06 decides how they look.

The idea pool is Jeff's dashboard ideas document, outside this repository;
what is decided moves here.

## What the screens must hold

Not their layout: that is the front-end design's (doc 06), made from this
list. Three parts (doc 01), and a Home that sums them up.

- **Home**: calm. From across the kitchen it should look fine 95% of the
  time (Jeff, 5 Dec 2026): the time and date; this month's water, heating
  and power to one side; in a corner, a quiet "all well", or a small amber
  triangle and a count when something needs seeing to this week; quiet
  ways into Maintenance and Alerts. Only an Urgent alert changes the whole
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
- **Water and power** (doc 10): this month so far against the same day last
  month and last year, in gallons, kWh and dollars; indoor and irrigation
  water apart; the day's use; heating and cooling run time against the
  weather, and later the rating.
- Later (doc 15): the thermostats, the meeting-space calendar, laundry.

## Behaviour (to write)

- An Urgent alert shows over whatever screen is open (doc 09).

- Back to Home after a minute untouched.
- **On during the day, off at 8 p.m.** (Jeff, 5 Dec 2026). When it comes
  on in the morning is doc 03's open question 5. An Urgent alert wakes it
  at any hour.
- Dimming through the day (doc 03); no night look, since it is off
  (doc 06).
- **When Home Assistant can't be reached**: say so plainly, show the last
  known state with its age, never a wrong green.

## Words

Short, plain, in English; the job's own description shown with it (from
`maintenance_tasks.yaml`'s `how`).

## Open questions

1. English only, or Spanish and German as well for some Fathers?
2. Who can press Done: anyone at the tablet?
3. Is a confirmation needed before Done is recorded?
