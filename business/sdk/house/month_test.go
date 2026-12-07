package house

import (
	"testing"
	"time"
)

func TestMonthWindows(t *testing.T) {
	loc, _ := time.LoadLocation("America/Chicago")
	at := func(y int, m time.Month, d, h int) time.Time { return time.Date(y, m, d, h, 0, 0, 0, loc) }

	cases := []struct {
		now                  time.Time
		thisStart, lastStart time.Time
	}{
		{at(2026, 12, 5, 10), at(2026, 12, 1, 0), at(2026, 11, 1, 0)},
		{at(2027, 3, 31, 9), at(2027, 3, 1, 0), at(2027, 2, 1, 0)},
		// January against last year's December.
		{at(2027, 1, 2, 8), at(2027, 1, 1, 0), at(2026, 12, 1, 0)},
	}

	for _, c := range cases {
		ts, ls := MonthWindows(c.now)
		if !ts.Equal(c.thisStart) || !ls.Equal(c.lastStart) {
			t.Errorf("MonthWindows(%v) = %v, %v; want %v, %v", c.now, ts, ls, c.thisStart, c.lastStart)
		}
	}
}

func TestPerDay(t *testing.T) {
	loc, _ := time.LoadLocation("America/Chicago")
	start := time.Date(2026, 12, 1, 0, 0, 0, 0, loc)

	cases := []struct {
		name   string
		total  float64
		to     time.Time
		want   float64
		wantOK bool
	}{
		{"six days", 3000, start.AddDate(0, 0, 6), 500, true},
		{"six days and a half", 3250, start.Add(156 * time.Hour), 500, true},
		{"a whole day", 400, start.Add(MinCovered), 400, true},
		{"a few hours: not yet", 300, start.Add(9 * time.Hour), 0, false},
		{"no reading yet", 0, time.Time{}, 0, false},
	}
	for _, c := range cases {
		got, ok := PerDay(c.total, start, c.to)
		if ok != c.wantOK || got != c.want {
			t.Errorf("%s: PerDay = %v, %v; want %v, %v", c.name, got, ok, c.want, c.wantOK)
		}
	}
}
