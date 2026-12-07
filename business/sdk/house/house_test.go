package house_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/jroedel/house-tablet/business/sdk/house"
	"github.com/jroedel/house-tablet/foundation/hass/hasstest"
)

// Invented throughout: no entity of the real house (CLAUDE.md).
const (
	weather = "weather.example_home"
	meter   = "sensor.example_water_meter"
	heat    = "sensor.example_heating"
	cool    = "sensor.example_cooling"
)

var chicago, _ = time.LoadLocation("America/Chicago")

func config() house.Config {
	var c house.Config
	c.Weather = weather
	c.Water.Meter = meter
	c.Heating = []string{heat}
	c.Cooling = []string{cool}
	return c
}

func start(t *testing.T, fake *hasstest.Server, token string, now time.Time) *house.House {
	t.Helper()
	return startWith(t, fake, token, now, config())
}

func startWith(t *testing.T, fake *hasstest.Server, token string, now time.Time, c house.Config) *house.House {
	t.Helper()

	h := house.New(house.Settings{
		URL: fake.URL, Token: token, Config: c, Location: chicago,
		Now:      func() time.Time { return now },
		RetryMin: 20 * time.Millisecond, RetryMax: 50 * time.Millisecond, RetryRefused: 50 * time.Millisecond,
	})

	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { h.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })

	return h
}

// eventually waits for ok, reading the house as it changes.
func eventually(t *testing.T, h *house.House, what string, ok func(house.Snapshot) bool) {
	t.Helper()

	deadline := time.After(5 * time.Second)
	for !ok(h.Snapshot()) {
		select {
		case <-deadline:
			t.Fatalf("%s: never; last %+v", what, h.Snapshot())
		case <-time.After(10 * time.Millisecond):
		}
	}
}

func TestNotConfigured(t *testing.T) {
	h := house.New(house.Settings{})
	if s := h.Snapshot().Status; s != house.NotConfigured {
		t.Errorf("no address or token: %v; want NotConfigured", s)
	}
}

func TestConnectsAndFollowsEntities(t *testing.T) {
	fake := hasstest.New("t")
	defer fake.Close()
	fake.SetState("sensor.example_washer_clean", "ok", map[string]any{"friendly_name": "Washer clean"})

	h := start(t, fake, "t", time.Now())
	eventually(t, h, "connected", func(s house.Snapshot) bool { return s.Status == house.Connected })

	changes, stop := h.Changes()
	defer stop()

	waitEntity := func(id, want string) {
		t.Helper()
		deadline := time.After(5 * time.Second)
		for {
			e, ok := h.Entity(id)
			if (want == "" && !ok) || (ok && e.State == want) {
				return
			}
			select {
			case <-changes:
			case <-deadline:
				t.Fatalf("%s never became %q (now %q, %v)", id, want, e.State, ok)
			}
		}
	}

	waitEntity("sensor.example_washer_clean", "ok")
	fake.SetState("sensor.example_washer_clean", "overdue", map[string]any{"friendly_name": "Washer clean"})
	waitEntity("sensor.example_washer_clean", "overdue")

	if e, _ := h.Entity("sensor.example_washer_clean"); e.Attributes["friendly_name"] != "Washer clean" {
		t.Errorf("attributes after a change: %v", e.Attributes)
	}

	fake.RemoveState("sensor.example_washer_clean")
	waitEntity("sensor.example_washer_clean", "")
}

func TestRefusedToken(t *testing.T) {
	fake := hasstest.New("right")
	defer fake.Close()

	h := start(t, fake, "wrong", time.Now())
	eventually(t, h, "refused", func(s house.Snapshot) bool { return s.Status == house.Refused })
}

