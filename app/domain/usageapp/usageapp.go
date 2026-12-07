// Package usageapp is Water and power (docs/10;
// design/mockups/screens-calm.html, "water"): water this month, indoor and
// irrigation apart, about what it costs, its gallons a day against last
// month's and last year's, and yesterday hour by hour; the heating's and
// the cooling's run hours; power, once there is a source.
//
// The bars and the hourly plot are SVG, drawn here with their sizes as
// attributes. The mockup sized them with inline styles, which the page's
// Content-Security-Policy (style-src 'self') refuses, rightly: the one
// exception would be for every page. One hue throughout (docs/06, and the
// data-visualisation rules: no second axis, labels in ink, the colour only
// saying "this one").
package usageapp

import (
	"context"
	"embed"
	"errors"
	"fmt"
	"log/slog"
	"math"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/jroedel/house-tablet/app/sdk/page"
	"github.com/jroedel/house-tablet/business/domain/usage/usagebus"
	"github.com/jroedel/house-tablet/business/sdk/house"
)

//go:embed templates
var templates embed.FS

// Usage is what the screen reads: the month so far.
type Usage interface {
	Configured() bool
	Report(ctx context.Context) (usagebus.Report, error)
}

// Config is what the app needs.
type Config struct {
	Log      *slog.Logger
	Render   *page.Renderer
	Usage    Usage
	House    interface{ Snapshot() house.Snapshot }
	Location *time.Location
	Now      func() time.Time
}

// App holds the handler.
type App struct{ cfg Config }

// New parses the screen.
func New(cfg Config) (*App, error) {
	if cfg.Location == nil {
		cfg.Location = time.Local
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}

	if err := cfg.Render.Add("water", templates, "templates/water.html"); err != nil {
		return nil, err
	}
	return &App{cfg: cfg}, nil
}

// View is the screen.
type View struct {
	Bar              page.Bar
	Warning          string // Home Assistant out of reach, or never reached
	Stale            bool   // what is shown is from before the warning
	Empty            string // nothing configured to show
	Water            *WaterView
	Heating, Cooling RunView
}

// WaterView is the left column.
type WaterView struct {
	Title      string // "Water, 1 to 5 December"
	Total      string // "2,870"
	Unit       string // "gallons, about $31"
	Split      bool
	Indoor     string
	Irrigation string
	Bars       []BarView // empty when there's nothing to compare with
	BarsSay    string    // "Indoor water a day" or "Gallons a day"
	Day        *DayView
	DayMissing string // yesterday not reported yet
	LastRead   string // "Last reading 6:00 a.m."
}

// BarView is one month's bar: drawn Width wide, in px.
type BarView struct {
	Label string
	This  bool
	Value string
	Width int
	D     string // the bar's outline: square at the baseline, round at its end
}

// DayView is yesterday, hour by hour.
type DayView struct {
	Width, Height int
	Cols          []ColView
	Axis          []TickView
	Split         bool // a key for indoor and irrigation
}

// ColView is one hour: its indoor and irrigation marks, as SVG paths.
type ColView struct {
	Title      string
	Indoor     string
	Irrigation string
}

// TickView is a label under the plot.
type TickView struct {
	X    float64
	Text string
}

// RunView is the right column's heating, or its cooling. Both are always
// there, unlike Home, which shows them in season: this screen is where the
// whole year is looked at. The rating that is to come is said once, under
// both (the template), not in each: twice, the column no longer fit the
// screen.
type RunView struct {
	Configured bool
	Hours      string
	Say        string
}

// Water draws Water and power.
func (a *App) Water(w http.ResponseWriter, r *http.Request) {
	now := a.cfg.Now().In(a.cfg.Location)
	v := View{Bar: page.Bar{Back: "/", BackText: "Home", Title: "Water and power", Time: now.Format("3:04")}}

	if !a.cfg.Usage.Configured() {
		v.Empty = "Water and heating show here once the tablet is connected to the house."
		a.cfg.Render.Render(w, r, http.StatusOK, "water", v)
		return
	}

	rep, err := a.cfg.Usage.Report(r.Context())
	if err != nil {
		a.cfg.Log.Warn("water and power", "err", err)
		v.Warning = a.unreachable(err)
		if rep.AsOf.IsZero() {
			a.cfg.Render.Render(w, r, http.StatusOK, "water", v)
			return
		}
		v.Warning += " These are from " + page.Clock(rep.AsOf.In(a.cfg.Location)) + "."
		v.Stale = true
	}

	if rep.Water.Configured {
		v.Water = a.water(rep, now)
	}
	v.Heating = runView(rep.Heating, "cold", "cold")
	v.Cooling = runView(rep.Cooling, "hot", "heat")

	a.cfg.Render.Render(w, r, http.StatusOK, "water", v)
}

