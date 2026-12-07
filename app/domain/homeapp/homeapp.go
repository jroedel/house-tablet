// Package homeapp is Home: the screen the kitchen sees all day
// (docs/05-screens.md, docs/06-brand-and-look.md;
// design/mockups/screens-calm.html).
//
// Calm by design: from across the kitchen it should look fine nearly all the
// time. The time and the date, the weather under them, water and the
// heating or cooling in season this month down the side, and in the corner
// the one thing it can vouch
// for. Never a green it can't vouch for (docs/05): "All well" only when
// Home Assistant answers and every alert has been read and is off; a count
// of what to see to when something is Attention; out of reach, it says so,
// and the numbers fade and carry their age.
//
// Only an Urgent alert changes the whole screen (docs/09): red, what it
// is, what to check, since when, and the way to Alerts.
package homeapp

import (
	"embed"
	"fmt"
	"math"
	"net/http"
	"slices"
	"strconv"
	"time"

	"github.com/jroedel/house-tablet/app/sdk/page"
	"github.com/jroedel/house-tablet/business/domain/alert/alertbus"
	"github.com/jroedel/house-tablet/business/sdk/house"
)

//go:embed templates
var templates embed.FS

// House is what Home reads: the house now (business/sdk/house).
type House interface {
	Snapshot() house.Snapshot
}

// Alerts is what Home reads of the alerts (business/domain/alert/alertbus).
type Alerts interface {
	Urgent() []alertbus.Alert
	ToSeeTo() int
	Unchecked() bool
}

// Config is what the app needs.
type Config struct {
	Render *page.Renderer
	House  House
	Alerts Alerts

	// Location is the tablet's time zone, as the shell reports it. Go on
	// Android can't always find the local zone by itself (mobile/), and a
	// kitchen clock an hour out is worse than none.
	Location *time.Location

	// Now is the clock; tests set their own.
	Now func() time.Time
}

// App holds the handlers.
type App struct{ cfg Config }

// New parses Home.
func New(cfg Config) (*App, error) {
	if cfg.Location == nil {
		cfg.Location = time.Local
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}

	if err := cfg.Render.Add("home", templates, "templates/home.html"); err != nil {
		return nil, err
	}
	cfg.Render.DrawsUrgent("home")

	return &App{cfg: cfg}, nil
}

// View is what Home's template is given.
type View struct {
	Time string // "10:42"
	Date string // "Saturday, 5 December"

	Corner Corner

	// Weather is today's forecast, or nil: not configured, or not yet heard.
	Weather *Weather

	// Connected is false before the house is configured: the side then says
	// what will be there, not empty boxes.
	Configured bool

	// Stale is true when Home Assistant can't be reached: what is shown is
	// what was last known, faded, each with its age.
	Stale bool

	Side []Measure

	// Urgent is the newest Urgent alert, or nil; with it, Home is red.
	Urgent *Urgent
}

// Urgent is Home when an Urgent alert is on.
type Urgent struct {
	Title, Check, Since string
	More                int
}

// Corner is the top corner: an icon, by name, and its words, and where a
// tap on it goes, if anywhere.
type Corner struct {
	Icon  string // "ok", "info", "off", "attn"
	Text  string
	Plain bool   // drawn without its pill: nothing to see to
	Href  string // "/alerts"
}

// Weather is the line under the date.
type Weather struct {
	Icon  string // a symbol in home.html: sun, partly, cloud, rain, snow, storm, fog, wind, night
	Words string // "Partly cloudy"
	Temps string // "high 64°, low 41°"
}

// Measure is one entry down the side.
type Measure struct {
	Label string // "Water this month"
	Value string // "2,870", or words when Muted
	Unit  string // "gallons"
	Note  string // "6% less a day than November"
	AsOf  string // "Last reading 6:00 a.m." for water; "As of 9:15 this morning" for the rest, when stale
	Muted bool   // a value in words: "Not connected yet"
}