func TestReconnects(t *testing.T) {
	fake := hasstest.New("t")
	defer fake.Close()

	h := start(t, fake, "t", time.Now())
	eventually(t, h, "connected", func(s house.Snapshot) bool { return s.Status == house.Connected })

	changes, stop := h.Changes()
	defer stop()

	fake.Drop()

	// Unreachable for a moment, then connected again: watch for the drop
	// through the changes, since the redial is quick.
	sawDrop := false
	deadline := time.After(5 * time.Second)
	for !sawDrop || h.Snapshot().Status != house.Connected {
		select {
		case <-changes:
			if h.Snapshot().Status == house.Unreachable {
				sawDrop = true
			}
		case <-deadline:
			t.Fatalf("after a drop: saw unreachable %v, now %v", sawDrop, h.Snapshot().Status)
		}
	}
}

func TestUnreachable(t *testing.T) {
	fake := hasstest.New("t")
	url := fake.URL
	fake.Close()

	h := house.New(house.Settings{URL: url, Token: "t", RetryMin: 20 * time.Millisecond})
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	go h.Run(ctx)

	eventually(t, h, "unreachable", func(s house.Snapshot) bool { return s.Status == house.Unreachable })
}

func TestWeather(t *testing.T) {
	fake := hasstest.New("t")
	defer fake.Close()

	now := time.Date(2026, 12, 5, 10, 42, 0, 0, chicago)
	fake.SetState(weather, "partlycloudy", map[string]any{"temperature_unit": "°F"})
	fake.SetForecast(weather, []map[string]any{
		{"datetime": "2026-12-05T12:00:00-06:00", "condition": "partlycloudy", "temperature": 64.0, "templow": 41.0},
		{"datetime": "2026-12-06T12:00:00-06:00", "condition": "rainy", "temperature": 55.0, "templow": 44.0},
	})

	h := start(t, fake, "t", now)
	eventually(t, h, "the weather", func(s house.Snapshot) bool { return s.Weather.Known })

	w := h.Snapshot().Weather
	if w.Condition != "partlycloudy" || w.High != 64 || !w.HasLow || w.Low != 41 || w.Unit != "°F" {
		t.Errorf("today's weather: %+v", w)
	}
}

func TestMonthSoFar(t *testing.T) {
	fake := hasstest.New("t")
	defer fake.Close()

	now := time.Date(2026, 12, 5, 10, 42, 0, 0, chicago)
	hour := func(t time.Time, change float64) map[string]any {
		return map[string]any{"start": float64(t.UnixMilli()), "end": float64(t.Add(time.Hour).UnixMilli()), "change": change}
	}

	// This month: 1,000 + 1,870, the newest reading the hour to 9:00 on the
	// 4th. Last month: 2,000 + 9,000, the whole of it.
	fake.SetStatistics(meter, []map[string]any{
		hour(time.Date(2026, 12, 1, 8, 0, 0, 0, chicago), 1000),
		hour(time.Date(2026, 12, 4, 8, 0, 0, 0, chicago), 1870),
		hour(time.Date(2026, 11, 2, 8, 0, 0, 0, chicago), 2000),
		hour(time.Date(2026, 11, 20, 8, 0, 0, 0, chicago), 9000),
	})
	// The heating, a 0/1 sensor: on half of each of 28 hours is 14 hours.
	// Its rows carry a change too, which a reading of the wrong type would
	// count instead.
	var heating []map[string]any
	for i := range 28 {
		r := hour(time.Date(2026, 12, 3, 0, 0, 0, 0, chicago).Add(time.Duration(i)*time.Hour), 99)
		r["mean"] = 0.5
		heating = append(heating, r)
	}
	fake.SetStatistics(heat, heating)

	// The cooling ran three whole hours on 20 November: none this month,
	// but in season.
	var cooling []map[string]any
	for i := range 3 {
		r := hour(time.Date(2026, 11, 20, 14+i, 0, 0, 0, chicago), 0)
		r["mean"] = 1.0
		cooling = append(cooling, r)
	}
	fake.SetStatistics(cool, cooling)

	h := start(t, fake, "t", now)
	eventually(t, h, "the month's water", func(s house.Snapshot) bool { return s.Water.Known && s.Heating.Known && s.Cooling.Known })

	s := h.Snapshot()
	if s.Water.Value != 2870 || !s.Water.HasLastWhole || s.Water.LastWhole != 11000 {
		t.Errorf("water: %+v; want 2870 against 11,000", s.Water)
	}
	if want := time.Date(2026, 12, 4, 9, 0, 0, 0, chicago); !s.Water.Newest.Equal(want) {
		t.Errorf("water's newest reading %v, want %v", s.Water.Newest, want)
	}
	if s.Heating.Value != 14 || s.Heating.LastWhole != 0 || !s.Heating.InSeason() {
		t.Errorf("heating: %+v; want 14 hours, in season", s.Heating)
	}
	if s.Cooling.Value != 0 || !s.Cooling.Newest.IsZero() || s.Cooling.LastWhole != 3 || !s.Cooling.InSeason() {
		t.Errorf("cooling: %+v; want 0 hours, 3 last month, in season", s.Cooling)
	}
}

