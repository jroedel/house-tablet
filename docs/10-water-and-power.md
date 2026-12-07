# 10 — Water and power

Status: agreed (Jeff, 6 Dec 2026).

How much water and power the house uses, measured against itself: this
month so far against last month and last year, in gallons, kWh and dollars
(Jeff, 30 Nov 2026); for water, a day's use against a day's use (Jeff,
7 Dec 2026; below). Calendar months are the yardstick
because they are fixed, and the bills come in them. Jeff calls this
**ecological monitoring**: the point is to use less, and to see whether a
change worked.

**In this order** (Jeff, 6 Dec 2026): **water first**, then electricity,
and the heating's propane last, if at all.

## Water

- **What is measured.** The house's city meter, through the water utility's
  meter portal, now in Home Assistant (5 Dec 2026). It reports a few times a
  day, so the latest hour can be up to a day old. Its history goes back to
  2020, exported by Jeff.
- **Irrigation apart.** The irrigation is behind the same meter. The
  irrigation controller has its own flow meter, so **indoor = the meter
  minus irrigation**, hour by hour (Jeff, 30 Nov 2026). Irrigation is most
  of the summer's water, so a month's total says little without the split.
- **Indoor water is the house's** (Jeff, 7 Dec 2026): when the irrigation
  is measured, Home shows indoor water ("Indoor water this month"), and
  every gallons-a-day comparison, on Home and on the water screen, is of
  indoor water, so the Fathers see the water they are responsible for. The
  irrigation is on the water screen, beside it. A past month the
  irrigation has no record of isn't compared: the meter alone would be
  irrigation and all. Indoor water is counted only over the hours the
  meter has reported: the irrigation's record is current, the meter's up
  to a day behind.
- **What it shows** (not how; doc 05 and doc 06 decide that):
  - gallons month to date, indoor and irrigation apart;
  - **gallons a day** against last month's and against the same month
    last year (Jeff, 7 Dec 2026, in place of "against the same day"):
    - this month's gallons over the time its readings cover, up to the
      newest one, not up to now; last month and last year over the whole
      month;
    - why: the house doesn't use more at the start of a month than at the
      end, so the question is whether it is using more than usual, not
      more than it had by the same date. And the meter reports a few times
      a day (at weekends once), so a total up to the newest reading against
      last month's up to now's date always leaned towards "less";
    - nothing before a whole day of readings: on the 1st a few hours'
      average is noise, one laundry morning reading as "40% more";
    - on Home, "5% more a day than November", and within 2% "About the
      same as November";
  - **the newest reading**, always: "Last reading 6:00 a.m.", on Home
    under the comparison and on the water screen. A total that hasn't moved
    since last night otherwise reads as the house using nothing;
  - dollars month to date, from the utility's rates;
  - the day's use, so a normal night and an unusual one can be told apart.
- **What it feeds:** the water alerts (doc 09): the meter box freeze, a
  burst, water running all night.

## Power

- **What is measured.** Nothing yet. Two sources, both decided:
  - **The electric utility's own data** (its Home Assistant integration):
    daily kWh and cost, about a day late. Needs Jeff's sign-in to the
    utility account.
  - **Live power** from current clamps on the house's feeders, fitted by an
    electrician. The utility meter's own radio is encrypted and closed to
    customers.
- **What it shows:** kWh and dollars month to date, against the same day
  last month and last year, with a forecast for the whole month; once the
  clamps are in, the power right now.
- **Where it goes, appliance by appliance**: smart plugs with power
  metering on the fridge and the washer, and a clamp on the dryer's
  circuit, for experiments: a week's baseline, then one change at a time
  (Jeff, 1 Dec 2026). The results are shown once, as findings, not as a
  live screen.

## Heating and cooling: how economically we use them

Jeff asked whether this needs a metric of our own. **Mostly no.** The
standard measure already exists, and the part that is ours is fitted to
this house after a year of data.

**The standard measure: use per degree-day.** A degree-day is how far a
day's mean outdoor temperature is from 65 °F: a 45 °F day is 20 heating
degree-days, an 85 °F day 20 cooling degree-days. Dividing the heating
system's use by the heating degree-days takes the weather out, so a cold
month isn't mistaken for waste. It is how utilities and energy auditors
compare a building with itself across years.

**Use** starts as run time and becomes energy:

1. **Run hours per degree-day**, per system, from now. Home Assistant
   already records when each system heats or cools (since 30 Nov 2026),
   and the outdoor temperature from the forecast service, hourly.
2. **kWh per cooling degree-day** once the electric utility's data is in.
   The heating burns propane from a tank, refilled now and then, with no
   meter known (Jeff, 6 Dec 2026), so the heating stays in run hours; fuel
   for it is open question 6, and last.

**What is ours, after a year**: the house's own expected use. With a full
year of daily run time against outdoor temperature, each system gets its
own line: how many hours it should run on a day this cold or this hot,
including the temperature at which it starts to run at all (the house's
balance point, rarely exactly 65 °F). The rating is then:

> **this period's use ÷ the use expected for its weather**

shown as plain words, for example **"12% less than usual for this
weather"**. It rates how the house is run, not the house: better
insulation would show up as a new normal, set point changes as a better or
worse rating.

