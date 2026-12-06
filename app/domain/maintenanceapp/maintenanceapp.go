// Package maintenanceapp is Maintenance (docs/05, docs/08;
// design/mockups/screens-calm.html, "maintenance", "done", "another-date",
// "log"): the board by room, worst first, Done on each, and what was done.
//
// Done never records by itself (docs/05, open question 3): it opens "Done
// today?", with Done today, Another date and Cancel, so a sleeve that
// brushes it records nothing. Every Done is a plain form post, carrying the
// session's form token, and works with no script.
package maintenanceapp

import (
	"embed"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/jroedel/house-tablet/app/sdk/page"
	"github.com/jroedel/house-tablet/business/domain/task/taskbus"
	"github.com/jroedel/house-tablet/business/sdk/house"
)

//go:embed templates
var templates embed.FS

// Config is what the app needs.
type Config struct {
	Log      *slog.Logger
	Render   *page.Renderer
	Tasks    *taskbus.Bus
	House    interface{ Snapshot() house.Snapshot }
	Location *time.Location
	Now      func() time.Time
}

// App holds the handlers.
type App struct{ cfg Config }

// New parses the screens.
func New(cfg Config) (*App, error) {
	if cfg.Location == nil {
		cfg.Location = time.Local
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}

	if err := cfg.Render.Add("maintenance", templates, "templates/maintenance.html"); err != nil {
		return nil, err
	}
	if err := cfg.Render.Add("maintenance-log", templates, "templates/log.html"); err != nil {
		return nil, err
	}

	return &App{cfg: cfg}, nil
}

// View is the board, and perhaps a sheet over it.
type View struct {
	Bar     page.Bar
	Rooms   []RoomView
	Empty   string // said when there are no tasks
	Note    string // said once, at the top: a Done recorded
	Warning string // Home Assistant out of reach
	Sheet   *Sheet
}

// RoomView is a room on the board.
type RoomView struct {
	Name  string
	Sum   string // "2 overdue"
	Tasks []TaskView
}

// TaskView is one row.
type TaskView struct {
	ID     string
	Name   string
	Icon   string // attn, info, ok, unknown
	Strong string // "9 days overdue."
	Meta   string // "Last done 26 October."
	Quiet  bool   // fine: drawn quieter
}

// Sheet is "Done today?" or "Done when?" over the board.
type Sheet struct {
	ID, Name, How, Last string
	When                bool      // the other dates, not today
	Earlier             bool      // a date picker for anything older
	Days                []DayView // the last week, when When
	Note                string    // about a date before the last done
	Error               string    // why it wasn't recorded
	Today, Min          string    // YYYY-MM-DD bounds for the picker
}

// DayView is one of the last week's days.
type DayView struct{ Label, Small, Date string }

// Board draws the board.
func (a *App) Board(w http.ResponseWriter, r *http.Request) {
	v := a.board()

	if id := r.URL.Query().Get("done"); id != "" {
		if t, ok := a.cfg.Tasks.Task(id); ok {
			v.Note = t.Name + ": done " + a.onDay(r.URL.Query().Get("on")) + "."
		}
	}

	a.cfg.Render.Render(w, r, http.StatusOK, "maintenance", v)
}

// DoneSheet draws "Done today?" over the board.
func (a *App) DoneSheet(w http.ResponseWriter, r *http.Request) {
	a.sheet(w, r, false, "", http.StatusOK)
}

// WhenSheet draws "Done when?" over the board.
func (a *App) WhenSheet(w http.ResponseWriter, r *http.Request) {
	a.sheet(w, r, true, "", http.StatusOK)
}

// Done records a task done: today, or the date the form names.
func (a *App) Done(w http.ResponseWriter, r *http.Request) {
	id := r.PathValue("task")
	date := a.cfg.Tasks.Today()

	if s := strings.TrimSpace(r.PostFormValue("date")); s != "" {
		d, err := time.ParseInLocation(time.DateOnly, s, a.cfg.Location)
		if err != nil {
			a.sheet(w, r, true, "That isn't a date.", http.StatusUnprocessableEntity)
			return
		}
		date = d
	}

	err := a.cfg.Tasks.Done(r.Context(), id, date)
	if err == nil {
		q := url.Values{"done": {id}, "on": {date.Format(time.DateOnly)}}
		http.Redirect(w, r, "/maintenance?"+q.Encode(), http.StatusSeeOther)
		return
	}

	if errors.Is(err, taskbus.ErrUnknownTask) {
		http.Redirect(w, r, "/maintenance", http.StatusSeeOther)
		return
	}
	if invalid, ok := errors.AsType[taskbus.Invalid](err); ok {
		a.sheet(w, r, true, invalid.Reason, http.StatusUnprocessableEntity)
		return
	}

	// Home Assistant out of reach, or the script failed: nothing was
	// recorded, and the screen says so rather than pretending.
	a.cfg.Log.WarnContext(r.Context(), "a Done wasn't recorded", "task", id, "err", err)
	a.sheet(w, r, false, "Home Assistant didn't answer, so it isn't recorded. Try again in a minute.", http.StatusServiceUnavailable)
}

// Log draws what was done.
func (a *App) Log(w http.ResponseWriter, r *http.Request) {
	type entry struct{ Date, Task, Room string }
	v := struct {
		Bar     page.Bar
		Entries []entry
		Error   string
	}{Bar: a.bar("What was done", "/maintenance", "Maintenance", false)}

	log, err := a.cfg.Tasks.Log(r.Context())
	if err != nil {
		v.Error = "The log can't be read while Home Assistant is out of reach."
	}
	for _, e := range log {
		v.Entries = append(v.Entries, entry{Date: a.date(e.Date), Task: e.Task, Room: e.Room})
	}

	a.cfg.Render.Render(w, r, http.StatusOK, "maintenance-log", v)
}

