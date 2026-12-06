package house

import (
	"testing"
	"time"
)

func TestMonthWindows(t *testing.T) {
	loc, _ := time.LoadLocation("America/Chicago")
	at := func(y int, m time.Month, d, h int) time.Time { return time.Date(y, m, d, h, 0, 0, 0, loc) }

	cases := []struct {
		now                           time.Time
		thisStart, lastStart, lastEnd time.Time
	}{
		{at(2026, 12, 5, 10), at(2026, 12, 1, 0), at(2026, 11, 1, 0), at(2026, 11, 5, 10)},
		// The 31st against a 28-day February: the whole of February.
		{at(2027, 3, 31, 9), at(2027, 3, 1, 0), at(2027, 2, 1, 0), at(2027, 3, 1, 0)},
		// January against last year's December.
		{at(2027, 1, 2, 8), at(2027, 1, 1, 0), at(2026, 12, 1, 0), at(2026, 12, 2, 8)},
	}

	for _, c := range cases {
		ts, ls, le := monthWindows(c.now)
		if !ts.Equal(c.thisStart) || !ls.Equal(c.lastStart) || !le.Equal(c.lastEnd) {
			t.Errorf("monthWindows(%v) = %v, %v, %v; want %v, %v, %v", c.now, ts, ls, le, c.thisStart, c.lastStart, c.lastEnd)
		}
	}
}
