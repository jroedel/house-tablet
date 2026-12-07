package homeapp

import (
	"slices"
	"testing"
	"time"

	"github.com/jroedel/house-tablet/app/sdk/page"
	"github.com/jroedel/house-tablet/business/sdk/house"
)

// TestClock pins Home's words for the time, which the page's script repeats
// (app/sdk/page/assets/app_test.mjs has the same cases).
func TestClock(t *testing.T) {
	cases := []struct {
		at         time.Time
		time, date string
	}{
		{time.Date(2026, 12, 5, 10, 42, 0, 0, time.UTC), "10:42", "Saturday, 5 December"},
		{time.Date(2026, 12, 5, 0, 5, 0, 0, time.UTC), "12:05", "Saturday, 5 December"},
		{time.Date(2026, 12, 5, 12, 0, 0, 0, time.UTC), "12:00", "Saturday, 5 December"},
		{time.Date(2026, 12, 5, 19, 59, 0, 0, time.UTC), "7:59", "Saturday, 5 December"},
		{time.Date(2027, 1, 1, 7, 15, 0, 0, time.UTC), "7:15", "Friday, 1 January"},
	}

	for _, c := range cases {
		got := clock(c.at)
		if got.Time != c.time || got.Date != c.date {
			t.Errorf("%v: got %q, %q; want %q, %q", c.at, got.Time, got.Date, c.time, c.date)
		}
	}
}

var chicago, _ = time.LoadLocation("America/Chicago")

func TestTheCornerSaysOnlyWhatItCanVouchFor(t *testing.T) {
	now := time.Date(2026, 12, 5, 10, 42, 0, 0, chicago)
	cases := map[house.Status]string{
		house.NotConfigured: "Not connected yet",
		house.Connecting:    "Connecting to Home Assistant",
		house.Connected:     "Connected",
		house.Unreachable:   "Can't reach Home Assistant",
		house.Refused:       "Can't sign in to Home Assistant",
	}
	for status, want := range cases {
		v := view(now, house.Snapshot{Status: status}, chicago)
		if v.Corner.Text != want {
			t.Errorf("%v: corner %q; want %q", status, v.Corner.Text, want)
		}
		if v.Corner.Text == "All well" {
			t.Errorf("%v: All well, before anything checks that all is well", status)
		}
	}
}

func TestTheSide(t *testing.T) {
	now := time.Date(2026, 12, 5, 10, 42, 0, 0, chicago)
	asOf := time.Date(2026, 12, 5, 9, 15, 0, 0, chicago)
	s := house.Snapshot{
		Status: house.Connected,
		// The meter's newest reading the hour to 6:00, 4 days and 6 hours
		// into the month: 2,870.4 over 102 hours is 675 a day, against
		// November's 720 (21,630 over its 721 hours).
		Water: house.Month{Known: true, Value: 2870.4, Newest: time.Date(2026, 12, 5, 6, 0, 0, 0, chicago),
			LastWhole: 21630, HasLastWhole: true, AsOf: asOf},
		Heating: house.Month{Known: true, Value: 14, AsOf: asOf},
		Weather: house.Weather{Known: true, Condition: "partlycloudy", High: 64.4, Low: 40.6, HasLow: true},
	}

	v := view(now, s, chicago)
	if v.Stale || len(v.Side) != 3 {
		t.Fatalf("connected: stale %v, side %+v", v.Stale, v.Side)
	}
	if w := v.Side[0]; w.Value != "2,870" || w.Unit != "gallons" || w.Note != "6% less a day than November" || w.AsOf != "Last reading 6:00 a.m." {
		t.Errorf("water: %+v", w)
	}
	if h := v.Side[1]; h.Value != "14" || h.Unit != "hours" {
		t.Errorf("heating: %+v", h)
	}
	if p := v.Side[2]; !p.Muted || p.Value != "Not connected yet" {
		t.Errorf("power: %+v", p)
	}
	if w := v.Weather; w == nil || w.Words != "Partly cloudy" || w.Icon != "partly" || w.Temps != "high 64°, low 41°" {
		t.Errorf("weather: %+v", w)
	}

	s.Status = house.Unreachable
	v = view(now, s, chicago)
	// Out of reach, the water still says its newest reading: that is its
	// age, whenever Home Assistant was last read. The heating says when.
	if !v.Stale || v.Side[0].AsOf != "Last reading 6:00 a.m." || v.Side[0].Value != "2,870" {
		t.Errorf("out of reach: stale %v, water %+v", v.Stale, v.Side[0])
	}
	if v.Side[1].AsOf != "As of 9:15 this morning" {
		t.Errorf("out of reach: heating %+v", v.Side[1])
	}
}

// With the irrigation measured, Home's water is indoor water, and says so.
func TestIndoorWaterOnHome(t *testing.T) {
	now := time.Date(2026, 12, 7, 9, 55, 0, 0, chicago)
	m := house.Month{Known: true, Indoor: true, Value: 4536, Newest: time.Date(2026, 12, 7, 0, 0, 0, 0, chicago), LastWhole: 21630, HasLastWhole: true}
	w := view(now, house.Snapshot{Status: house.Connected, Water: m}, chicago).Side[0]
	if w.Label != "Indoor water this month" || w.Value != "4,536" || w.Note != "5% more a day than November" {
		t.Errorf("indoor water: %+v", w)
	}

	m.Indoor = false
	if w := view(now, house.Snapshot{Status: house.Connected, Water: m}, chicago).Side[0]; w.Label != "Water this month" {
		t.Errorf("the meter alone: %+v", w)
	}
}