func (a *App) sheet(w http.ResponseWriter, r *http.Request, when bool, problem string, status int) {
	t, ok := a.cfg.Tasks.Task(r.PathValue("task"))
	if !ok {
		http.Redirect(w, r, "/maintenance", http.StatusSeeOther)
		return
	}

	today := a.cfg.Tasks.Today()
	s := &Sheet{
		ID: t.ID, Name: t.Name, How: t.How, When: when, Error: problem,
		Earlier: when && r.URL.Query().Has("earlier"),
		Today:   today.Format(time.DateOnly), Min: "2001-01-01",
	}
	if t.LastDone.IsZero() {
		s.Last = "Never done yet."
	} else {
		s.Last = "Last done " + a.date(t.LastDone) + "."
		s.Note = fmt.Sprintf("A date before %s is kept in the log, and \"last done\" stays %s.", a.date(t.LastDone), a.date(t.LastDone))
	}

	for i := 1; i <= 5; i++ {
		d := today.AddDate(0, 0, -i)
		dv := DayView{Label: d.Format("Monday"), Small: d.Format("2 January"), Date: d.Format(time.DateOnly)}
		if i == 1 {
			dv.Label = "Yesterday"
		}
		s.Days = append(s.Days, dv)
	}

	v := a.board()
	v.Sheet = s
	a.cfg.Render.Render(w, r, status, "maintenance", v)
}

func (a *App) board() View {
	v := View{Bar: a.bar("Maintenance", "/", "Home", true)}

	if a.cfg.House != nil {
		switch a.cfg.House.Snapshot().Status {
		case house.Unreachable, house.Refused:
			v.Warning = "Can't reach Home Assistant: this is the board as it was last seen."
		}
	}

	for _, room := range a.cfg.Tasks.Rooms() {
		rv := RoomView{Name: room.Name, Sum: summary(room.Tasks)}
		if rv.Name == "" {
			rv.Name = "Tasks"
		}
		for _, t := range room.Tasks {
			rv.Tasks = append(rv.Tasks, a.row(t))
		}
		v.Rooms = append(v.Rooms, rv)
	}

	if len(v.Rooms) == 0 {
		v.Empty = "No tasks yet. They show here once the tablet is connected to the house."
	}
	return v
}

func (a *App) bar(title, back, backText string, log bool) page.Bar {
	b := page.Bar{Back: back, BackText: backText, Title: title, Time: a.cfg.Now().In(a.cfg.Location).Format("3:04")}
	if log {
		b.Aside = &page.Link{Href: "/maintenance/log", Text: "What was done"}
	}
	return b
}

func (a *App) row(t taskbus.Task) TaskView {
	tv := TaskView{ID: t.ID, Name: t.Name}

	last := "Never done yet."
	if !t.LastDone.IsZero() {
		last = "Last done " + a.date(t.LastDone) + "."
	}

	switch t.Status {
	case taskbus.Overdue:
		tv.Icon = "attn"
		switch n := a.cfg.Tasks.DaysOverdue(t); n {
		case 0:
			tv.Strong = "Overdue."
		case 1:
			tv.Strong = "1 day overdue."
		default:
			tv.Strong = fmt.Sprintf("%d days overdue.", n)
		}
		tv.Meta = last

	case taskbus.DueSoon:
		tv.Icon = "info"
		if t.NextDue.IsZero() {
			tv.Meta = "Due soon. " + last
		} else {
			tv.Meta = "Due " + a.soon(t.NextDue) + ". " + last
		}

	case taskbus.OK:
		tv.Icon, tv.Quiet = "ok", true
		tv.Meta = last
		if !t.NextDue.IsZero() {
			tv.Meta = "Next due " + a.date(t.NextDue) + ". " + last
		}

	default:
		tv.Icon, tv.Quiet = "info", true
		tv.Meta = "Home Assistant doesn't say how this one stands."
	}

	return tv
}

// summary is a room's tasks in a few words: "2 overdue, 1 due soon", or
// "all done".
func summary(tasks []taskbus.Task) string {
	var overdue, soon int
	for _, t := range tasks {
		switch t.Status {
		case taskbus.Overdue:
			overdue++
		case taskbus.DueSoon:
			soon++
		}
	}

	var parts []string
	if overdue > 0 {
		parts = append(parts, fmt.Sprintf("%d overdue", overdue))
	}
	if soon > 0 {
		parts = append(parts, fmt.Sprintf("%d due soon", soon))
	}
	if len(parts) == 0 {
		return "all done"
	}
	return strings.Join(parts, ", ")
}

// date is a day as the board says it: "26 October", with the year only
// when it isn't this one.
func (a *App) date(d time.Time) string {
	if d.Year() == a.cfg.Tasks.Today().Year() {
		return d.Format("2 January")
	}
	return d.Format("2 January 2006")
}

// soon is a date within the coming week by its weekday too: "Saturday 12
// December".
func (a *App) soon(d time.Time) string {
	if days := d.Sub(a.cfg.Tasks.Today()).Hours() / 24; days >= 0 && days < 7 {
		return d.Format("Monday 2 January")
	}
	return a.date(d)
}

// onDay is a Done's date in the note after it: "today", "yesterday", "on 3
// December".
func (a *App) onDay(s string) string {
	d, err := time.ParseInLocation(time.DateOnly, s, a.cfg.Location)
	today := a.cfg.Tasks.Today()
	switch {
	case err != nil || d.Equal(today):
		return "today"
	case d.Equal(today.AddDate(0, 0, -1)):
		return "yesterday"
	default:
		return "on " + a.date(d)
	}
}
