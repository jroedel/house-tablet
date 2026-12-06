// Package taskbus is the maintenance board's rules (docs/08): which tasks
// there are, how each stands, and marking one done.
//
// The board is built in Home Assistant by the site's tool
// (../shrine-network, tools/ha_maintenance.py), and read here by its
// entities' pattern, never from a list in the app, so a task the site adds
// appears on the tablet with no release (docs/08, "To decide"):
//
//	sensor.<task>                       ok / due soon / overdue
//	input_datetime.<task>_last_done     the date; 2000-01-01 is never done
//	script.<task>_done                  records it done, today or a given date
//	todo.maintenance_log                every time a task was done
//
// and, on the sensor, the attributes the site adds for the tablet (docs/08,
// "What the tablet reads"): room, next_due (YYYY-MM-DD) and how. Without
// them the board still works: one list, no next-due line, no how.
package taskbus

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/jroedel/house-tablet/business/sdk/house"
)

// LogEntity is the maintenance log's to-do list (docs/08).
const LogEntity = "todo.maintenance_log"

// Status is how a task stands.
type Status int

// Worst first: the order rooms and tasks are listed in.
const (
	Overdue Status = iota
	DueSoon
	Unknown // Home Assistant says something else: unavailable, unknown
	OK
)

// Task is one maintenance task.
type Task struct {
	ID       string // the slug: sensor.<ID>
	Name     string // "Washer clean"
	Room     string // "Laundry", or "" when Home Assistant doesn't say
	Status   Status
	LastDone time.Time // zero: never done
	NextDue  time.Time // zero: Home Assistant doesn't say
	How      string
}

// Room is a room's tasks, worst first, and the worst of them.
type Room struct {
	Name   string
	Status Status
	Tasks  []Task
}

// Entry is one line of the maintenance log.
type Entry struct {
	Date time.Time
	Task string // the task's name as it was logged
	Room string // from today's tasks, if it is still one
}

// House is what the board reads and writes through (business/sdk/house).
type House interface {
	Entities() map[string]house.Entity
	Command(ctx context.Context, cmd map[string]any) (json.RawMessage, error)
}

// ErrUnknownTask is a Done for a task the board doesn't have.
var ErrUnknownTask = errors.New("no such task")

// Invalid is a Done the rules refuse, with the reason in a kitchen's words.
type Invalid struct{ Reason string }

func (e Invalid) Error() string { return e.Reason }

// Bus is the board.
type Bus struct {
	house House
	now   func() time.Time
	loc   *time.Location
}

// New makes the board. now and loc are the clock and the tablet's zone,
// for "today".
func New(h House, now func() time.Time, loc *time.Location) *Bus {
	if now == nil {
		now = time.Now
	}
	if loc == nil {
		loc = time.Local
	}
	return &Bus{house: h, now: now, loc: loc}
}

// Today is the date, in the tablet's zone, at midnight.
func (b *Bus) Today() time.Time { return day(b.now().In(b.loc)) }

// Tasks is every task, as Home Assistant has them now.
func (b *Bus) Tasks() []Task {
	entities := b.house.Entities()

	var tasks []Task
	for id, e := range entities {
		slug, ok := strings.CutPrefix(id, "sensor.")
		if !ok {
			continue
		}

		last, ok := entities["input_datetime."+slug+"_last_done"]
		if !ok {
			continue
		}

		t := Task{ID: slug, Name: slug, Status: status(e.State)}
		if s, _ := e.Attributes["friendly_name"].(string); s != "" {
			t.Name = s
		}
		t.Room, _ = e.Attributes["room"].(string)
		t.How, _ = e.Attributes["how"].(string)
		if s, _ := e.Attributes["next_due"].(string); s != "" {
			t.NextDue, _ = time.ParseInLocation(time.DateOnly, s, b.loc)
		}
		if d, err := time.ParseInLocation(time.DateOnly, last.State, b.loc); err == nil && d.Year() > 2000 {
			t.LastDone = d
		}

		tasks = append(tasks, t)
	}

	slices.SortFunc(tasks, compareTasks)
	return tasks
}

// Task is one task by its id.
func (b *Bus) Task(id string) (Task, bool) {
	for _, t := range b.Tasks() {
		if t.ID == id {
			return t, true
		}
	}
	return Task{}, false
}

