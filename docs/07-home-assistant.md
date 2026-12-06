# 07 — Home Assistant

Status: outline.

Home Assistant runs on a Raspberry Pi in the house (HAOS, plain HTTP
today), for the Fathers' devices only (`../shrine-network`,
`inventory/homeassistant.md`). Its address is configuration (doc 11), never
in this repository. Its security proposals
(`inventory/homeassistant-security.md`) already name the tablet: proposal 3,
a non-admin user for it.

## How the tablet talks to it (to write)

- **Its own HA user, not an admin**, with a long-lived token (doc 11).
- **The websocket API**: subscribe to the entities the screens show, so they
  change as HA does, rather than polling.
- **What it reads**:
  - the maintenance board's sensors and dates (doc 08);
  - the alerts: every binary sensor with an alert label, with its severity,
    title and what to check (doc 09). Labels, not a list of entity names,
    so a new alert needs no new release;
  - water and power (doc 10): Home Assistant's long-term statistics (the
    hourly sums and means it keeps forever), read over the websocket for
    month-to-date and last year's same day; the outdoor temperature and
    the heating and cooling run time for the rating.
- **What it may do**: only the Done scripts (`script.<task>_done`). Nothing
  else. Can HA itself enforce that for a non-admin user, or only the app?
- **Offline**: reconnect with back-off; doc 05 says what the screen shows.

## Open questions

1. Can a non-admin HA user be limited to certain entities and scripts?
   (HA's own permissions are coarse.) Can it read long-term statistics?
2. HTTPS to HA first (security proposal 5), or plain HTTP on the Fathers'
   network?
3. Does the tablet ever change HA's configuration? (Assumed: never; the
   board's helpers are built from Jeff's laptop, doc 08.)
