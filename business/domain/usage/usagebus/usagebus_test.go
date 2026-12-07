package usagebus_test

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"sync"
	"testing"
	"time"

	"github.com/jroedel/house-tablet/business/domain/usage/usagebus"
	"github.com/jroedel/house-tablet/business/sdk/house"
)

// stats is a stub Home Assistant that answers statistics queries from
// hourly rows, by the window asked for, as the recorder does.
type stats struct {
	mu    sync.Mutex
	rows  map[string]map[time.Time]float64 // id -> hour start -> change or mean
	means map[string]bool                  // ids that are measurements, answering only "mean"
	// registers are counters whose sum starts at a meter's register, as an
	// integration that imports a meter's history makes them; their first
	// row's change is answered as its whole sum, as the recorder does.
	registers map[string]float64
	queries   int
	fail      bool
}

func (s *stats) set(id string, start time.Time, hours int, v func(time.Time) float64) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.rows == nil {
		s.rows = map[string]map[time.Time]float64{}
	}
	if s.rows[id] == nil {
		s.rows[id] = map[time.Time]float64{}
	}
	for t := range hours {
		h := start.Add(time.Duration(t) * time.Hour)
		s.rows[id][h] = v(h)
	}
}

func (s *stats) Command(_ context.Context, cmd map[string]any) (json.RawMessage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.queries++
	if s.fail {
		return nil, errors.New("no answer")
	}

	start, _ := time.Parse(time.RFC3339, cmd["start_time"].(string))
	end, _ := time.Parse(time.RFC3339, cmd["end_time"].(string))
	kind := cmd["types"].([]string)[0]

	out := map[string][]map[string]any{}
	for _, id := range cmd["statistic_ids"].([]string) {
		if (kind == "mean") != s.means[id] {
			continue
		}
		reg, counted := s.registers[id]
		first := time.Time{}
		for h := range s.rows[id] {
			if first.IsZero() || h.Before(first) {
				first = h
			}
		}
		for h, v := range s.rows[id] {
			if !h.Before(start) && h.Before(end) {
				r := map[string]any{"start": h.UnixMilli(), kind: v}
				if counted && kind == "change" {
					sum := reg
					for hh, vv := range s.rows[id] {
						if !hh.After(h) {
							sum += vv
						}
					}
					r["sum"] = sum
					if h.Equal(first) {
						r["change"] = sum
					}
				}
				out[id] = append(out[id], r)
			}
		}
	}
	return json.Marshal(out)
}

var chicago = func() *time.Location {
	loc, err := time.LoadLocation("America/Chicago")
	if err != nil {
		panic(err)
	}
	return loc
}()

func cfg() house.Config {
	var c house.Config
	c.Water.Meter = "sensor.example_water_meter"
	c.Water.Irrigation = "sensor.example_irrigation"
	c.Water.DollarsPerGallon = 0.01
	c.Heating = []string{"sensor.example_heating_a", "sensor.example_heating_b"}
	c.Cooling = []string{"sensor.example_cooling"}
	c.Outdoor = "sensor.example_outdoor_temperature"
	return c
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-6 }

