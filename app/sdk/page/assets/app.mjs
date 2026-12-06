// The pages' one script. Plain ES module, no build step
// (.claude/skills/writing-go-web/SKILL.md). It keeps Home's clock current,
// lines its left column up on one edge, and takes the screen again when the
// house changes. The page works without it: the time it was drawn at, a few
// pixels staggered, and what the house was when it was drawn.

const days = ["Sunday", "Monday", "Tuesday", "Wednesday", "Thursday", "Friday", "Saturday"];
const months = ["January", "February", "March", "April", "May", "June", "July",
  "August", "September", "October", "November", "December"];

// clockText is the time and the date as Home shows them: "10:42" and
// "Saturday, 5 December". The same words as the Go core draws the page with
// (app/domain/homeapp), so the first tick changes nothing but the minute.
// Twelve-hour, with no a.m. or p.m.: nobody in a kitchen at 10:42 wonders
// which one it is, and the screen is off at night (docs/05).
export function clockText(d) {
  const h = d.getHours() % 12 || 12;
  const m = String(d.getMinutes()).padStart(2, "0");

  return {
    time: `${h}:${m}`,
    date: `${days[d.getDay()]}, ${d.getDate()} ${months[d.getMonth()]}`,
  };
}

// inkShift is how far to move a text left so that its ink, not its box,
// starts at the box's left edge: the first character's side bearing, from
// the browser's own measurement of it (TextMetrics). actualBoundingBoxLeft
// is how far the ink reaches left of the text's start; a glyph whose ink
// begins to the right of it, as most do, gives a negative number, which is
// the margin wanted. Rounded to a hundredth, so a tick that changes nothing
// writes the same value.
export function inkShift(metrics) {
  return Math.round(metrics.actualBoundingBoxLeft * 100) / 100;
}

// alignInk puts each [data-ink] element's ink on Home's one left edge
// (Jeff, 6 Dec 2026; docs/06). The bearing changes with the character: a
// "1" in the time's Ubuntu Light starts 18px into its box, a "9" 11px, so
// it is measured again whenever the text changes, not set once in CSS.
let ink;
function alignInk() {
  ink ??= document.createElement("canvas").getContext("2d");

  for (const el of document.querySelectorAll("[data-ink]")) {
    const text = el.textContent.trim();
    if (!text) continue;

    const cs = getComputedStyle(el);
    ink.font = `${cs.fontStyle} ${cs.fontWeight} ${cs.fontSize} ${cs.fontFamily}`;
    el.style.marginLeft = `${inkShift(ink.measureText(text[0]))}px`;
  }
}

function tick() {
  const now = new Date();
  const { time, date } = clockText(now);

  for (const el of document.querySelectorAll("[data-clock-time]")) el.textContent = time;
  for (const el of document.querySelectorAll("[data-clock-date]")) el.textContent = date;

  // After the fonts have loaded: measured before, the bearing would be the
  // fallback font's.
  document.fonts.ready.then(alignInk);

  // Next on the minute, rather than every second: the screen changes once a
  // minute and the tablet has nothing to gain from waking sixty times.
  setTimeout(tick, 60_000 - (now.getSeconds() * 1000 + now.getMilliseconds()) + 50);
}

// live follows /events (app/sdk/live): each event means the house changed,
// never what, so the page fetches itself again and takes the new body. One
// fetch at a time; an event during one asks for one more after it.
function live() {
  if (typeof EventSource === "undefined") return;

  let busy = false;
  let again = false;

  async function refresh() {
    if (busy) {
      again = true;
      return;
    }
    busy = true;

    try {
      const resp = await fetch(location.href, { credentials: "same-origin" });
      if (resp.ok) {
        const doc = new DOMParser().parseFromString(await resp.text(), "text/html");
        document.body.className = doc.body.className;
        document.body.replaceChildren(...doc.body.childNodes);
        document.fonts.ready.then(alignInk);
      }
    } catch {
      // The core is restarting, or gone: the shell reopens the page when
      // it is back. Until then the screen keeps what it shows.
    } finally {
      busy = false;
      if (again) {
        again = false;
        refresh();
      }
    }
  }

  new EventSource("/events").addEventListener("change", refresh);
}

if (typeof document !== "undefined") {
  if (document.querySelector("[data-clock-time]")) tick();
  live();
}
