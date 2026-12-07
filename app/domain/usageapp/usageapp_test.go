package usageapp

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jroedel/house-tablet/app/sdk/mid"
	"github.com/jroedel/house-tablet/app/sdk/page"
	"github.com/jroedel/house-tablet/business/domain/usage/usagebus"
	"github.com/jroedel/house-tablet/business/sdk/house"
)

type stub struct {
	configured bool
	rep        usagebus.Report
	err        error
}

func (s stub) Configured() bool { return s.configured }

func (s stub) Report(context.Context) (usagebus.Report, error) { return s.rep, s.err }

type status house.Status

func (s status) Snapshot() house.Snapshot { return house.Snapshot{Status: house.Status(s)} }

var now = time.Date(2026, 12, 5, 10, 42, 0, 0, time.UTC)

func report() usagebus.Report {
	r := usagebus.Report{Month: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), Day: 5, AsOf: now}
	r.Water = usagebus.Water{
		Configured: true, Total: 2870, Indoor: 2310, Irrigation: 560, HasIrrigation: true,
		Dollars: 31, HasDollars: true, PerDay: 675, HasPerDay: true,
		LastMonth: 720, HasLastMonth: true, LastYear: 1210, HasLastYear: true,
		LastReading: time.Date(2026, 12, 5, 6, 0, 0, 0, time.UTC),
	}
	for h := range 24 {
		hr := usagebus.Hour{Start: time.Date(2026, 12, 4, h, 0, 0, 0, time.UTC), Indoor: float64(h % 7)}
		if h == 5 {
			hr.Irrigation = 48
		}
		r.Water.Yesterday = append(r.Water.Yesterday, hr)
	}
	r.Heating = usagebus.RunHours{Configured: true, Hours: 14, DegreeDays: 68, HasDegreeDays: true}
	r.Cooling = usagebus.RunHours{Configured: true, Hours: 0, DegreeDays: 0, HasDegreeDays: true}
	return r
}

func render(t *testing.T, u Usage, h status) string {
	t.Helper()

	log := slog.New(slog.DiscardHandler)
	r, err := page.New(log, mid.New(), "v0.0.0-test")
	if err != nil {
		t.Fatal(err)
	}
	a, err := New(Config{Log: log, Render: r, Usage: u, House: h, Location: time.UTC, Now: func() time.Time { return now }})
	if err != nil {
		t.Fatal(err)
	}

	w := httptest.NewRecorder()
	a.Water(w, httptest.NewRequest(http.MethodGet, "/water", nil))
	if w.Code != http.StatusOK {
		t.Fatalf("status %d", w.Code)
	}
	return w.Body.String()
}

func TestTheScreen(t *testing.T) {
	t.Parallel()

	body := render(t, stub{configured: true, rep: report()}, status(house.Connected))
	for _, want := range []string{
		"Water, 1 to 5 December", "2,870", "gallons, about $31", "2,310", "560",
		"Indoor water a day", "This month", "675 a day", "November", "720 a day", "December 2025", "1,210 a day",
		"Last reading 6:00 a.m.", "5 a.m.: 5 gallons indoor, 48 irrigation", "midnight", "noon", "6 p.m.",
		"On 68 degree-days of cold.", "Cooling this month", "No hot days yet this month.", "Not connected yet. Daily use and cost",
	} {
		if !strings.Contains(body, want) {
			t.Errorf("missing %q", want)
		}
	}
	if n := strings.Count(body, "A rating against the house"); n != 1 {
		t.Errorf("the rating to come is said %d times; want once", n)
	}
	if strings.Contains(body, "style=") {
		t.Error("an inline style: the page's policy refuses it")
	}
}

// Before a whole day of readings, no bars: a few hours' average is noise.
func TestNoBarsBeforeAWholeDay(t *testing.T) {
	t.Parallel()

	r := report()
	r.Water.PerDay, r.Water.HasPerDay = 0, false
	body := render(t, stub{configured: true, rep: r}, status(house.Connected))
	if strings.Contains(body, "a day</span>") || strings.Contains(body, `class="cmp"`) {
		t.Error("bars before a whole day of readings")
	}
}