// Home draws Home.
func (a *App) Home(w http.ResponseWriter, r *http.Request) {
	now := a.cfg.Now().In(a.cfg.Location)

	var snap house.Snapshot
	if a.cfg.House != nil {
		snap = a.cfg.House.Snapshot()
	}

	v := view(now, snap, a.cfg.Location)

	if a.cfg.Alerts != nil {
		// Urgent, even out of reach: the last known Urgent is still red,
		// since a burst pipe doesn't stop because the Wi-Fi did.
		if u := a.cfg.Alerts.Urgent(); len(u) > 0 {
			v.Urgent = &Urgent{Title: u[0].Title, Check: u[0].Check, More: len(u) - 1}
			if !u[0].Since.IsZero() {
				v.Urgent.Since = "Since " + page.When(u[0].Since.In(a.cfg.Location), now)
			}
		}

		if snap.Status == house.Connected {
			switch n := a.cfg.Alerts.ToSeeTo(); {
			case n > 0:
				// Something to see to this week (docs/09, Attention): only
				// the corner changes, a small amber triangle and a count.
				v.Corner = Corner{Icon: "attn", Text: fmt.Sprintf("%d to see to", n), Href: "/alerts"}
			case a.cfg.Alerts.Unchecked():
				v.Corner = Corner{Icon: "info", Text: "Can't check everything", Href: "/alerts"}
			default:
				v.Corner = Corner{Icon: "ok", Text: "All well", Plain: true, Href: "/alerts"}
			}
		}
	}

	a.cfg.Render.Render(w, r, http.StatusOK, "home", v)
}

// view is Home for the house as it is now.
func view(now time.Time, s house.Snapshot, loc *time.Location) View {
	v := clock(now)
	v.Corner = corner(s.Status)
	v.Configured = s.Status != house.NotConfigured
	v.Stale = s.Status == house.Unreachable || s.Status == house.Refused

	if s.Weather.Known {
		v.Weather = weather(s.Weather)
	}

	if !v.Configured {
		return v
	}

	// Indoor water when the irrigation is measured (Jeff, 7 Dec 2026): the
	// water the house itself is responsible for, with the irrigation on
	// the water screen.
	water := Measure{Label: "Water this month", Unit: "gallons"}
	if s.Water.Indoor {
		water.Label = "Indoor water this month"
	}
	switch {
	case s.Water.Known:
		water.Value = page.Thousands(s.Water.Value)
		water.Note = waterNote(s.Water, now)

		// Always, because the meter reports a few times a day: without it
		// a total that hasn't moved since last night reads as the house
		// using nothing. The newest reading, not when Home Assistant was
		// read, which is what "As of" says elsewhere: the reading is the
		// age that matters, and the corner already says when Home
		// Assistant can't be reached.
		water.AsOf = "No readings yet this month"
		if !s.Water.Newest.IsZero() {
			water.AsOf = "Last reading " + page.When(s.Water.Newest.In(loc), now)
		}
	default:
		water.Value, water.Unit, water.Muted = "Not read yet", "", true
	}

	// The electric utility's data isn't in Home Assistant yet (docs/10).
	power := Measure{Label: "Power this month", Value: "Not connected yet", Muted: true}

	v.Side = slices.Concat([]Measure{water}, runHours(s, v.Stale, loc, now), []Measure{power})
	return v
}

// runHours is the heating's and the cooling's lines, each in season
// (house.Month.InSeason; Jeff, 6 Dec 2026): in the months it runs and the
// month after, so both in spring and autumn, when both do. When neither
// is in season, or before the first read, the heating's line as before
// (the cooling's, where only the cooling is named), so the side doesn't
// lose its middle line to a mild month or a slow start.
func runHours(s house.Snapshot, stale bool, loc *time.Location, now time.Time) []Measure {
	line := func(label string, m house.Month) Measure {
		h := Measure{Label: label, Unit: "hours"}
		if !m.Known {
			h.Value, h.Unit, h.Muted = "Not read yet", "", true
			return h
		}
		h.Value = page.Thousands(m.Value)
		if stale {
			h.AsOf = asOf(m.AsOf.In(loc), now)
		}
		return h
	}

	var out []Measure
	if s.Heating.InSeason() {
		out = append(out, line("Heating this month", s.Heating))
	}
	if s.Cooling.InSeason() {
		out = append(out, line("Cooling this month", s.Cooling))
	}
	if len(out) > 0 {
		return out
	}

	if s.Cooling.Known && !s.Heating.Known {
		return []Measure{line("Cooling this month", s.Cooling)}
	}
	return []Measure{line("Heating this month", s.Heating)}
}