**What it measures well**: the effect of set points and holds, the
default-and-revert plan (each zone going back to its default after a
change), and a unit starting to fail (running longer for the same weather).

**Why not a ready-made rating**: the national scores rate the building
itself (its insulation, its equipment), or rate commercial buildings
against others; neither says whether this winter was run better than last.

### The year starts when the data does

| Needed for the rating | Recorded? |
|---|---|
| Run time per system, hourly | Yes, since 30 Nov 2026, hourly kept forever |
| Set points and holds per zone | Yes, since 30 Nov 2026 |
| Outdoor temperature, hourly | Yes, from the forecast service; the outdoor thermometer, which measures the real thing, has been silent since 4 Dec 2026 |
| Electricity, daily | No: needs the utility sign-in |
| Propane, for the heating (Jeff, 6 Dec 2026) | No, and last in priority: a buried tank, refilled now and then, no meter known (open question 6) |
| Each system's capacity and stages | No: read off the outdoor units and furnaces, to turn run hours into energy |

So the earliest a rating can be defined is **December 2027**, from the
first full year. Until then the tablet shows the plain numbers: run hours
and degree-days this month.

## What the tablet reads

Water and power (built, MVP PR 4) reads only Home Assistant's long-term
statistics, hourly, named in the `house` setting (doc 11), and keeps what
it read for ten minutes:

| Setting | A statistic of | Today |
|---|---|---|
| `water.meter` | the city meter, gallons, rising | built (5 Dec 2026) |
| `water.irrigation` | the controller's flow, gallons, rising | **in the site** (7 Dec 2026): an external statistic, every hour from June 2025, zeros included, filled from the controller's runs |
| `heating` | each system's 0/1 sensor, a measurement: the hourly means add up to the hours it ran | **in the site** (`sensor.heating_<system>_system`); read as means rather than asking for counters, which would start from zero (Jeff, 6 Dec 2026) |
| `cooling` | the same for the cooling, each system's 0/1 sensor beside its heating one | **in the site**, since 30 Nov 2026; built (6 Dec 2026), **asked of the site** to name them in the house setting |
| `outdoor` | the outdoor temperature, a measurement | **asked of the site**: the forecast's temperature as a sensor with statistics, until the outdoor thermometer speaks again |

Indoor is the meter less irrigation in the same hour, never below zero.
Degree-days are counted on the month's whole days, from the mean of each
day's hours, against 65 °F: below it for the heating, above it for the
cooling.

**Heating and cooling on Home are seasonal** (Jeff, 6 Dec 2026). Each
shows in the months it runs and the month after: at least half an hour
this month, or in the whole of last month, which is what keeps the heating
on Home on 1 December before it has run. In spring and autumn, when both
run, both show; when neither is in season, the heating's line, so Home
keeps its middle line. Home is three lines most of the year rather than
one of them "0 hours" for half of it. Water and power shows both all year:
it is where the year is looked at. A month the meter has no record of shows no
comparison rather than a comparison with zero. A meter whose statistics
an integration imports starts its sum at the register, and Home Assistant
answers the first hour it ever has with the whole register as its change:
that hour isn't counted, its use being unknown, so a meter added mid-month
counts from its second hour (found going live, 6 Dec 2026).

## Open questions

1. ~~**What heats the house**: gas furnaces, heat pumps, or electric
   strips, per system?~~ Gas heaters, on propane from a buried tank (Jeff,
   6 Dec 2026). The heating is rated by run hours, the cooling by run hours
   and then kWh.
2. **The utility sign-in** for daily electricity (Jeff's to give). Jeff is
   getting access (6 Dec 2026).
3. **Water and power rates** for the dollar figures: from the bills, or the
   utilities' published rates? **Agreed** (6 Dec 2026): the published rate
   schedules, kept as configuration (doc 11), not code, and checked once
   against a real bill; a rate change is then a setting, and the screen says
   "about", since taxes and fixed charges are left out.
4. **Last year's power**: how far back the utility's data goes when it is
   first connected.
5. **The rating's words**: is "12% less than usual for this weather" the
   form the Fathers would read, or a simpler three-way (better, as usual,
   worse)? **Agreed** (6 Dec 2026): the three-way words as the headline
   ("Better than usual for this weather"), with the percentage small beside
   them for whoever wants it. Read from across a kitchen, the words carry; a
   difference within a few percent is "as usual", so the rating doesn't
   flicker on noise. Decided with the rating itself, after a year of data.
6. **The propane, if ever** (last, after water and electricity; Jeff,
   6 Dec 2026). The tank is buried and refilled now and then; whether it has
   a meter isn't known, so daily use can't be read. If it comes: the
   refills, gallons and dates from the supplier's bills, against the
   heating degree-days between them, which is enough for a yearly line and
   nothing finer. Until then the heating's run hours per degree-day
   (above) need no fuel data at all.
7. **Power a day, like water?** Water compares a day's use with a day's
   use over whole months (7 Dec 2026). Power is written above as "against
   the same day", and its utility data is also about a day late, so the
   same reasons would apply. Decided when power is built.