// unreachable says why there is nothing new, in the corner's words.
func (a *App) unreachable(err error) string {
	if a.cfg.House != nil {
		switch a.cfg.House.Snapshot().Status {
		case house.Refused:
			return "Can't sign in to Home Assistant."
		case house.NotConfigured:
			return "Not connected yet."
		case house.Connecting:
			return "Connecting to Home Assistant."
		}
	}
	if errors.Is(err, house.ErrNotConnected) {
		return "Can't reach Home Assistant."
	}
	return "Home Assistant didn't answer."
}

const (
	barMax  = 280 // px: the longest of the three bars, leaving room for "1,234 a day"
	barH    = 24
	plotW   = 600
	plotH   = 70
	plotGap = 2
	radius  = 4
)

func (a *App) water(rep usagebus.Report, now time.Time) *WaterView {
	wr := rep.Water
	v := &WaterView{Total: page.Thousands(wr.Total), Unit: "gallons"}

	month := rep.Month.Format("January")
	if rep.Day == 1 {
		v.Title = "Water, 1 " + month
	} else {
		v.Title = fmt.Sprintf("Water, 1 to %d %s", rep.Day, month)
	}
	if wr.HasDollars {
		v.Unit += ", about $" + page.Thousands(wr.Dollars)
	}
	if wr.HasIrrigation {
		v.Split, v.Indoor, v.Irrigation = true, page.Thousands(wr.Indoor), page.Thousands(wr.Irrigation)
	}

	// Gallons a day (Jeff, 7 Dec 2026, docs/10): this month over the time
	// its readings cover, against the whole of last month and of this
	// month a year ago, so the bars compare the same thing on any day of
	// the month however late the meter is. None before a whole day of
	// readings, and only when there is something to compare: a single bar
	// says nothing.
	var bars []BarView
	var values []float64
	if wr.HasPerDay {
		bars = append(bars, BarView{Label: "This month", This: true, Value: perDay(wr.PerDay)})
		values = append(values, wr.PerDay)
		if wr.HasLastMonth {
			bars = append(bars, BarView{Label: rep.Month.AddDate(0, -1, 0).Format("January"), Value: perDay(wr.LastMonth)})
			values = append(values, wr.LastMonth)
		}
		if wr.HasLastYear {
			bars = append(bars, BarView{Label: rep.Month.AddDate(-1, 0, 0).Format("January 2006"), Value: perDay(wr.LastYear)})
			values = append(values, wr.LastYear)
		}
	}
	if len(bars) > 1 {
		peak := slices.Max(values)
		for i := range bars {
			bars[i].Width = 2
			if peak > 0 {
				bars[i].Width = max(2, int(math.Round(values[i]/peak*barMax)))
			}
			bars[i].D = roundEnd(0, 0, float64(bars[i].Width), barH)
		}
		v.Bars = bars
		v.BarsSay = "Gallons a day"
		if wr.HasIrrigation {
			v.BarsSay = "Indoor water a day"
		}
	}

	if !wr.LastReading.IsZero() {
		v.LastRead = "Last reading " + page.When(wr.LastReading.In(now.Location()), now)
	}
	if len(wr.Yesterday) == 0 {
		v.DayMissing = "Yesterday's readings haven't come in yet. The meter reports a few times a day."
	} else {
		v.Day = plot(wr.Yesterday, wr.HasIrrigation)
	}

	return v
}

