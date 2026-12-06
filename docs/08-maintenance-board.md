# 08 — The maintenance board

Status: outline.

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
- Adding a task: still Jeff asking and Claude applying from the laptop?
- Showing "next due" on the tablet: computed by the app, or a new HA sensor?

## Statuses and the alerts

Each task is ok, due soon or overdue. They show as doc 09's severities:
overdue is Attention (amber), due soon is Info (no colour), ok is green, so
that red stays for Urgent alone (Jeff, 5 Dec 2026, in place of his first
idea of 2 Dec: green, yellow and red).

## Open questions

The three above.
