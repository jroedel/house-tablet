# 09 — Alerts

Status: agreed (Jeff, 6 Dec 2026).

The three severities and their colours were agreed first (Jeff, 5 Dec 2026:
"red only for Urgent"); the rest, with the answers to the open questions
below, on 6 Dec 2026.

**Three severities: Urgent, Attention and Info.** Each one asks for a
different response from the people in the house, and each one reaches them
differently. A fourth level would need a fourth kind of response, and none
of the alerts below needs one.

## The three severities

| | **Urgent** | **Attention** | **Info** |
|---|---|---|---|
| Means | Damage is happening, or will happen within hours | Something needs doing in the next days | Nothing to do; worth knowing |
| Do what | Go and look now, even at night | Deal with it this week | Nothing |
| Colour | Red, and nothing else on the tablet is red | Amber | None (neutral) |
| Tablet | Takes over the whole screen, red, with what to check | A small amber triangle and a count in Home's corner, and on the area it belongs to | In the list of recent alerts only |
| Phone | Android's alarm channel: it sounds through silent and Do Not Disturb and stays until dismissed | An ordinary notification | None, or a silent one |
| Sound on the tablet | To decide (open question 3) | None | None |
| Goes away | When the condition clears; then an Info line says it cleared | The same | After a day |

Green is not a severity. It is what a part of the house shows when nothing
in it has an alert.

## Why three

Each level has to change what someone does. Applied to the alerts we have:

- **"Go now"** is a different act from **"this week"**, so Urgent and
  Attention can't merge.
- **"Nothing to do"** must stay apart from both, or the routine notices
  (an update installed, an alert cleared) teach people to ignore the colour.
- **A fourth level**, such as splitting Urgent into "danger to life" and
  "danger to the house", would need its own response. Fire and carbon
  monoxide have their own alarms in the house, which this tablet doesn't
  replace, so nothing here needs that level.
- **A fifth**, such as "critical" over "urgent", is how alert systems grow
  until nobody can say what the levels mean. Industrial alarm practice
  settles on three or four for the same reason.

**Red is kept for Urgent alone.** If something on the wall is red every
day, a real leak looks like every other day. The maintenance board has the
same problem: today most of its tasks are overdue, so with red for overdue
the kitchen wall would be red until they're all done. So an overdue task is
Attention (amber) and a task due soon is Info (no colour): agreed by Jeff,
5 Dec 2026, in place of his first idea of 2 Dec (green, yellow, red).

## Every alert and its severity

The alerts that exist in Home Assistant today, and the planned ones, by kind.
The real list, with each one's name in Home Assistant, is in the site's
records (`shrine-network`, `inventory/homeassistant.md`), not in this
public repository.

