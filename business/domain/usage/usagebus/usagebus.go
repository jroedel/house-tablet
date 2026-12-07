// Package usagebus is the house's water and heating measured against
// itself (docs/10): this month so far, its gallons a day against the whole
// of last month's and of the same month last year, indoor and irrigation
// apart, yesterday hour by hour, and the heating's and the cooling's run
// hours on the month's degree-days.
//
// Everything is read from Home Assistant's long-term statistics, hourly,
// on request, and kept for ten minutes. The meter reports a few times a
// day, so reading more often shows nothing new; and the page is redrawn
// whenever any entity changes, which can be every two seconds, so reading
// on each redraw would put five statistics queries on Home Assistant that
// often for nothing.
//
// Power has no source yet (docs/10: the utility's sign-in), so it isn't
// here at all; the screen says so.
package usagebus

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"sync"
	"time"

	"github.com/jroedel/house-tablet/business/sdk/house"
)

// Fresh is how long a report is kept before it is read again.
const Fresh = 10 * time.Minute

// Base is the degree-day base, 65 °F: the standard one (docs/10), until the
// house's own balance point is known after a year.
const Base = 65.0

// House is what the bus needs of the house: its statistics, read.
type House interface {
	Command(ctx context.Context, cmd map[string]any) (json.RawMessage, error)
}

// Report is the month so far.
type Report struct {
	Month time.Time // the first of this month, at midnight
	Day   int       // the day of the month it runs to: "1 to 5 December"
	AsOf  time.Time // when it was read

	Water   Water
	Heating RunHours
	Cooling RunHours
}

// Water is the month's water. Gallons throughout.
type Water struct {
	Configured bool

	Total      float64
	Indoor     float64 // the meter less the irrigation, hour by hour
	Irrigation float64 // Total - Indoor, so the two always add up
	// HasIrrigation is false when the irrigation isn't measured: then
	// Indoor is the whole meter, and the screen doesn't split it.
	HasIrrigation bool

	Dollars    float64 // about: the published rate, no taxes or fixed charges
	HasDollars bool

	// Gallons a day (Jeff, 7 Dec 2026, docs/10): this month over the time
	// its readings cover, up to the newest (house.PerDay), against the
	// whole of last month and the whole of this month a year ago.
	// HasPerDay is false before a whole day of readings; HasLastMonth and
	// HasLastYear are false when the meter has no record then. When the
	// irrigation is measured, all three are indoor water, so the
	// comparison is of the water the house itself is responsible for
	// (Jeff, 7 Dec 2026), and a month the irrigation has no record of
	// isn't compared.
	PerDay                    float64
	HasPerDay                 bool
	LastMonth, LastYear       float64
	HasLastMonth, HasLastYear bool

	Yesterday   []Hour    // midnight to midnight; empty when not yet reported
	LastReading time.Time // the end of the newest hour the meter reported
}

// Hour is one hour of water.
type Hour struct {
	Start              time.Time
	Indoor, Irrigation float64
}

// RunHours is the month's heating, or its cooling.
type RunHours struct {
	Configured bool
	Hours      float64 // run hours, all systems together

	// DegreeDays is the month's whole days so far, from the outdoor
	// temperature's hourly means: heating degree-days for the heating,
	// cooling degree-days for the cooling.
	DegreeDays    float64
	HasDegreeDays bool
}

// Bus reads the month's use.
type Bus struct {
	house House
	cfg   house.Config
	now   func() time.Time
	loc   *time.Location

	mu   sync.Mutex
	last Report
	has  bool
}

// New is the bus for a house described by cfg.
func New(h House, cfg house.Config, now func() time.Time, loc *time.Location) *Bus {
	if now == nil {
		now = time.Now
	}
	if loc == nil {
		loc = time.Local
	}
	return &Bus{house: h, cfg: cfg, now: now, loc: loc}
}

// Configured is whether there is anything to read at all.
func (b *Bus) Configured() bool {
	return b.cfg.Water.Meter != "" || len(b.cfg.Heating) > 0 || len(b.cfg.Cooling) > 0
}

// Report is the month so far, read again when the last read is older than
// Fresh or from another day. When Home Assistant doesn't answer it returns
// the last report it had, if any, with the error, so the screen can show
// what was known and how old it is.
func (b *Bus) Report(ctx context.Context) (Report, error) {
	b.mu.Lock()
	defer b.mu.Unlock()

	now := b.now().In(b.loc)
	if b.has && now.Sub(b.last.AsOf) < Fresh && day(now).Equal(day(b.last.AsOf.In(b.loc))) {
		return b.last, nil
	}

	r, err := b.read(ctx, now)
	if err != nil {
		if b.has {
			return b.last, err
		}
		return Report{}, err
	}

	b.last, b.has = r, true
	return r, nil
}