func TestTheMonthAgainstItself(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 5, 10, 30, 0, 0, chicago)
	s := &stats{}

	// Ten gallons an hour, from a year and a month ago until 8 a.m. today:
	// the meter is a couple of hours behind.
	from := time.Date(2025, 11, 1, 0, 0, 0, 0, chicago)
	upTo := time.Date(2026, 12, 5, 8, 0, 0, 0, chicago)
	s.set("sensor.example_water_meter", from, int(upTo.Sub(from).Hours()), func(time.Time) float64 { return 10 })

	// The irrigation: 30 gallons at 5 a.m. each day this month, reading a
	// little more than the house meter took in that hour.
	for d := 1; d <= 5; d++ {
		s.set("sensor.example_irrigation", time.Date(2026, 12, d, 5, 0, 0, 0, chicago), 1, func(time.Time) float64 { return 12 })
	}
	// November's irrigation: 2 gallons every hour. Last December's: no
	// record at all.
	nov := time.Date(2026, 11, 1, 0, 0, 0, 0, chicago)
	s.set("sensor.example_irrigation", nov, int(nov.AddDate(0, 1, 0).Sub(nov).Hours()), func(time.Time) float64 { return 2 })

	// Two heating systems, 0/1 sensors: one on for a whole hour each day,
	// the other for half an hour (an hourly mean of 0.5); outdoor 45 °F on
	// the 1st and 2nd, 70 °F on the 3rd and 4th.
	s.means = map[string]bool{"sensor.example_heating_a": true, "sensor.example_heating_b": true, "sensor.example_cooling": true, "sensor.example_outdoor_temperature": true}
	// The cooling: two whole hours on each of the warm days.
	for d := 3; d <= 4; d++ {
		s.set("sensor.example_cooling", time.Date(2026, 12, d, 15, 0, 0, 0, chicago), 2, func(time.Time) float64 { return 1 })
	}
	for d := 1; d <= 5; d++ {
		s.set("sensor.example_heating_a", time.Date(2026, 12, d, 6, 0, 0, 0, chicago), 1, func(time.Time) float64 { return 1 })
		s.set("sensor.example_heating_b", time.Date(2026, 12, d, 7, 0, 0, 0, chicago), 1, func(time.Time) float64 { return 0.5 })
	}
	s.set("sensor.example_outdoor_temperature", time.Date(2026, 12, 1, 0, 0, 0, 0, chicago), 4*24+10, func(h time.Time) float64 {
		if h.Day() <= 2 {
			return 45
		}
		return 70
	})

	bus := usagebus.New(s, cfg(), func() time.Time { return now }, chicago)
	r, err := bus.Report(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	w := r.Water
	hoursThisMonth := 4*24 + 8.0
	if !near(w.Total, 10*hoursThisMonth) {
		t.Errorf("total %v, want %v", w.Total, 10*hoursThisMonth)
	}
	if !near(w.Indoor, 10*hoursThisMonth-5*10) || !near(w.Irrigation, 50) {
		t.Errorf("indoor %v and irrigation %v: an hour where irrigation read more is no indoor use, not negative", w.Indoor, w.Irrigation)
	}
	if !w.HasDollars || !near(w.Dollars, w.Total*0.01) {
		t.Errorf("dollars %v", w.Dollars)
	}

	// Indoor gallons a day, the irrigation being measured: this month over
	// the time its readings cover, to 8:00 on the 5th, not to 10:30, so the
	// meter being late doesn't read as using less: 1,040 less 50 of
	// irrigation over 104 hours. November over the whole month, 8 indoor
	// an hour. Last December isn't compared: the irrigation has no record
	// of it, and the meter alone would be irrigation and all.
	if want := 990.0 / 104 * 24; !w.HasPerDay || !near(w.PerDay, want) {
		t.Errorf("this month %v a day (has %v), want %v", w.PerDay, w.HasPerDay, want)
	}
	if !w.HasLastMonth || !near(w.LastMonth, 192) {
		t.Errorf("last month %v a day (has %v), want 192", w.LastMonth, w.HasLastMonth)
	}
	if w.HasLastYear {
		t.Errorf("last year compared, %v a day, with no irrigation record", w.LastYear)
	}

	if len(w.Yesterday) != 24 {
		t.Fatalf("yesterday has %d hours", len(w.Yesterday))
	}
	if h := w.Yesterday[5]; !near(h.Indoor, 0) || !near(h.Irrigation, 10) {
		t.Errorf("yesterday at 5 a.m.: %+v", h)
	}
	if h := w.Yesterday[9]; !near(h.Indoor, 10) || h.Irrigation != 0 {
		t.Errorf("yesterday at 9 a.m.: %+v", h)
	}
	if !w.LastReading.Equal(upTo) {
		t.Errorf("last reading %v, want %v", w.LastReading, upTo)
	}

	// Whole days only: the 1st to the 4th, 20 + 20 + 0 + 0.
	h := r.Heating
	if !near(h.Hours, 7.5) || !h.HasDegreeDays || !near(h.DegreeDays, 40) {
		t.Errorf("heating %+v", h)
	}
	// And above 65 °F: 0 + 0 + 5 + 5.
	c := r.Cooling
	if !c.Configured || !near(c.Hours, 4) || !c.HasDegreeDays || !near(c.DegreeDays, 10) {
		t.Errorf("cooling %+v", c)
	}
}

