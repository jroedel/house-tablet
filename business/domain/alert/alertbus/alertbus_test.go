package alertbus_test

import (
	"context"
	"encoding/json"
	"log/slog"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jroedel/house-tablet/business/domain/alert/alertbus"
	"github.com/jroedel/house-tablet/business/domain/task/taskbus"
	"github.com/jroedel/house-tablet/business/sdk/house"
	"github.com/jroedel/house-tablet/foundation/hass/hasstest"
)

var now = time.Date(2026, 12, 5, 10, 42, 0, 0, time.UTC)

// stub is a house of fixed entities whose history is given.
type stub struct {
	mu       sync.Mutex
	entities map[string]house.Entity
	history  string
	reads    int
}

func (s *stub) Entities() map[string]house.Entity {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := map[string]house.Entity{}
	for k, v := range s.entities {
		out[k] = v
	}
	return out
}

func (s *stub) Command(_ context.Context, cmd map[string]any) (json.RawMessage, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if cmd["type"] == "history/history_during_period" {
		s.reads++
		return json.RawMessage(s.history), nil
	}
	return json.RawMessage(`{}`), nil
}

func (s *stub) set(id string, e house.Entity) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.entities[id] = e
}

func alert(state, severity, title string, since time.Time) house.Entity {
	return house.Entity{State: state, Changed: since, Labels: []string{"alert"}, Attributes: map[string]any{
		"severity": severity, "title": title, "check": "Check " + strings.ToLower(title) + ".",
	}}
}

func house1() *stub {
	return &stub{entities: map[string]house.Entity{
		"binary_sensor.example_drain_pan":  alert("on", "urgent", "Water at the air handler", now.Add(-6*time.Minute)),
		"binary_sensor.example_freeze":     alert("on", "attention", "Freeze likely Tuesday night", now.Add(-3*time.Hour)),
		"binary_sensor.example_thermostat": alert("off", "attention", "The upstairs thermostat", now.Add(-40*time.Hour)),
		"binary_sensor.example_update":     alert("on", "info", "Home Assistant has updated", now.Add(-time.Hour)),
		// Labelled, with no severity: Attention.
		"binary_sensor.example_irrigation": {State: "on", Changed: now.Add(-time.Hour), Labels: []string{"alert"}, Attributes: map[string]any{"friendly_name": "Irrigation controller offline"}},
		// A severity but not a binary sensor, and no label: not an alert.
		"sensor.example_something": {State: "on", Attributes: map[string]any{"severity": "urgent"}},
		// A binary sensor with a severity and no label: taken, in case the
		// labels can't be read.
		"binary_sensor.example_box": {State: "off", Attributes: map[string]any{"severity": "urgent", "title": "Meter box near freezing"}},
	}}
}

type tasks []taskbus.Task

func (t tasks) Tasks() []taskbus.Task { return t }

func (tasks) DaysOverdue(t taskbus.Task) int {
	if t.Name == "Dryer lint housing" {
		return 9
	}
	return 2
}