// Gallons a day against the whole of last month (Jeff, 7 Dec 2026), and
// the meter's newest reading always.
func TestTheWaterNote(t *testing.T) {
	now := time.Date(2026, 12, 7, 9, 55, 0, 0, chicago)
	month := func(value float64, newest time.Time) house.Month {
		return house.Month{Known: true, Value: value, Newest: newest, LastWhole: 21630, HasLastWhole: true}
	}

	cases := []struct {
		name       string
		m          house.Month
		note, read string
	}{
		{"six days, 756 a day", month(4536, time.Date(2026, 12, 7, 0, 0, 0, 0, chicago)), "5% more a day than November", "Last reading 12:00 a.m."},
		{"about the same", month(4350, time.Date(2026, 12, 7, 1, 0, 0, 0, chicago)), "About the same as November", "Last reading 1:00 a.m."},
		{"a reading from yesterday", month(3000, time.Date(2026, 12, 6, 18, 0, 0, 0, chicago)), "28% less a day than November", "Last reading yesterday, 6:00 p.m."},
		{"less than a day of readings", month(300, time.Date(2026, 12, 1, 9, 0, 0, 0, chicago)), "", "Last reading Tuesday, 9:00 a.m."},
		{"no reading yet", house.Month{Known: true, LastWhole: 21630, HasLastWhole: true}, "", "No readings yet this month"},
		{"no record of last month", house.Month{Known: true, Value: 4536, Newest: time.Date(2026, 12, 7, 0, 0, 0, 0, chicago)}, "", "Last reading 12:00 a.m."},
	}
	for _, c := range cases {
		v := view(now, house.Snapshot{Status: house.Connected, Water: c.m}, chicago)
		if w := v.Side[0]; w.Note != c.note || w.AsOf != c.read {
			t.Errorf("%s: note %q, %q; want %q, %q", c.name, w.Note, w.AsOf, c.note, c.read)
		}
	}
}

// Heating and cooling in season (Jeff, 6 Dec 2026): each in the months it
// runs and the month after; the heating's line when neither is.
func TestTheSeason(t *testing.T) {
	now := time.Date(2026, 12, 5, 10, 42, 0, 0, chicago)
	water := house.Month{Known: true, Value: 2870}

	labels := func(v View) []string {
		var out []string
		for _, m := range v.Side {
			out = append(out, m.Label+" "+m.Value)
		}
		return out
	}

	tests := []struct {
		name             string
		heating, cooling house.Month
		want             []string
	}{
		{
			"winter: the heating alone",
			house.Month{Known: true, Value: 14, LastWhole: 220}, house.Month{Known: true},
			[]string{"Heating this month 14"},
		},
		{
			"summer: the cooling alone",
			house.Month{Known: true}, house.Month{Known: true, Value: 90, LastWhole: 160},
			[]string{"Cooling this month 90"},
		},
		{
			"spring: both",
			house.Month{Known: true, Value: 3, LastWhole: 40}, house.Month{Known: true, Value: 6},
			[]string{"Heating this month 3", "Cooling this month 6"},
		},
		{
			"the 1st of June: the cooling, from May, before it has run",
			house.Month{Known: true}, house.Month{Known: true, LastWhole: 30},
			[]string{"Cooling this month 0"},
		},
		{
			"a mild month after another: the heating's line",
			house.Month{Known: true, Value: 0.2}, house.Month{Known: true},
			[]string{"Heating this month 0"},
		},
		{
			"only the cooling named",
			house.Month{}, house.Month{Known: true},
			[]string{"Cooling this month 0"},
		},
		{
			"not read yet",
			house.Month{}, house.Month{},
			[]string{"Heating this month Not read yet"},
		},
	}
	for _, tt := range tests {
		v := view(now, house.Snapshot{Status: house.Connected, Water: water, Heating: tt.heating, Cooling: tt.cooling}, chicago)
		got := labels(v)
		if len(got) < 2 || got[0] != "Water this month 2,870" || got[len(got)-1] != "Power this month Not connected yet" {
			t.Errorf("%s: side %q; want water first and power last", tt.name, got)
			continue
		}
		if mid := got[1 : len(got)-1]; !slices.Equal(mid, tt.want) {
			t.Errorf("%s: %q; want %q", tt.name, mid, tt.want)
		}
	}
}

func TestWords(t *testing.T) {
	for in, want := range map[float64]string{0: "0", 999: "999", 1000: "1,000", 2870.4: "2,870", 1234567: "1,234,567", -1500: "-1,500"} {
		if got := page.Thousands(in); got != want {
			t.Errorf("thousands(%v) = %q; want %q", in, got, want)
		}
	}

	for _, c := range []struct {
		this, last float64
		want       string
	}{
		{2870, 3050, "6% less a day than November"},
		{3100, 3050, "About the same as November"},
		{3500, 3050, "15% more a day than November"},
		{100, 0, ""},
	} {
		if got := compare(c.this, c.last, "November"); got != c.want {
			t.Errorf("compare(%v, %v) = %q; want %q", c.this, c.last, got, c.want)
		}
	}

	now := time.Date(2026, 12, 5, 18, 0, 0, 0, chicago)
	for _, c := range []struct {
		at   time.Time
		want string
	}{
		{time.Date(2026, 12, 5, 9, 15, 0, 0, chicago), "As of 9:15 this morning"},
		{time.Date(2026, 12, 5, 14, 30, 0, 0, chicago), "As of 2:30 this afternoon"},
		{time.Date(2026, 12, 5, 17, 45, 0, 0, chicago), "As of 5:45 this evening"},
		{time.Date(2026, 12, 4, 16, 30, 0, 0, chicago), "As of yesterday, 4:30"},
		{time.Date(2026, 12, 3, 8, 0, 0, 0, chicago), "As of 3 December"},
	} {
		if got := asOf(c.at, now); got != c.want {
			t.Errorf("asOf(%v) = %q; want %q", c.at, got, c.want)
		}
	}
}