func TestNoRecordIsNotZero(t *testing.T) {
	t.Parallel()

	// A meter fitted on the 1st: nothing to compare with, and it says so
	// rather than "100% more than last month".
	s := &stats{}
	now := time.Date(2026, 12, 5, 10, 30, 0, 0, chicago)
	s.set("sensor.example_water_meter", time.Date(2026, 12, 1, 0, 0, 0, 0, chicago), 24, func(time.Time) float64 { return 10 })

	var c house.Config
	c.Water.Meter = "sensor.example_water_meter"
	r, err := usagebus.New(s, c, func() time.Time { return now }, chicago).Report(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if r.Water.HasLastMonth || r.Water.HasLastYear || r.Water.HasIrrigation || r.Water.HasDollars {
		t.Errorf("%+v", r.Water)
	}
	if r.Water.Yesterday != nil {
		t.Errorf("yesterday was never reported, but has %d hours", len(r.Water.Yesterday))
	}
	if r.Heating.Configured || r.Cooling.Configured {
		t.Error("heating or cooling not named, but configured")
	}
}

func TestReadEveryTenMinutes(t *testing.T) {
	t.Parallel()

	s := &stats{}
	now := time.Date(2026, 12, 5, 10, 30, 0, 0, chicago)
	clock := func() time.Time { return now }
	s.set("sensor.example_water_meter", time.Date(2026, 12, 1, 0, 0, 0, 0, chicago), 24, func(time.Time) float64 { return 10 })

	var c house.Config
	c.Water.Meter = "sensor.example_water_meter"
	bus := usagebus.New(s, c, clock, chicago)

	if _, err := bus.Report(t.Context()); err != nil {
		t.Fatal(err)
	}
	first := s.queries

	now = now.Add(usagebus.Fresh - time.Second)
	if _, err := bus.Report(t.Context()); err != nil || s.queries != first {
		t.Errorf("read again within ten minutes: %d queries, then %d (%v)", first, s.queries, err)
	}

	// Home Assistant gone: the last report, with the error.
	now = now.Add(2 * time.Second)
	s.mu.Lock()
	s.fail = true
	s.mu.Unlock()
	r, err := bus.Report(t.Context())
	if err == nil || !r.Water.Configured || !near(r.Water.Total, 240) {
		t.Errorf("out of reach: %+v, %v", r.Water, err)
	}

	// Never read: nothing, and the error.
	if _, err := usagebus.New(s, c, clock, chicago).Report(t.Context()); err == nil {
		t.Error("no error from a house that never answered")
	}
}

func TestADayWithAClockChange(t *testing.T) {
	t.Parallel()

	// 1 November 2026 has 25 hours in Chicago.
	s := &stats{}
	start := time.Date(2026, 11, 1, 0, 0, 0, 0, chicago)
	s.set("sensor.example_water_meter", start, 25, func(time.Time) float64 { return 1 })

	var c house.Config
	c.Water.Meter = "sensor.example_water_meter"
	now := time.Date(2026, 11, 2, 9, 0, 0, 0, chicago)
	r, err := usagebus.New(s, c, func() time.Time { return now }, chicago).Report(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Water.Yesterday) != 25 {
		t.Errorf("%d hours, want 25", len(r.Water.Yesterday))
	}
}

func TestYearWindow(t *testing.T) {
	t.Parallel()

	cases := []struct{ now, start, end time.Time }{
		{time.Date(2026, 12, 5, 10, 30, 0, 0, time.UTC), time.Date(2025, 12, 1, 0, 0, 0, 0, time.UTC), time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)},
		{time.Date(2028, 2, 29, 9, 0, 0, 0, time.UTC), time.Date(2027, 2, 1, 0, 0, 0, 0, time.UTC), time.Date(2027, 3, 1, 0, 0, 0, 0, time.UTC)},
	}
	for _, c := range cases {
		start, end := usagebus.YearWindow(c.now)
		if !start.Equal(c.start) || !end.Equal(c.end) {
			t.Errorf("%v: %v to %v, want %v to %v", c.now, start, end, c.start, c.end)
		}
	}
}

// A meter whose history an integration imported on the 3rd: its first row's
// change is the register, which is not the month's water.
func TestAMeterAddedThisMonth(t *testing.T) {
	t.Parallel()

	now := time.Date(2026, 12, 5, 10, 30, 0, 0, chicago)
	s := &stats{registers: map[string]float64{"sensor.example_water_meter": 1_000_000}}

	// Ten gallons an hour from 8 a.m. on the 3rd to 8 a.m. on the 5th.
	from := time.Date(2026, 12, 3, 8, 0, 0, 0, chicago)
	s.set("sensor.example_water_meter", from, 48, func(time.Time) float64 { return 10 })

	c := cfg()
	c.Water.Irrigation = ""
	c.Heating, c.Outdoor = nil, ""
	r, err := usagebus.New(s, c, func() time.Time { return now }, chicago).Report(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	// The first hour's own use is unknown: it came with the register.
	if want := 10 * 47.0; !near(r.Water.Total, want) {
		t.Errorf("total %v, want %v", r.Water.Total, want)
	}
	if r.Water.HasLastMonth || r.Water.HasLastYear {
		t.Errorf("a meter added this month compared with %v and %v", r.Water.LastMonth, r.Water.LastYear)
	}
	// No irrigation measured: the whole meter a day, over the 104 hours
	// from the 1st to its newest reading.
	if want := 10 * 47.0 / 104 * 24; !r.Water.HasPerDay || !near(r.Water.PerDay, want) {
		t.Errorf("%v a day (has %v), want %v", r.Water.PerDay, r.Water.HasPerDay, want)
	}
}
