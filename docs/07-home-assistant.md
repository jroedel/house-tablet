# 07 — Home Assistant

Status: agreed (Jeff, 6 Dec 2026).

Home Assistant runs on a Raspberry Pi in the house (HAOS, plain HTTP
today), for the Fathers' devices only (`../shrine-network`,
`inventory/homeassistant.md`). Its address is configuration (doc 11), never
in this repository. Its security proposals
(`inventory/homeassistant-security.md`) already name the tablet: proposal 3,
a non-admin user for it.

## How the tablet talks to it (to write)

- **Its own HA user, not an admin**, with a long-lived token (doc 11, "The tablet's Home Assistant credential: what the site makes").
- **The websocket API**: subscribe to the entities the screens show, so they
  change as HA does, rather than polling.
- **What it reads**:
  - the maintenance board's sensors and dates (doc 08);
  - the alerts: every binary sensor with an alert label, with its severity,
    title and what to check (doc 09). Labels, not a list of entity names,
    so a new alert needs no new release;
  - water and power (doc 10): Home Assistant's long-term statistics (the
    hourly sums and means it keeps forever), read over the websocket for
    month-to-date and last month and last year whole; the outdoor temperature and
    the heating and cooling run time for the rating;
  - the weather for Home (doc 05): the forecast service's weather entity,
    already in HA. Since HA stopped keeping the forecast on the entity,
    the usual way to it is the `weather.get_forecasts` action, a service
    call this user may not make; the websocket's
    `weather/subscribe_forecast` (daily) is a subscription, a read, and
    sends the forecast again whenever it changes. That is the one to use.
- **What it may do**: only the Done scripts (`script.<task>_done`). Nothing
  else. Can HA itself enforce that for a non-admin user, or only the app?
- **Offline**: reconnect with back-off; doc 05 says what the screen shows.

## Open questions

1. Can a non-admin HA user be limited to certain entities and scripts? (HA's
   own permissions are coarse.) Can it read long-term statistics? **Half
   verified** (6 Dec 2026, the site's checks when the tablet's user was
   made, doc 11): the user is refused an administrator's command, and **it
   can read long-term statistics**. That HA has no per-entity or per-script
   limit for it is from HA's documentation, not tried, since trying means
   calling something. **Agreed** (6 Dec 2026): no, and yes. A non-admin user
   can't change HA's configuration (the admin-only commands refuse it), but
   HA has no per-entity or per-script limits for it: its token can read
   every entity and call any service. It can read long-term statistics, as a
   non-admin user's energy dashboard does. So: - **HA enforces** "no
   configuration changes": the non-admin user. - **The app enforces** "only
   the Done scripts": the core calls nothing else, and a test says so (the
   fake Home Assistant fails any other service call). - **Doc 14 counts the
   gap**: the token, taken off the tablet, could switch anything HA can
   switch. That is why it lives encrypted under a Keystore key (doc 11) and
   is revoked at once if the tablet is lost.
2. HTTPS to HA first (security proposal 5), or plain HTTP on the Fathers'
   network? **Agreed** (6 Dec 2026): plain HTTP first, HTTPS when the site
   does it. The address is configuration (doc 11), `http://` or `https://`,
   so the switch is a setting, not a release. Separating the networks (the
   site's proposal 1) protects the token on the Wi-Fi more than HTTPS on a
   shared network would, and HTTPS needs certificates every phone app
   trusts, which is the site's work, not the tablet's.
3. Does the tablet ever change HA's configuration? **Agreed** (6 Dec 2026):
   never. The board's helpers, the alerts' labels and the tablet's own user
   are made through the site's loop (`../shrine-network`), and the tablet
   only reads them and calls the Done scripts.
