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

## What the tablet reads

A task is any `sensor.<task>` that has an `input_datetime.<task>_last_done`
beside it; nothing in the app lists them (`business/domain/task/taskbus`).
From each it reads:

| From | What | Today |
|---|---|---|
| `sensor.<task>` state | ok / due soon / overdue | built |
| its `friendly_name` | the task's name on the board | built |
| `input_datetime.<task>_last_done` | last done; 2000-01-01 is never | built |
| `sensor.<task>` attribute `next_due` | `YYYY-MM-DD`, from the interval | **asked of the site** |
| `sensor.<task>` attribute `room` | the room it is grouped under | **asked of the site** |
| `sensor.<task>` attribute `how` | one plain sentence, shown on "Done today?" | **asked of the site**, optional per task |
| `todo.maintenance_log` items | `"<name> · 3 Dec 2026"`, the date again as `due` | built |

Done calls `script.<task>_done` with `{"date": "YYYY-MM-DD"}`, today or a
day before, and nothing else: the tablet's Home Assistant user calls no
other service (docs/07, docs/14).

`room` is an attribute rather than read from `sensor.<room>_maintenance`
because HA has no way to say which tasks a room sensor was built from; the
tool knows, so it writes it on the task. Without the three attributes the
board still works and says nothing it doesn't know: one list headed
"Tasks", no next-due line, no how. They are asked of the site
(`../shrine-network`, `tools/ha_maintenance.py`) with a test task and its
Done script, so Done can be checked on the wall without marking a real job.

## Statuses and the alerts

Each task is ok, due soon or overdue. They show as doc 09's severities:
overdue is Attention (amber), due soon is Info (no colour), ok is green, so
that red stays for Urgent alone (Jeff, 5 Dec 2026, in place of his first
idea of 2 Dec: green, yellow and red).

## Open questions

None open: the three above are agreed.
