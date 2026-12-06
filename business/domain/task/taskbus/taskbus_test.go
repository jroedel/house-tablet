package taskbus_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jroedel/house-tablet/business/domain/task/taskbus"
	"github.com/jroedel/house-tablet/business/sdk/house"
	"github.com/jroedel/house-tablet/foundation/hass"
	"github.com/jroedel/house-tablet/foundation/hass/hasstest"
)

var chicago, _ = time.LoadLocation("America/Chicago")

// today is Saturday 5 December 2026, 10:42, throughout.
var today = time.Date(2026, 12, 5, 10, 42, 0, 0, chicago)

// board fills the fake with an invented board, as the site's tool builds it.
func board(fake *hasstest.Server) {
	task := func(slug, name, room, state, last, next, how string) {
		attrs := map[string]any{"friendly_name": name}
		if room != "" {
			attrs["room"] = room
		}
		if next != "" {
			attrs["next_due"] = next
		}
		if how != "" {
			attrs["how"] = how
		}
		fake.SetState("sensor."+slug, state, attrs)
		fake.SetState("input_datetime."+slug+"_last_done", last, map[string]any{"has_date": true})
	}

	task("washer_clean", "Washer clean", "Laundry", "overdue", "2026-11-03", "2026-12-03", "Run the cleaning cycle.")
	task("dryer_lint_housing", "Dryer lint housing", "Laundry", "overdue", "2026-10-26", "2026-11-26", "")
	task("dryer_deep_clean", "Dryer deep clean", "Laundry", "due soon", "2026-06-12", "2026-12-12", "")
	task("water_heater_flush", "Water heater flush", "Utility", "ok", "2026-01-14", "2027-01-14", "")

	// Not tasks: a sensor without a last-done date, a room's roll-up.
	fake.SetState("sensor.example_water_meter", "123", nil)
	fake.SetState("sensor.laundry_maintenance", "overdue", nil)
}