func TestTheStates(t *testing.T) {
	t.Parallel()

	old := report()
	cases := []struct {
		name string
		u    stub
		h    status
		want []string
		not  []string
	}{
		{"nothing configured", stub{}, status(house.NotConfigured), []string{"once the tablet is connected"}, []string{"Heating this month"}},
		{"never reached", stub{configured: true, err: house.ErrNotConnected}, status(house.Unreachable), []string{"Can&#39;t reach Home Assistant."}, []string{"gallons"}},
		{"refused", stub{configured: true, err: house.ErrNotConnected}, status(house.Refused), []string{"Can&#39;t sign in to Home Assistant."}, nil},
		{"out of reach, with what was known", stub{configured: true, rep: old, err: errors.New("timeout")}, status(house.Connected), []string{"Home Assistant didn&#39;t answer. These are from 10:42 a.m.", "wp stale", "2,870"}, nil},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			body := render(t, c.u, c.h)
			for _, w := range c.want {
				if !strings.Contains(body, w) {
					t.Errorf("missing %q", w)
				}
			}
			for _, w := range c.not {
				if strings.Contains(body, w) {
					t.Errorf("has %q", w)
				}
			}
		})
	}
}

func TestNothingToCompare(t *testing.T) {
	t.Parallel()

	r := report()
	r.Water.HasLastMonth, r.Water.HasLastYear, r.Water.HasIrrigation, r.Water.Yesterday = false, false, false, nil
	v := (&App{cfg: Config{Location: time.UTC}}).water(r, now)
	if v.Bars != nil || v.Split || v.Day != nil || v.DayMissing == "" {
		t.Errorf("%+v", v)
	}
}

func TestThePlot(t *testing.T) {
	t.Parallel()

	d := plot(report().Water.Yesterday, true)
	if len(d.Cols) != 24 || len(d.Axis) != 4 {
		t.Fatalf("%d columns, %d labels", len(d.Cols), len(d.Axis))
	}

	// Midnight's column has no water: nothing drawn, not a 2px sliver.
	if c := d.Cols[0]; c.Indoor != "" || c.Irrigation != "" {
		t.Errorf("an empty hour drawn: %+v", c)
	}
	// 5 a.m. has both: indoor square at the baseline, the irrigation on it
	// rounded on top; 6 a.m. indoor alone, rounded.
	if c := d.Cols[5]; strings.Contains(c.Indoor, "Q") || !strings.Contains(c.Irrigation, "Q") {
		t.Errorf("5 a.m.: %+v", c)
	}
	if c := d.Cols[6]; !strings.Contains(c.Indoor, "Q") || c.Irrigation != "" {
		t.Errorf("6 a.m.: %+v", c)
	}
}

func TestWords(t *testing.T) {
	t.Parallel()

	for _, c := range []struct {
		t    time.Time
		want string
	}{
		{time.Date(2026, 12, 5, 6, 0, 0, 0, time.UTC), "6:00 a.m."},
		{time.Date(2026, 12, 4, 18, 0, 0, 0, time.UTC), "yesterday, 6:00 p.m."},
		{time.Date(2026, 12, 3, 18, 0, 0, 0, time.UTC), "Thursday, 6:00 p.m."},
		{time.Date(2026, 11, 20, 18, 0, 0, 0, time.UTC), "20 November"},
	} {
		if got := page.When(c.t, now); got != c.want {
			t.Errorf("when(%v) = %q, want %q", c.t, got, c.want)
		}
	}

	if c := runView(usagebus.RunHours{Configured: true, Hours: 3, DegreeDays: 12.4, HasDegreeDays: true}, "hot", "heat"); c.Hours != "3" || !strings.HasPrefix(c.Say, "On 12 degree-days of heat.") {
		t.Errorf("cooling: %+v", c)
	}
	if h := runView(usagebus.RunHours{Configured: true, Hours: 3, HasDegreeDays: true}, "cold", "cold"); !strings.HasPrefix(h.Say, "No cold days yet") {
		t.Errorf("%q", h.Say)
	}
}