func (b *Bus) read(ctx context.Context, now time.Time) (Report, error) {
	thisStart, lastStart := house.MonthWindows(now)
	yearStart, yearEnd := YearWindow(now)
	today := day(now)

	r := Report{Month: thisStart, Day: now.Day(), AsOf: now}

	if w := b.cfg.Water; w.Meter != "" {
		ids := []string{w.Meter}
		if w.Irrigation != "" {
			ids = append(ids, w.Irrigation)
		}

		cur, err := b.hours(ctx, ids, thisStart, now, "change")
		if err != nil {
			return r, fmt.Errorf("water this month: %w", err)
		}

		r.Water.Configured = true
		r.Water.HasIrrigation = w.Irrigation != ""
		r.Water.Total, r.Water.Indoor = split(cur[w.Meter], cur[w.Irrigation])
		r.Water.Irrigation = r.Water.Total - r.Water.Indoor
		if w.DollarsPerGallon > 0 {
			r.Water.Dollars, r.Water.HasDollars = r.Water.Total*w.DollarsPerGallon, true
		}

		// Indoor when the irrigation is measured, the whole meter when not
		// (split gives the whole meter as indoor then).
		r.Water.PerDay, r.Water.HasPerDay = house.PerDay(r.Water.Indoor, thisStart, newest(cur[w.Meter]))

		// A month the meter has no record of isn't a month of zero: a meter
		// added last week has nothing to compare with, and says so. Nor,
		// for indoor water, is a month the irrigation has no record of.
		past := func(start, end time.Time) (float64, bool) {
			rows, err := b.hours(ctx, ids, start, end, "change")
			if err != nil || len(rows[w.Meter]) == 0 || (w.Irrigation != "" && len(rows[w.Irrigation]) == 0) {
				return 0, false
			}
			_, in := split(rows[w.Meter], rows[w.Irrigation])
			return house.PerDay(in, start, end)
		}
		r.Water.LastMonth, r.Water.HasLastMonth = past(lastStart, thisStart)
		r.Water.LastYear, r.Water.HasLastYear = past(yearStart, yearEnd)

		yest, err := b.hours(ctx, ids, today.AddDate(0, 0, -1), today, "change")
		if err == nil {
			r.Water.Yesterday = byHour(yest[w.Meter], yest[w.Irrigation], today.AddDate(0, 0, -1), today, b.loc)
		}
		r.Water.LastReading = newest(slices.Concat(cur[w.Meter], yest[w.Meter]))
	}

	if len(b.cfg.Heating) > 0 || len(b.cfg.Cooling) > 0 {
		// The outdoor temperature's whole days, read once for both kinds
		// of degree-day.
		var temps []row
		if id := b.cfg.Outdoor; id != "" && today.After(thisStart) {
			if rows, err := b.hours(ctx, []string{id}, thisStart, today, "mean"); err == nil {
				temps = rows[id]
			}
		}

		var err error
		if len(b.cfg.Heating) > 0 {
			if r.Heating, err = b.runHours(ctx, b.cfg.Heating, thisStart, now); err != nil {
				return r, fmt.Errorf("heating this month: %w", err)
			}
			if len(temps) > 0 {
				r.Heating.DegreeDays, r.Heating.HasDegreeDays = DegreeDays(temps, b.loc), true
			}
		}
		if len(b.cfg.Cooling) > 0 {
			if r.Cooling, err = b.runHours(ctx, b.cfg.Cooling, thisStart, now); err != nil {
				return r, fmt.Errorf("cooling this month: %w", err)
			}
			if len(temps) > 0 {
				r.Cooling.DegreeDays, r.Cooling.HasDegreeDays = CoolingDegreeDays(temps, b.loc), true
			}
		}
	}

	return r, nil
}

// runHours adds up the hourly means of 0/1 sensors, one per system, from
// start to end: an hour's mean is the share of it the system ran, so the
// means add up to its run hours (house.Config.Heating).
func (b *Bus) runHours(ctx context.Context, ids []string, start, end time.Time) (RunHours, error) {
	cur, err := b.hours(ctx, ids, start, end, "mean")
	if err != nil {
		return RunHours{}, err
	}

	h := RunHours{Configured: true}
	for _, id := range ids {
		for _, r := range cur[id] {
			if r.Mean != nil {
				h.Hours += *r.Mean
			}
		}
	}
	return h, nil
}

// row is one hour of a statistic, as Home Assistant answers it.
type row struct {
	Start  time.Time
	Change *float64
	Mean   *float64
}