func connected(t *testing.T, fake *hasstest.Server) *house.House {
	t.Helper()

	h := house.New(house.Settings{URL: fake.URL, Token: "t", Location: chicago, RetryMin: 20 * time.Millisecond})
	ctx, cancel := context.WithCancel(t.Context())
	done := make(chan struct{})
	go func() { h.Run(ctx); close(done) }()
	t.Cleanup(func() { cancel(); <-done })

	deadline := time.Now().Add(5 * time.Second)
	for {
		if _, ok := h.Entity("input_datetime.water_heater_flush_last_done"); ok && h.Snapshot().Status == house.Connected {
			return h
		}
		if time.Now().After(deadline) {
			t.Fatal("the house never connected and read the board")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func bus(h taskbus.House) *taskbus.Bus {
	return taskbus.New(h, func() time.Time { return today }, chicago)
}

func TestTheBoard(t *testing.T) {
	fake := hasstest.New("t")
	defer fake.Close()
	board(fake)

	b := bus(connected(t, fake))

	rooms := b.Rooms()
	if len(rooms) != 2 || rooms[0].Name != "Laundry" || rooms[0].Status != taskbus.Overdue || rooms[1].Name != "Utility" || rooms[1].Status != taskbus.OK {
		t.Fatalf("rooms: %+v", rooms)
	}

	var names []string
	for _, task := range rooms[0].Tasks {
		names = append(names, task.Name)
	}
	if want := []string{"Dryer lint housing", "Washer clean", "Dryer deep clean"}; !slices.Equal(names, want) {
		t.Errorf("Laundry, worst first: %v; want %v", names, want)
	}

	w, _ := b.Task("washer_clean")
	if w.LastDone.Format(time.DateOnly) != "2026-11-03" || w.How != "Run the cleaning cycle." || b.DaysOverdue(w) != 2 {
		t.Errorf("washer clean: %+v, %d days overdue", w, b.DaysOverdue(w))
	}

	if n := len(b.Overdue()); n != 2 {
		t.Errorf("overdue: %d; want 2", n)
	}
}

func TestANewTaskAppearsWithNoRelease(t *testing.T) {
	fake := hasstest.New("t")
	defer fake.Close()
	board(fake)

	h := connected(t, fake)
	b := bus(h)
	before := len(b.Tasks())

	// The site adds a task: its tool makes the helper and the sensor.
	fake.SetState("input_datetime.fridge_filter_last_done", "2000-01-01", nil)
	fake.SetState("sensor.fridge_filter", "overdue", map[string]any{"friendly_name": "Fridge filter", "room": "Kitchen"})

	deadline := time.Now().Add(5 * time.Second)
	for len(b.Tasks()) == before {
		if time.Now().After(deadline) {
			t.Fatal("the new task never appeared")
		}
		time.Sleep(10 * time.Millisecond)
	}

	f, ok := b.Task("fridge_filter")
	if !ok || f.Status != taskbus.Overdue || !f.LastDone.IsZero() || f.Room != "Kitchen" {
		t.Errorf("the new task: %+v, %v (never done, overdue, in the kitchen)", f, ok)
	}
	if len(b.Overdue()) != 3 {
		t.Errorf("the new overdue task isn't counted: %d", len(b.Overdue()))
	}
}

func TestWithoutTheAttributes(t *testing.T) {
	fake := hasstest.New("t")
	defer fake.Close()
	fake.SetState("sensor.water_heater_flush", "ok", map[string]any{"friendly_name": "Water heater flush"})
	fake.SetState("input_datetime.water_heater_flush_last_done", "2026-01-14", nil)

	b := bus(connected(t, fake))
	rooms := b.Rooms()
	if len(rooms) != 1 || rooms[0].Name != "" || len(rooms[0].Tasks) != 1 || !rooms[0].Tasks[0].NextDue.IsZero() {
		t.Errorf("a board without room or next_due: %+v", rooms)
	}
}

func TestDone(t *testing.T) {
	fake := hasstest.New("t")
	defer fake.Close()
	board(fake)

	// The fake's script does what the site's does: moves "last done" only
	// forward, and adds the day to the log.
	fake.OnCall(func(c hasstest.Call) {
		if c.Service == "washer_clean_done" {
			if d, _ := c.Data["date"].(string); d > "2026-11-03" {
				fake.SetState("input_datetime.washer_clean_last_done", d, nil)
				fake.SetState("sensor.washer_clean", "ok", map[string]any{"friendly_name": "Washer clean", "room": "Laundry"})
			}
		}
	})

	b := bus(connected(t, fake))
	ctx := t.Context()

	if err := b.Done(ctx, "washer_clean", today); err != nil {
		t.Fatalf("Done today: %v", err)
	}
	calls := fake.Calls()
	if len(calls) != 1 || calls[0].Domain != "script" || calls[0].Service != "washer_clean_done" || calls[0].Data["date"] != "2026-12-05" {
		t.Fatalf("the call: %+v", calls)
	}

	if err := b.Done(ctx, "washer_clean", today.AddDate(0, 0, -3)); err != nil {
		t.Errorf("Done three days ago: %v", err)
	}

	if _, ok := errors.AsType[taskbus.Invalid](b.Done(ctx, "washer_clean", today.AddDate(0, 0, 1))); !ok {
		t.Error("Done tomorrow was taken")
	}
	if err := b.Done(ctx, "no_such_task", today); !errors.Is(err, taskbus.ErrUnknownTask) {
		t.Errorf("Done for a task that isn't on the board: %v", err)
	}
	if len(fake.Calls()) != 2 {
		t.Errorf("a refused Done reached Home Assistant: %+v", fake.Calls())
	}
}

func TestDoneWhenNotConnected(t *testing.T) {
	h := house.New(house.Settings{})
	b := bus(fakeEntities{h})

	err := b.Done(t.Context(), "washer_clean", today)
	if !errors.Is(err, house.ErrNotConnected) {
		t.Errorf("Done with Home Assistant out of reach: %v; want ErrNotConnected", err)
	}
}

// fakeEntities is a house that has the board's entities but no connection.
type fakeEntities struct{ *house.House }

func (fakeEntities) Entities() map[string]house.Entity {
	return map[string]house.Entity{
		"sensor.washer_clean":                   {State: "overdue"},
		"input_datetime.washer_clean_last_done": {State: "2026-11-03"},
	}
}

func TestOnlyTheDoneScriptsAreCalled(t *testing.T) {
	fake := hasstest.New("t")
	defer fake.Close()
	board(fake)

	h := connected(t, fake)
	_, err := h.Command(t.Context(), map[string]any{"type": "call_service", "domain": "script", "service": "turn_on"})
	if _, ok := errors.AsType[*hass.Error](err); !ok {
		t.Errorf("the fake took a service that isn't a Done script: %v", err)
	}
}

func TestLog(t *testing.T) {
	fake := hasstest.New("t")
	defer fake.Close()
	board(fake)
	fake.SetTodo(taskbus.LogEntity, []map[string]any{
		{"summary": "Washer clean · 3 Nov 2026", "due": "2026-11-03", "status": "completed"},
		{"summary": "Dryer exhaust hose and duct · 1 Dec 2026", "due": "2026-12-01", "status": "completed"},
		{"summary": "Dryer lint housing · 26 Oct 2026", "due": "2026-10-26", "status": "completed"},
	})

	b := bus(connected(t, fake))
	log, err := b.Log(t.Context())
	if err != nil {
		t.Fatal(err)
	}

	if len(log) != 3 || log[0].Task != "Dryer exhaust hose and duct" || log[1].Task != "Washer clean" || log[1].Room != "Laundry" {
		t.Errorf("the log, newest first: %+v", log)
	}
}