func corner(s house.Status) Corner {
	switch s {
	case house.Connected:
		return Corner{Icon: "ok", Text: "Connected", Plain: true}
	case house.Connecting:
		return Corner{Icon: "info", Text: "Connecting to Home Assistant", Plain: true}
	case house.Unreachable:
		return Corner{Icon: "off", Text: "Can't reach Home Assistant"}
	case house.Refused:
		return Corner{Icon: "off", Text: "Can't sign in to Home Assistant"}
	default:
		return Corner{Icon: "info", Text: "Not connected yet", Plain: true}
	}
}

// conditions is Home Assistant's weather conditions in Home's words, and
// the icon for each.
var conditions = map[string][2]string{
	"clear-night":     {"Clear", "night"},
	"cloudy":          {"Cloudy", "cloud"},
	"exceptional":     {"Unusual weather", "cloud"},
	"fog":             {"Fog", "fog"},
	"hail":            {"Hail", "storm"},
	"lightning":       {"Thunder", "storm"},
	"lightning-rainy": {"Storms", "storm"},
	"partlycloudy":    {"Partly cloudy", "partly"},
	"pouring":         {"Heavy rain", "rain"},
	"rainy":           {"Rain", "rain"},
	"snowy":           {"Snow", "snow"},
	"snowy-rainy":     {"Sleet", "snow"},
	"sunny":           {"Sunny", "sun"},
	"windy":           {"Windy", "wind"},
	"windy-variant":   {"Windy", "wind"},
}

func weather(w house.Weather) *Weather {
	c, ok := conditions[w.Condition]
	if !ok {
		c = [2]string{"", "cloud"}
	}

	temps := "high " + degrees(w.High)
	if w.HasLow {
		temps += ", low " + degrees(w.Low)
	}

	return &Weather{Icon: c[1], Words: c[0], Temps: temps}
}

func degrees(f float64) string { return strconv.Itoa(int(math.Round(f))) + "°" }

// waterNote is this month's gallons a day against last month's, in words
// (Jeff, 7 Dec 2026, docs/10): this month over the time its readings cover,
// last month over the whole of it (house.PerDay). Nothing before a whole
// day of readings, or with no record of last month.
func waterNote(m house.Month, now time.Time) string {
	thisStart, lastStart := house.MonthWindows(now)
	this, ok := house.PerDay(m.Value, thisStart, m.Newest)
	if !ok || !m.HasLastWhole {
		return ""
	}
	last, _ := house.PerDay(m.LastWhole, lastStart, thisStart)
	return compare(this, last, lastStart.Format("January"))
}

// compare is a day's use this month against a day's use in month, in
// words: a difference within 2% is "about the same", so it doesn't flicker
// on noise (docs/10's rating, the same rule).
func compare(this, last float64, month string) string {
	if last <= 0 {
		return ""
	}

	pct := (this - last) / last * 100
	switch {
	case math.Abs(pct) < 2:
		return "About the same as " + month
	case pct < 0:
		return fmt.Sprintf("%d%% less a day than %s", int(math.Round(-pct)), month)
	default:
		return fmt.Sprintf("%d%% more a day than %s", int(math.Round(pct)), month)
	}
}

// asOf is how old a value is, in a kitchen's words: "As of 9:15 this
// morning", "As of yesterday, 4:30", "As of 3 December".
func asOf(t, now time.Time) string {
	if t.IsZero() {
		return ""
	}

	day := func(x time.Time) time.Time { y, m, d := x.Date(); return time.Date(y, m, d, 0, 0, 0, 0, x.Location()) }
	today := day(now)

	switch day(t) {
	case today:
		part := "this morning"
		switch {
		case t.Hour() >= 17:
			part = "this evening"
		case t.Hour() >= 12:
			part = "this afternoon"
		}
		return "As of " + t.Format("3:04") + " " + part
	case today.AddDate(0, 0, -1):
		return "As of yesterday, " + t.Format("3:04")
	default:
		return "As of " + t.Format("2 January")
	}
}

// clock is the time and the date as Home shows them, in the same words as
// the page's script keeps them (app/sdk/page/assets/app.mjs, clockText):
// twelve-hour with no a.m. or p.m., and the day before the month.
func clock(t time.Time) View {
	return View{Time: t.Format("3:04"), Date: t.Format("Monday, 2 January")}
}