// hours reads the statistics of ids between start and end, hour by hour,
// in gallons and °F, whatever the house's own units. For a counter, the
// first row's change is nil when it is the statistic's first row ever,
// which carries the meter's register rather than an hour's use
// (house.FirstChangeKnown).
func (b *Bus) hours(ctx context.Context, ids []string, start, end time.Time, kind string) (map[string][]row, error) {
	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	types := []string{kind}
	if kind == "change" {
		types = append(types, "sum")
	}
	raw, err := b.house.Command(ctx, map[string]any{
		"type":          "recorder/statistics_during_period",
		"start_time":    start.UTC().Format(time.RFC3339),
		"end_time":      end.UTC().Format(time.RFC3339),
		"statistic_ids": ids,
		"period":        "hour",
		"types":         types,
		"units":         map[string]string{"volume": "gal", "temperature": "°F"},
	})
	if err != nil {
		return nil, err
	}

	type answer struct {
		Start  float64  `json:"start"` // milliseconds since 1970
		Change *float64 `json:"change"`
		Sum    *float64 `json:"sum"`
		Mean   *float64 `json:"mean"`
	}
	var got map[string][]answer
	if err := json.Unmarshal(raw, &got); err != nil {
		return nil, fmt.Errorf("reading statistics: %w", err)
	}

	out := make(map[string][]row, len(got))
	for id, rs := range got {
		// Home Assistant answers in order of time; sorted anyway, because
		// which row is first is now a question that matters.
		slices.SortFunc(rs, func(a, b answer) int { return cmp.Compare(a.Start, b.Start) })

		for i, r := range rs {
			change := r.Change
			if kind == "change" && i == 0 {
				known, err := house.FirstChangeKnown(ctx, b.house, id, start, r.Change, r.Sum)
				if err != nil {
					return nil, err
				}
				if !known {
					change = nil
				}
			}
			out[id] = append(out[id], row{Start: time.UnixMilli(int64(r.Start)), Change: change, Mean: r.Mean})
		}
	}
	return out, nil
}

// split is the meter's total and its indoor part: hour by hour, the meter
// less what the irrigation measured in the same hour (house.IndoorHour),
// and only over the hours the meter has, since the irrigation is current
// and the meter up to a day behind.
func split(meter, irrigation []row) (total, indoor float64) {
	irr := map[int64]float64{}
	for _, r := range irrigation {
		if r.Change != nil {
			irr[r.Start.UnixMilli()] += *r.Change
		}
	}

	for _, r := range meter {
		if r.Change == nil {
			continue
		}
		total += *r.Change
		indoor += house.IndoorHour(*r.Change, irr[r.Start.UnixMilli()])
	}
	return total, indoor
}

// byHour is the hours from start to end, each with its indoor and
// irrigation water. A day with a clock change has 23 or 25. Nil when the
// meter reported nothing for the day yet: it is up to a day late (docs/10).
func byHour(meter, irrigation []row, start, end time.Time, loc *time.Location) []Hour {
	if len(meter) == 0 {
		return nil
	}

	m := map[int64]row{}
	for _, r := range meter {
		m[r.Start.UnixMilli()] = r
	}
	i := map[int64]row{}
	for _, r := range irrigation {
		i[r.Start.UnixMilli()] = r
	}

	var out []Hour
	for t := start; t.Before(end); t = t.Add(time.Hour) {
		key := t.UnixMilli()
		total, indoor := split(rowsOf(m, key), rowsOf(i, key))
		out = append(out, Hour{Start: t.In(loc), Indoor: indoor, Irrigation: total - indoor})
	}
	return out
}

func rowsOf(m map[int64]row, key int64) []row {
	if r, ok := m[key]; ok {
		return []row{r}
	}
	return nil
}

// newest is the end of the newest hour with a reading, or zero.
func newest(rows []row) time.Time {
	var t time.Time
	for _, r := range rows {
		if r.Change != nil && r.Start.After(t) {
			t = r.Start
		}
	}
	if t.IsZero() {
		return t
	}
	return t.Add(time.Hour)
}

// DegreeDays is the heating degree-days of the hourly mean temperatures
// given, in °F: for each day, how far its mean is below Base. A day's mean
// here is the mean of its hours, where the textbook takes the high and low's
// midpoint; with hourly data the mean of the hours is the better measure of
// the same thing, and the two differ by a degree or so.
func DegreeDays(hours []row, loc *time.Location) float64 {
	return degreeDays(hours, loc, func(mean float64) float64 { return Base - mean })
}

// CoolingDegreeDays is the same above Base: how far each day's mean is
// over 65 °F.
func CoolingDegreeDays(hours []row, loc *time.Location) float64 {
	return degreeDays(hours, loc, func(mean float64) float64 { return mean - Base })
}

// degreeDays adds up, for each day, how far its mean is from Base the way
// by measures, and nothing for a day on the other side of it.
func degreeDays(hours []row, loc *time.Location, by func(mean float64) float64) float64 {
	type acc struct{ sum, n float64 }
	days := map[time.Time]*acc{}
	for _, r := range hours {
		if r.Mean == nil {
			continue
		}
		d := day(r.Start.In(loc))
		if days[d] == nil {
			days[d] = &acc{}
		}
		days[d].sum += *r.Mean
		days[d].n++
	}

	var total float64
	for _, d := range days {
		total += max(0, by(d.sum/d.n))
	}
	return total
}

// YearWindow is the whole of this month a year ago.
func YearWindow(now time.Time) (start, end time.Time) {
	y, m, _ := now.Date()
	start = time.Date(y-1, m, 1, 0, 0, 0, 0, now.Location())
	return start, start.AddDate(0, 1, 0)
}

func day(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}
