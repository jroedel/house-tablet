package homeapp

import (
	"testing"
	"time"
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