// plot is yesterday's hours as columns: indoor at the baseline, irrigation
// on top of it, a 2px gap between them, the top of each column rounded.
func plot(hours []usagebus.Hour, split bool) *DayView {
	n := float64(len(hours))
	colW := (plotW - (n-1)*plotGap) / n

	var peak float64
	for _, h := range hours {
		peak = max(peak, h.Indoor+h.Irrigation)
	}

	height := func(v float64) float64 {
		if v <= 0 || peak <= 0 {
			return 0
		}
		return max(2, math.Round(v/peak*(plotH-4)))
	}

	d := &DayView{Width: plotW, Height: plotH, Split: split}
	for i, h := range hours {
		x := float64(i) * (colW + plotGap)
		in, irr := height(h.Indoor), height(h.Irrigation)

		c := ColView{Title: hourWords(h)}
		switch {
		case irr > 0 && in > 0:
			c.Indoor = rect(x, plotH-in, colW, in)
			c.Irrigation = roundTop(x, plotH-in-plotGap-irr, colW, irr)
		case irr > 0:
			c.Irrigation = roundTop(x, plotH-irr, colW, irr)
		case in > 0:
			c.Indoor = roundTop(x, plotH-in, colW, in)
		}
		d.Cols = append(d.Cols, c)

		// The labels go on the hours the clock reads as midnight, 6, noon
		// and 6, wherever they fall on a day with a clock change.
		switch {
		case i == 0:
			d.Axis = append(d.Axis, TickView{X: x, Text: "midnight"})
		case h.Start.Hour() == 6:
			d.Axis = append(d.Axis, TickView{X: x, Text: "6 a.m."})
		case h.Start.Hour() == 12:
			d.Axis = append(d.Axis, TickView{X: x, Text: "noon"})
		case h.Start.Hour() == 18:
			d.Axis = append(d.Axis, TickView{X: x, Text: "6 p.m."})
		}
	}
	return d
}

func hourWords(h usagebus.Hour) string {
	s := fmt.Sprintf("%s: %s gallons indoor", strings.NewReplacer("AM", "a.m.", "PM", "p.m.").Replace(h.Start.Format("3 PM")), page.Thousands(h.Indoor))
	if h.Irrigation > 0 {
		s += ", " + page.Thousands(h.Irrigation) + " irrigation"
	}
	return s
}

// runView is the heating's or the cooling's hours, and the degree-days
// they ran on: "cold" days and degree-days of "cold" for the heating, "hot"
// days and degree-days of "heat" for the cooling.
func runView(h usagebus.RunHours, days, of string) RunView {
	if !h.Configured {
		return RunView{}
	}

	v := RunView{Configured: true, Hours: page.Thousands(h.Hours)}
	switch {
	case !h.HasDegreeDays:
	case h.DegreeDays < 0.5:
		v.Say = "No " + days + " days yet this month."
	default:
		v.Say = fmt.Sprintf("On %s degree-days of %s.", page.Thousands(h.DegreeDays), of)
	}
	return v
}

// rect, roundTop and roundEnd are SVG path outlines: a mark's data end is
// rounded, 4px, and its baseline end square (docs/06).
func rect(x, y, w, h float64) string {
	return fmt.Sprintf("M%s %sh%sv%sh-%sz", f(x), f(y), f(w), f(h), f(w))
}

func roundTop(x, y, w, h float64) string {
	r := min(radius, w/2, h)
	return fmt.Sprintf("M%s %sV%sQ%s %s %s %sH%sQ%s %s %s %sV%sz",
		f(x), f(y+h), f(y+r), f(x), f(y), f(x+r), f(y), f(x+w-r), f(x+w), f(y), f(x+w), f(y+r), f(y+h))
}

func roundEnd(x, y, w, h float64) string {
	r := min(radius, w, h/2)
	return fmt.Sprintf("M%s %sH%sQ%s %s %s %sV%sQ%s %s %s %sH%sz",
		f(x), f(y), f(x+w-r), f(x+w), f(y), f(x+w), f(y+r), f(y+h-r), f(x+w), f(y+h), f(x+w-r), f(y+h), f(x))
}

func f(v float64) string { return fmt.Sprintf("%.2f", v) }

// perDay is gallons a day, as the bars say it: "675 a day".
func perDay(g float64) string { return page.Thousands(g) + " a day" }
