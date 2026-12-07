# 06 — Brand and look

Status: agreed (Jeff, 6 Dec 2026).

First mockups 5 Dec 2026, with the frontend-design
plugin: `design/mockups/` (`mockups.html`, and a PNG of each screen at the
tablet's real size, 1340 x 800).

## The base

The Schoenstatt Fathers brand kit, `../personal-tasks/brand/` (outside this repository),
derived from the Identity Manual (`source/brand-identity-manual.pdf`, which
is the authority):

- **Colours** (`tokens.json`, `tokens.css`): Shrine blue #293896, Holy City
  yellow #FFCB00, Mount Sion green #38B54A, the neutral and the ink.
- **The logo**: the horizontal lockup and the isotype (SVG and PNG), with
  their rules: the safety zone, the minimum size, the white or black version
  on any non-brand background, never recoloured or altered.
- **Type**: Ubuntu and Inter (the font files are in the kit).

## What it is drawn from

The three parts and what each must hold (docs 05, 08, 09, 10), not a
layout: the front-end design decides the layout.

## The look (decided, Jeff, 5 Dec 2026)

**Calm, nearly always** (Jeff, 5 Dec 2026, after the first mockups): from
across the kitchen the screen should look fine 95% of the time and not try
to stand out. So Home (`design/mockups/home-calm.html`) is **Shrine blue
from edge to edge**, not divided, with the isotype faint behind it: the
Identity Manual's own device (its cover and "Applications" page), the
isotype far larger than the logo, in one tint, cut by the edge. Drawn from
the kit's artwork with its proportions kept, as a **filled tint** (Jeff,
5 Dec 2026; the line drawing was mocked too, and set aside). On it: the time, large, and the
date; water, the heating or cooling in season, and power down the
right-hand side; in the top corner
a quiet "all well", or a small amber triangle and a count for Attention;
quiet outlined ways into Maintenance and Alerts. **Only Urgent shouts**: the
whole screen turns red, the sign beats slowly (not a flash; off for anyone
who asks for less motion), with what to check and one button, What to do.

The first pass (`mockups.html`, Home's top third blue and the rest light,
the three parts as columns) stood out too much for a wall that is passed
all day. Its other screens (Alerts, Maintenance, Water and power) are read
close up, after a tap.

**The screens behind Home, drawn again** (Jeff, 6 Dec 2026, "they look
right"): `design/mockups/screens-calm.html`, with a PNG of each beside it
(`calm-*.png`), supersede the first pass's. They draw what docs 05 to 10
decided since: Home with the weather under the date; Home when Home
Assistant can't be reached (the corner says so, the numbers fade with
their age, no "All well"); Maintenance by room, worst first; Done as a
question, "Done today?", with another date and Cancel; another date as the
last week's days; the log, "What was done"; Alerts, to see to and cleared
lately; Water and power, water first, with yesterday hour by hour,
irrigation stacked on indoor use; Urgent over another screen, a red band
at the top that pushes the screen down rather than covering it. Drawn on
the neutral and on Shrine blue; **the neutral, as below, was chosen**
(Jeff, 6 Dec 2026): these screens are read up close, where ink on the
neutral is crispest, and the blue bar at the top ties them to Home.

**The screens behind Home** use the brand's neutral (`#F2F2F2`) and its ink,
as lists. No cards, no
shadows: hairline rules between rows, as in the manual's own layouts.

**Type**: Ubuntu for everything read at a distance (the time at 112 px, the
sentence at 52, a part's state at 40, names at 28 to 30); Inter for what is
read up close (what to check, dates, at 20 to 23). Sizes are CSS pixels in
the WebView's 1072 x 640.

**The logo** on Home only, top left, in the manual's negative version for
the Shrine-blue ground (white shrine and wordmark, yellow arch, green hill;
manual p. 7), 140 px wide, about 25 mm on this screen: the manual's
minimum, so no smaller. Not on the other screens, which are tapped into and left
within a minute.

**Home's left column is one line** (Jeff, 6 Dec 2026): the logo, the time,
the date, the weather and the Maintenance button start at the same left
edge, one above the other, with no stagger. Their boxes all start at 48
px, but what the eye sees is the ink, so each is moved to its ink: the
logo image by its 2.35 px of transparent margin, the weather icon by its
1.6 px inset, and the time and the date by their first character's side
bearing, measured in the page by the browser's `measureText`, since it
changes with the character (a "1" in the time's Ubuntu Light starts 18 px
in, a "9" 11 px). The Maintenance button's outline is the line. Measured
on the mockups: every element within 0.8 px, one device pixel, for any
time and day.

## For this platform

HTML and CSS from the Go local web app, in an Android WebView, on a tablet
seen from across a kitchen. The frontend-design plugin fleshes the brand out
for that: the layout grid, type sizes, tiles, buttons, motion if any.

## What it must settle

1. **Brand colours vs status colours.** The statuses are doc 09's: red for
   Urgent alone, amber for Attention, no colour for Info, green for all
   well. Brand green and yellow sit close to "all well" and Attention. A status must never read as decoration, nor
   decoration as a status. It must also read for a Father with colour
   blindness (shape or word as well as colour). **Decided:** brand yellow
   and green appear only inside the logo; the statuses are their own
   colours, each with its own shape and always a word: all well
   `#0F8A6E` (a circle with a tick; a blue-leaning green, so that it
   stays apart from the red for a red-green colour-blind reader:
   checked, delta E 8.8 under deuteranopia, against 2.6 for an ordinary
   green); Attention `#F08A00` (a triangle with "!" in ink); Urgent
   `#C8102E` (an octagon; the whole screen turns red); Info grey
   (an outline circle with "i"). On Home's blue, Attention's triangle is
   a lighter amber, `#FFB21A`, which reads as the "little yellow
   triangle" Jeff asked for and stands 6.9:1 against the blue.
2. **Contrast at a distance** and in a bright kitchen. **Agreed** (6 Dec
   2026): text is ink on the neutral, white on Shrine blue, or white on the
   Urgent red, all well above 4.5:1; secondary text `#4F4A52`. To check on
   the tablet itself, on the wall, at midday.
3. **A night look** for a dark kitchen. **Decided:** none: the screen is
   off from 8 p.m. (Jeff, 5 Dec 2026, doc 03). An Urgent alert at night
   wakes the screen at full red (doc 09, open question 2 on sound).
4. **Fonts and images bundled** in the app; nothing fetched from the
   internet.
5. Where the logo goes, if anywhere, on a screen that is always on.
   **Decided:** Home only, as above.
6. **The brand's files in a public repository.** The app must bundle the
   fonts and the logo (point 4), so they will be in this repository: Ubuntu
   (Ubuntu Font Licence) and Inter (SIL Open Font Licence) allow that with
   their licence files beside them; the logo is the Fathers' own mark. The
   mockups copy them under `design/mockups/assets/` for now. **Decided**
   (Jeff, 5 Dec 2026): yes, the logo and the fonts are in the repository,
   the fonts with their licences.

Points 1, 3, 5 and 6 are decided with the look (Jeff, 5 Dec 2026). Point 2
waits for the tablet on the wall; point 4 is how the app is built (doc 02).

## Open questions

1. Contrast in the real kitchen at midday (point 2): to check on the wall.