// With the irrigation named, Home's water is indoor water (Jeff, 7 Dec
// 2026): the meter less the irrigation, hour by hour, never below zero, and
// only over the hours the meter has.
func TestIndoorWater(t *testing.T) {
	const irr = "sensor.example_irrigation"
	now := time.Date(2026, 12, 5, 10, 42, 0, 0, chicago)
	hour := func(t time.Time, change float64) map[string]any {
		return map[string]any{"start": float64(t.UnixMilli()), "end": float64(t.Add(time.Hour).UnixMilli()), "change": change}
	}
	c := config()
	c.Water.Irrigation = irr

	meterRows := []map[string]any{
		hour(time.Date(2026, 12, 1, 8, 0, 0, 0, chicago), 1000),
		hour(time.Date(2026, 12, 4, 8, 0, 0, 0, chicago), 1870),
		hour(time.Date(2026, 11, 2, 8, 0, 0, 0, chicago), 2000),
		hour(time.Date(2026, 11, 20, 8, 0, 0, 0, chicago), 9000),
	}
	// 300 of the 1st's 1,000; more than the meter on the 4th, which is no
	// indoor water, not negative; and an hour the meter hasn't reported,
	// which is in none of its water.
	thisMonth := []map[string]any{
		hour(time.Date(2026, 12, 1, 8, 0, 0, 0, chicago), 300),
		hour(time.Date(2026, 12, 4, 8, 0, 0, 0, chicago), 2000),
		hour(time.Date(2026, 12, 5, 9, 0, 0, 0, chicago), 500),
	}

	t.Run("with last month's irrigation", func(t *testing.T) {
		fake := hasstest.New("t")
		defer fake.Close()
		fake.SetStatistics(meter, meterRows)
		fake.SetStatistics(irr, append(slices.Clone(thisMonth), hour(time.Date(2026, 11, 20, 8, 0, 0, 0, chicago), 4000)))

		h := startWith(t, fake, "t", now, c)
		eventually(t, h, "the month's water", func(s house.Snapshot) bool { return s.Water.Known })

		w := h.Snapshot().Water
		if !w.Indoor || w.Value != 700 || !w.HasLastWhole || w.LastWhole != 7000 {
			t.Errorf("water: %+v; want indoor 700 against 7,000", w)
		}
		if want := time.Date(2026, 12, 4, 9, 0, 0, 0, chicago); !w.Newest.Equal(want) {
			t.Errorf("newest %v, want the meter's, %v", w.Newest, want)
		}
	})

	// The irrigation with no record of November: last month isn't
	// compared, since the meter alone would be irrigation and all.
	t.Run("without", func(t *testing.T) {
		fake := hasstest.New("t")
		defer fake.Close()
		fake.SetStatistics(meter, meterRows)
		fake.SetStatistics(irr, thisMonth)

		h := startWith(t, fake, "t", now, c)
		eventually(t, h, "the month's water", func(s house.Snapshot) bool { return s.Water.Known })

		if w := h.Snapshot().Water; !w.Indoor || w.Value != 700 || w.HasLastWhole {
			t.Errorf("water: %+v; want indoor 700, nothing to compare", w)
		}
	})
}