func TestActive(t *testing.T) {
	t.Parallel()

	board := tasks{
		{ID: "dryer_lint_housing", Name: "Dryer lint housing", Status: taskbus.Overdue},
		{ID: "washer_clean", Name: "Washer clean", Status: taskbus.Overdue},
		{ID: "dryer_deep_clean", Name: "Dryer deep clean", Status: taskbus.DueSoon},
		{ID: "water_heater_flush", Name: "Water heater flush", Status: taskbus.OK},
	}
	bus := alertbus.New(house1(), board, func() time.Time { return now })

	var got []string
	for _, a := range bus.Active() {
		got = append(got, a.Severity.String()+": "+a.Title)
	}
	want := []string{
		"urgent: Water at the air handler",
		"attention: Irrigation controller offline",
		"attention: Freeze likely Tuesday night",
		"attention: Two maintenance jobs are overdue",
		"info: Home Assistant has updated",
		"info: Dryer deep clean is due soon",
	}
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Errorf("got\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}

	for _, a := range bus.Active() {
		if a.ID == "maintenance/overdue" && (a.Check != "Dryer lint housing and washer clean." || a.Href != "/maintenance") {
			t.Errorf("the board's alert: %+v", a)
		}
	}

	// Each overdue task counts: 1 urgent, 2 attention, 2 tasks.
	if n := bus.ToSeeTo(); n != 5 {
		t.Errorf("to see to: %d, want 5", n)
	}
	if u := bus.Urgent(); len(u) != 1 || u[0].Check != "Check water at the air handler." {
		t.Errorf("urgent: %+v", u)
	}
	if bus.Unchecked() {
		t.Error("unchecked, with every alert read")
	}
}

func TestOneTaskOverdue(t *testing.T) {
	t.Parallel()

	board := tasks{{ID: "dryer_lint_housing", Name: "Dryer lint housing", Status: taskbus.Overdue, How: "Vacuum the housing."}}
	a := alertbus.New(&stub{entities: map[string]house.Entity{}}, board, nil).Active()
	if len(a) != 1 || a[0].Title != "Dryer lint housing is overdue" || a[0].Check != "9 days overdue. Vacuum the housing." {
		t.Errorf("%+v", a)
	}
}

func TestAnAlertThatCantBeRead(t *testing.T) {
	t.Parallel()

	h := &stub{entities: map[string]house.Entity{
		"binary_sensor.example_drain_pan": alert("unavailable", "urgent", "Water at the air handler", now),
	}}
	bus := alertbus.New(h, nil, nil)
	if !bus.Unchecked() {
		t.Error("an unavailable alert is checked")
	}
	if a := bus.Active(); len(a) != 1 || a[0].Severity != alertbus.Info || !strings.HasSuffix(a[0].Title, ": no reading") {
		t.Errorf("%+v", a)
	}
	if bus.ToSeeTo() != 0 || len(bus.Urgent()) != 0 {
		t.Error("an unreadable alert counted as on")
	}
}

func TestCleared(t *testing.T) {
	t.Parallel()

	h := house1()
	sec := func(t time.Time) float64 { return float64(t.Unix()) }
	h.history = `{
		"binary_sensor.example_thermostat": [
			{"s": "off", "lu": ` + jsonNum(sec(now.Add(-72*time.Hour))) + `},
			{"s": "on", "lu": ` + jsonNum(sec(now.Add(-50*time.Hour))) + `},
			{"s": "off", "lu": ` + jsonNum(sec(now.Add(-40*time.Hour))) + `}
		],
		"binary_sensor.example_freeze": [
			{"s": "off", "lu": ` + jsonNum(sec(now.Add(-72*time.Hour))) + `},
			{"s": "on", "lu": ` + jsonNum(sec(now.Add(-3*time.Hour))) + `}
		]
	}`
	h.entities["binary_sensor.example_thermostat"].Attributes["cleared"] = "it answers again"

	clock := now
	bus := alertbus.New(h, nil, func() time.Time { return clock })
	c, err := bus.Cleared(t.Context())
	if err != nil {
		t.Fatal(err)
	}
	if len(c) != 1 || c[0].Title != "The upstairs thermostat: it answers again" || !c[0].At.Equal(now.Add(-40*time.Hour)) {
		t.Fatalf("%+v", c)
	}

	// Kept a minute, unless an alert changes.
	clock = now.Add(30 * time.Second)
	if _, err := bus.Cleared(t.Context()); err != nil || h.reads != 1 {
		t.Errorf("read %d times within the minute", h.reads)
	}
	h.set("binary_sensor.example_freeze", alert("off", "attention", "Freeze likely Tuesday night", clock))
	if _, err := bus.Cleared(t.Context()); err != nil || h.reads != 2 {
		t.Errorf("not read again when an alert changed: %d reads", h.reads)
	}
}

func jsonNum(f float64) string {
	b, _ := json.Marshal(f)
	return string(b)
}

// TestThroughTheHouse runs the bus on the real house against the fake Home
// Assistant: an alert found by its label, and a maintenance task the site
// adds while the tablet runs, which reaches the alerts with no release.
func TestThroughTheHouse(t *testing.T) {
	t.Parallel()

	fake := hasstest.New("t")
	defer fake.Close()

	fake.SetState("binary_sensor.example_drain_pan", "off", map[string]any{"title": "Water at the air handler", "severity": "urgent"})
	fake.SetLabels("binary_sensor.example_drain_pan", "alert", "comfort")

	h := house.New(house.Settings{URL: fake.URL, Token: "t", Log: slog.New(slog.DiscardHandler), Location: time.UTC, Now: func() time.Time { return now }})
	go h.Run(t.Context())

	board := taskbus.New(h, func() time.Time { return now }, time.UTC)
	bus := alertbus.New(h, board, func() time.Time { return now })

	eventually(t, "the label read", func() bool {
		e, ok := h.Entity("binary_sensor.example_drain_pan")
		return ok && len(e.Labels) == 2
	})
	if n := len(bus.Active()); n != 0 {
		t.Fatalf("%d alerts with everything off", n)
	}

	fake.SetState("binary_sensor.example_drain_pan", "on", map[string]any{"title": "Water at the air handler", "severity": "urgent"})
	eventually(t, "the Urgent", func() bool { return len(bus.Urgent()) == 1 })

	// The site adds a task, already overdue.
	fake.SetState("input_datetime.example_gutters_last_done", "2026-01-10", nil)
	fake.SetState("sensor.example_gutters", "overdue", map[string]any{"friendly_name": "Gutters", "next_due": "2026-11-10"})
	eventually(t, "the new task's alert", func() bool { return bus.ToSeeTo() == 2 })
}

func eventually(t *testing.T, what string, ok func() bool) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for !ok() {
		if time.Now().After(deadline) {
			t.Fatalf("never: %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}
