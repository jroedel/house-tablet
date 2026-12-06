// The pages' one script. Plain ES module, no build step
// (.claude/skills/writing-go-web/SKILL.md). Today it keeps Home's clock
// current; the page works without it, showing the time it was drawn at.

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

function tick() {
  const now = new Date();
  const { time, date } = clockText(now);

  for (const el of document.querySelectorAll("[data-clock-time]")) el.textContent = time;
  for (const el of document.querySelectorAll("[data-clock-date]")) el.textContent = date;

  // Next on the minute, rather than every second: the screen changes once a
  // minute and the tablet has nothing to gain from waking sixty times.
  setTimeout(tick, 60_000 - (now.getSeconds() * 1000 + now.getMilliseconds()) + 50);
}

if (typeof document !== "undefined" && document.querySelector("[data-clock-time]")) tick();