func TestInSeason(t *testing.T) {
	tests := []struct {
		name string
		m    house.Month
		want bool
	}{
		{"not read", house.Month{Value: 40}, false},
		{"ran this month", house.Month{Known: true, Value: 12}, true},
		{"ran last month, not yet this", house.Month{Known: true, LastWhole: 200}, true},
		{"a few minutes, either month", house.Month{Known: true, Value: 0.2, LastWhole: 0.4}, false},
		{"half an hour", house.Month{Known: true, Value: 0.5}, true},
		{"never", house.Month{Known: true}, false},
	}
	for _, tt := range tests {
		if got := tt.m.InSeason(); got != tt.want {
			t.Errorf("%s: InSeason() = %v, want %v", tt.name, got, tt.want)
		}
	}
}

// A meter whose statistics an integration imported this month starts its
// sum at the register, and Home Assistant answers that first row's change
// as the whole sum. The month is the hours after it.
func TestMeterAddedThisMonth(t *testing.T) {
	now := time.Date(2026, 12, 5, 10, 42, 0, 0, chicago)
	at := func(t time.Time, sum float64) map[string]any {
		return map[string]any{"start": float64(t.UnixMilli()), "end": float64(t.Add(time.Hour).UnixMilli()), "sum": sum}
	}

	for _, tc := range []struct {
		name string
		rows []map[string]any
		want float64
	}{
		{"first row ever, at the register", []map[string]any{
			at(time.Date(2026, 12, 3, 8, 0, 0, 0, chicago), 1_000_000),
			at(time.Date(2026, 12, 3, 9, 0, 0, 0, chicago), 1_000_050),
			at(time.Date(2026, 12, 4, 8, 0, 0, 0, chicago), 1_000_250),
		}, 250},
		{"a sum of zero before, so the change is real", []map[string]any{
			at(time.Date(2026, 11, 30, 8, 0, 0, 0, chicago), 0),
			at(time.Date(2026, 12, 3, 8, 0, 0, 0, chicago), 40),
			at(time.Date(2026, 12, 4, 8, 0, 0, 0, chicago), 100),
		}, 100},
		// The fake's months are UTC: 10 p.m. on the 30th in Chicago is in
		// its December, so this is found among the hours, not the months.
		{"a zero sum two hours before the month", []map[string]any{
			at(time.Date(2026, 11, 30, 22, 0, 0, 0, chicago), 0),
			at(time.Date(2026, 12, 3, 8, 0, 0, 0, chicago), 40),
			at(time.Date(2026, 12, 4, 8, 0, 0, 0, chicago), 100),
		}, 100},
		{"months of history before", []map[string]any{
			at(time.Date(2026, 10, 2, 8, 0, 0, 0, chicago), 900_000),
			at(time.Date(2026, 12, 3, 8, 0, 0, 0, chicago), 900_070),
			at(time.Date(2026, 12, 4, 8, 0, 0, 0, chicago), 900_100),
		}, 100},
	} {
		t.Run(tc.name, func(t *testing.T) {
			fake := hasstest.New("t")
			defer fake.Close()
			fake.SetStatistics(meter, tc.rows)

			h := start(t, fake, "t", now)
			eventually(t, h, "the month's water", func(s house.Snapshot) bool { return s.Water.Known })

			if got := h.Snapshot().Water.Value; got != tc.want {
				t.Errorf("water this month %v, want %v", got, tc.want)
			}
		})
	}
}

func TestParseConfig(t *testing.T) {
	c, err := house.ParseConfig(`{"weather":"weather.x","water":{"meter":"sensor.m","dollars_per_gallon":0.011},"heating":["sensor.h"]}`)
	if err != nil || c.Weather != "weather.x" || c.Water.Meter != "sensor.m" || c.Water.DollarsPerGallon != 0.011 || len(c.Heating) != 1 {
		t.Errorf("ParseConfig = %+v, %v", c, err)
	}

	if c, err := house.ParseConfig(""); err != nil || c.Weather != "" {
		t.Errorf("an empty house: %+v, %v", c, err)
	}

	if _, err := house.ParseConfig("{not json"); err == nil {
		t.Error("a house that isn't JSON was taken")
	}
}