// Rooms is the tasks by room, the worst room first.
func (b *Bus) Rooms() []Room {
	byRoom := map[string]*Room{}
	var rooms []*Room

	for _, t := range b.Tasks() {
		r, ok := byRoom[t.Room]
		if !ok {
			r = &Room{Name: t.Room, Status: OK}
			byRoom[t.Room] = r
			rooms = append(rooms, r)
		}
		r.Tasks = append(r.Tasks, t)
		r.Status = min(r.Status, t.Status)
	}

	slices.SortFunc(rooms, func(a, b *Room) int {
		return cmp.Or(cmp.Compare(a.Status, b.Status), cmp.Compare(a.Name, b.Name))
	})

	out := make([]Room, len(rooms))
	for i, r := range rooms {
		out[i] = *r
	}
	return out
}

// Overdue is how many tasks are overdue: Attention, for Home's corner and
// the alerts (docs/09).
func (b *Bus) Overdue() []Task {
	var out []Task
	for _, t := range b.Tasks() {
		if t.Status == Overdue {
			out = append(out, t)
		}
	}
	return out
}

// DaysOverdue is how many days past its due date a task is, or 0 when
// Home Assistant doesn't say when it was due.
func (b *Bus) DaysOverdue(t Task) int {
	if t.NextDue.IsZero() {
		return 0
	}
	return max(0, int(b.Today().Sub(t.NextDue).Hours()/24))
}

// Done records a task done on a date: today, or a day before. The site's
// script never moves "last done" back for an earlier date than the last;
// it still logs it (docs/05, open question 3).
func (b *Bus) Done(ctx context.Context, id string, date time.Time) error {
	if _, ok := b.Task(id); !ok {
		return ErrUnknownTask
	}

	date = day(date.In(b.loc))
	switch {
	case date.After(b.Today()):
		return Invalid{"That date hasn't come yet."}
	case date.Year() < 2001:
		return Invalid{"That date is too long ago."}
	}

	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	_, err := b.house.Command(ctx, map[string]any{
		"type":         "call_service",
		"domain":       "script",
		"service":      id + "_done",
		"service_data": map[string]any{"date": date.Format(time.DateOnly)},
	})
	if err != nil {
		return fmt.Errorf("recording %s done: %w", id, err)
	}
	return nil
}

// Log is the maintenance log, newest first: every time a task was done.
// Read, never written: nothing on the tablet clears it (docs/08).
func (b *Bus) Log(ctx context.Context) ([]Entry, error) {
	ctx, cancel := context.WithTimeout(ctx, 15*time.Second)
	defer cancel()

	raw, err := b.house.Command(ctx, map[string]any{"type": "todo/item/list", "entity_id": LogEntity})
	if err != nil {
		return nil, fmt.Errorf("reading the log: %w", err)
	}

	var list struct {
		Items []struct {
			Summary string `json:"summary"`
			Due     string `json:"due"`
		} `json:"items"`
	}
	if err := json.Unmarshal(raw, &list); err != nil {
		return nil, fmt.Errorf("reading the log: %w", err)
	}

	rooms := map[string]string{}
	for _, t := range b.Tasks() {
		rooms[t.Name] = t.Room
	}

	var out []Entry
	for _, it := range list.Items {
		// "Washer clean · 3 Dec 2026": the site's tool writes the name, then
		// the date (ha_maintenance.py), and the date again as "due".
		name, _, _ := strings.Cut(it.Summary, " · ")
		e := Entry{Task: strings.TrimSpace(name), Room: rooms[strings.TrimSpace(name)]}
		if d, err := time.ParseInLocation(time.DateOnly, it.Due, b.loc); err == nil {
			e.Date = d
		}
		out = append(out, e)
	}

	slices.SortStableFunc(out, func(a, b Entry) int { return b.Date.Compare(a.Date) })
	return out, nil
}

func status(s string) Status {
	switch s {
	case "overdue":
		return Overdue
	case "due soon":
		return DueSoon
	case "ok":
		return OK
	default:
		return Unknown
	}
}

// compareTasks is worst first; among the overdue, the longest overdue
// first; then by name.
func compareTasks(a, b Task) int {
	return cmp.Or(
		cmp.Compare(a.Status, b.Status),
		compareDue(a, b),
		cmp.Compare(a.Name, b.Name),
	)
}

func compareDue(a, b Task) int {
	switch {
	case a.NextDue.IsZero() && b.NextDue.IsZero():
		return 0
	case a.NextDue.IsZero():
		return 1
	case b.NextDue.IsZero():
		return -1
	}
	return a.NextDue.Compare(b.NextDue)
}

func day(t time.Time) time.Time {
	y, m, d := t.Date()
	return time.Date(y, m, d, 0, 0, 0, 0, t.Location())
}