| Alert | Area | Severity | What to check (shown with it) | Today |
|---|---|---|---|---|
| A drain-pan leak sensor is wet | Comfort | **Urgent** | The air handler's drain pan: water overflowing, the drain blocked | Planned (Zigbee sensors bought) |
| The water meter box is at 34 °F or below | Water | **Urgent** | The meter and the pipe: insulate the box, drip a faucet. The reading can be up to a day old | In place (phone alarm) |
| A burst: heavy water flow with no irrigation running | Water | **Urgent** | Every tap, toilet and the water heater; the main shut-off | Planned (needs the meter's hourly data) |
| Water running all night with no irrigation (a slow leak) | Water | Attention | Toilets running, a dripping tap, the irrigation valves | Planned |
| Freeze forecast: a night at 35 °F or colder in the next 3 days | Water | Attention | Cover the hose bibs; the season's first: blow out the sprinklers; 28 °F or colder: the backflow preventer, drip the faucets | In place, with a reminder the evening before |
| A thermostat stopped answering for 5 minutes | Comfort | Attention | The unit's condensate float switch may have shut it off; its power | In place |
| Heating or cooling ran 60 minutes without a break | Comfort | Attention | A clogged condensate drain; a filter; a door left open | In place; 60 minutes to tune in summer |
| The irrigation controller is offline | Water | Attention | Its plug, and the GFCI outlet it hangs on (both happened in Nov 2026) | Planned |
| A maintenance task is overdue | Maintenance | Attention | The task's own description (doc 08) | In place, as the board's status |
| A sensor is quiet or its battery is low | System | Attention | Which sensor, and its battery | Planned |
| A Home Assistant backup failed, or the Pi is unwell (power, heat) | System | Attention | For Jeff | Planned |
| A maintenance task is due soon | Maintenance | Info | When it is due | In place, as the board's status |
| An alert cleared ("the thermostat answers again") | Any | Info | Nothing | In place, as a phone message |
| Home Assistant is about to update, or has updated | System | Info | Nothing | In place |
| The washer or dryer finished | Laundry | Info | Nothing | Later (doc 15) |

**Who sees it.** The System alerts are for Jeff and go to his phone; the
tablet shows only what a Father can see to or should know about. The phone
alerts go to Jeff's phone only today. **Urgent goes to the maintainers**
(Jeff, 6 Dec 2026): several people, whose list is kept in Home Assistant,
not here, so adding or removing someone is a change in Home Assistant with
no release, and no name is ever in this public repository. How Home
Assistant holds the list (a notification group, or a label on people) is the
site's to choose, through its loop (`../shrine-network`); the tablet neither
reads nor sends to it.

**When the tablet can't reach Home Assistant**, that is not an alert from
the house; the tablet says so itself and never shows a green it can't vouch
for (doc 05).

## How an alert reaches the tablet (proposed)

Home Assistant holds the alerts; the tablet only shows them. Today each
alert is an automation that sends a phone notification, and the tablet
can't see a notification.

So each alert becomes **a binary sensor in Home Assistant** (on while the
condition holds), carrying its severity, its title and what to check. The
phone notifications are then automations on those sensors, so the phone and
the tablet always agree. The tablet subscribes to every sensor with an
alert **label** (doc 07), so a new alert needs no change to the tablet and
no entity name in this repository.

The change to Home Assistant's side is made from the site's records, through
its change loop (`shrine-network`), one kind of alert at a time.

## What the tablet reads (built, MVP PR 5)

The contract the site's alert sensors meet, so a new alert needs no
release:

| | |
|---|---|
| **Which** | every entity with the label `alert` (label id), read from the registry's list for display, which a non-admin user may read. A binary sensor with a `severity` attribute is taken too, in case that list is refused to the tablet's user |
| **On** | state `on`; `unavailable` or `unknown` is shown as Info, "no reading", and keeps Home's corner from saying "All well" |
| `severity` | `urgent`, `attention` or `info`; Attention when missing |
| `title` | a few words, "Water at the air handler"; the friendly name when missing |
| `check` | what to check, one sentence (rule 1) |
| `cleared` | optional: what it says once clear, "the drain pan is dry"; else "cleared" |
| **Since** | the state's last change |
| **Cleared lately** | Home Assistant's history of those entities, the last three days: each on that went off |

The maintenance board's overdue and due-soon tasks are alerts the tablet
makes itself from the board (doc 08), one line each on Alerts with the
board a tap away; each overdue task counts in Home's corner.

**Asked of the site**: the label and these attributes on the alert sensors
as they are made, starting with the meter box freeze and the drain pans;
and a check that the tablet's user can read the registry's list.

## Rules for every alert

1. **It says what to check**, in a sentence a Father can act on.
2. **It clears by itself** when its condition clears, and says so as Info.
3. **No escalation** in the first version: an Attention alert left alone
   stays Attention. (A thermostat offline during a freeze is the case that
   may need it later.)
4. **Late data says it is late.** The water meter reports a few times a day,
   so an alert built on it shows the reading's time.
5. **No alert fires again and again** for the same condition. Once, then
   once when it clears.

## Open questions

1. ~~**Who gets Urgent on their phone**: Jeff only, or every Father with
   the app?~~ The maintainers, a list kept in Home Assistant (Jeff, 6 Dec
   2026; "Who sees it", above). Attention stays with Jeff's phone unless
   he says otherwise.
2. **Does the tablet make a sound for Urgent**, and at night too? A sound in
   an empty kitchen at 3 a.m. helps nobody; the phone alarm is what wakes
   someone. **Agreed** (Jeff, 6 Dec 2026): one chime when an Urgent alert
   begins, during the hours the screen is on, and never repeated (built:
   the shell asks the core every five seconds, `mobile.Urgent`, and keeps
   the last chimed on disk, so a restart doesn't chime it again); silent at
   night, when the screen wakes but the phone is what wakes a person. A
   chime that repeats in an empty kitchen gets the tablet unplugged.
3. **Can a Father acknowledge an alert on the tablet** ("I've seen it"), and
   does that hide it, or only mark who saw it? **Agreed** (6 Dec 2026): not
   in the first version. It would be the tablet's second write to Home
   Assistant, after Done, and doc 07 allows only Done; and an alert that a
   touch hides is still a burst pipe. An alert leaves the screen when its
   sensor clears, and stays in "cleared in the last days".
4. **The thresholds of the planned water alerts** (how heavy is a burst, how
   much flow is "all night"), to set from the meter's own history (doc 10).
   **Agreed** (6 Dec 2026): from the history since 2020: the highest hour of
   ordinary indoor use, and the lowest night-time flow on nights nobody was
   up, give a first threshold each, proposed with their numbers in the
   site's loop. The sensors are Home Assistant's; the tablet only shows
   them.
