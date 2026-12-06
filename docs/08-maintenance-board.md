# 08 — The maintenance board

Status: agreed (Jeff, 6 Dec 2026).

The first screen's data, already built in Home Assistant (4 Dec 2026,
`shrine-network/inventory/changes.md`).

## What exists in HA

From `shrine-network/tools/maintenance_tasks.yaml`, by
`shrine-network/tools/ha_maintenance.py`:

- Per task: `input_datetime.<task>_last_done`, `sensor.<task>` (ok / due
  soon / overdue), `script.<task>_done` (an optional date; it adds a dated,
  completed entry to the log and moves "last done" only forward).
- Per room: `sensor.<room>_maintenance`, the worst of its tasks.
- The log: `todo.maintenance_log` (Local To-do), every time a task was done.
  Its "Clear completed" would wipe it; the tablet must never offer that.

Tasks today: washer clean, dryer lint housing, dryer deep clean, dryer
exhaust hose and duct (Laundry); water heater flush (Utility).

## To decide

- Does the task list and its tool move into this repo, and the tool into Go?
  **Agreed** (6 Dec 2026): no. The task list names the house's rooms and
  appliances, which this public repository doesn't hold, and the tool
  changes Home Assistant, which is the site's work through its loop
  (CLAUDE.md, "Who does what"). The tablet reads what the tool built.
- Adding a task: still Jeff asking and Claude applying from the laptop?
  **Agreed** (6 Dec 2026): yes, through the site's loop, as today. A new
  task then appears on the tablet with no release, because the board is read
  from Home Assistant by its entities' pattern, not from a list in the app.
- Showing "next due" on the tablet: computed by the app, or a new HA sensor?
  **Agreed** (6 Dec 2026): from Home Assistant. Each task's interval lives
  in `maintenance_tasks.yaml`, so the tool adds the next due date as an
  attribute of `sensor.<task>`, beside the status it already computes from
  the same interval. One rule in one place: the app showing a date that
  disagreed with the status beside it is the failure this avoids.

## Statuses and the alerts

Each task is ok, due soon or overdue. They show as doc 09's severities:
overdue is Attention (amber), due soon is Info (no colour), ok is green, so
that red stays for Urgent alone (Jeff, 5 Dec 2026, in place of his first
idea of 2 Dec: green, yellow and red).

## Open questions

The three above, each with a proposed answer.
