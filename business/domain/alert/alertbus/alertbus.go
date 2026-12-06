// Package alertbus is the house's alerts (docs/09): what is wrong now, by
// severity, with what to check and since when, and what cleared in the
// last days.
//
// Home Assistant holds the alerts; the tablet only shows them. An alert is
// an entity the site has given the label "alert" (docs/07), on while its
// condition holds, carrying attributes:
//
//	severity   urgent, attention or info (attention when missing)
//	title      a few words: "Water at the air handler"
//	check      what to check, a sentence a Father can act on
//	cleared    optional: what it says once it clears ("the drain pan is dry")
//
// A binary sensor carrying a severity attribute is taken as an alert too,
// so the board works if the tablet's user turns out not to be allowed the
// registry's labels; the label is still how the site marks them.
//
// The maintenance board's alerts are not entities: an overdue task is
// Attention and one due soon is Info, as the board's status (docs/09's
// table), so they come from taskbus. A task the site adds is on the board,
// and in the alerts when overdue, with no release and no alert to make.
package alertbus

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/jroedel/house-tablet/business/domain/task/taskbus"
	"github.com/jroedel/house-tablet/business/sdk/house"
)

// Label is the label id the site puts on every alert's entity.
const Label = "alert"

// ClearedFor is how far back "cleared lately" looks.
const ClearedFor = 3 * 24 * time.Hour

// Severity is how soon someone should act (docs/09).
type Severity int

// The severities, worst first.
const (
	Urgent    Severity = iota // go and look now, even at night
	Attention                 // this week
	Info                      // nothing to do
)

func (s Severity) String() string {
	switch s {
	case Urgent:
		return "urgent"
	case Attention:
		return "attention"
	}
	return "info"
}

// Alert is one alert on now.
type Alert struct {
	ID       string // the entity, or "maintenance/overdue", "maintenance/due"
	Severity Severity
	Title    string
	Check    string
	Since    time.Time // zero when not known: the board's alerts
	Href     string    // a screen to see to it on, if any

	// Count is how many things it stands for: the board's alerts gather
	// every overdue task into one, and Home's corner counts the tasks.
	Count int
}

// Cleared is an alert that was on and is now off.
type Cleared struct {
	Title    string
	Severity Severity
	At       time.Time
}

// House is what the bus needs of the house.
type House interface {
	Entities() map[string]house.Entity
	Command(ctx context.Context, cmd map[string]any) (json.RawMessage, error)
}

// Tasks is what the bus needs of the board.
type Tasks interface {
	Tasks() []taskbus.Task
	DaysOverdue(t taskbus.Task) int
}

// Bus reads the alerts.
type Bus struct {
	house House
	tasks Tasks
	now   func() time.Time

	mu         sync.Mutex
	cleared    []Cleared
	clearedAt  time.Time
	clearedFor string // the alerts' states it was read for
}

// New is the bus.
func New(h House, tasks Tasks, now func() time.Time) *Bus {
	if now == nil {
		now = time.Now
	}
	return &Bus{house: h, tasks: tasks, now: now}
}

// Active is every alert on now: worst first, then the newest.
func (b *Bus) Active() []Alert {
	var out []Alert
	for id, e := range alertEntities(b.house.Entities()) {
		switch e.State {
		case "on":
			out = append(out, Alert{
				ID: id, Severity: severity(e), Title: title(id, e), Check: attr(e, "check"),
				Since: e.Changed, Href: "/alerts", Count: 1,
			})
		case "unavailable", "unknown":
			// An alert that can't be read can't vouch for anything: it is
			// said, so the corner never shows a green it hasn't checked.
			out = append(out, Alert{
				ID: id, Severity: Info, Title: title(id, e) + ": no reading",
				Check: "Home Assistant has no reading from this sensor, so it can't be checked.",
				Since: e.Changed, Href: "/alerts", Count: 1,
			})
		}
	}

	if b.tasks != nil {
		out = append(out, b.maintenance()...)
	}

	slices.SortStableFunc(out, func(x, y Alert) int {
		return cmp.Or(cmp.Compare(x.Severity, y.Severity), y.Since.Compare(x.Since), strings.Compare(x.ID, y.ID))
	})
	return out
}

// Urgent is the Urgent alerts on now, the newest first.
func (b *Bus) Urgent() []Alert {
	var out []Alert
	for _, a := range b.Active() {
		if a.Severity == Urgent {
			out = append(out, a)
		}
	}
	return out
}

// ToSeeTo is how many things need someone, Urgent and Attention: what
// Home's corner counts. Each overdue task counts as one.
func (b *Bus) ToSeeTo() int {
	n := 0
	for _, a := range b.Active() {
		if a.Severity != Info {
			n += a.Count
		}
	}
	return n
}

// Unchecked is whether an alert can't be read now, so "All well" would be
// more than the tablet knows.
func (b *Bus) Unchecked() bool {
	for _, e := range alertEntities(b.house.Entities()) {
		if e.State == "unavailable" || e.State == "unknown" {
			return true
		}
	}
	return false
}

// Cleared is what cleared in the last ClearedFor, newest first, read from
// Home Assistant's history. It is read again after a minute, or as soon as
// an alert's state changes, since the page asking is redrawn whenever any
// entity changes.
func (b *Bus) Cleared(ctx context.Context) ([]Cleared, error) {
	alerts := alertEntities(b.house.Entities())
	if len(alerts) == 0 {
		return nil, nil
	}

	ids := slices.Sorted(maps.Keys(alerts))
	var key strings.Builder
	for _, id := range ids {
		fmt.Fprintf(&key, "%s=%s;", id, alerts[id].State)
	}

	b.mu.Lock()
	defer b.mu.Unlock()

	now := b.now()
	if key.String() == b.clearedFor && now.Sub(b.clearedAt) < time.Minute {
		return b.cleared, nil
	}

	ctx, cancel := context.WithTimeout(ctx, 30*time.Second)
	defer cancel()

	raw, err := b.house.Command(ctx, map[string]any{
		"type":                     "history/history_during_period",
		"start_time":               now.Add(-ClearedFor).UTC().Format(time.RFC3339),
		"end_time":                 now.UTC().Format(time.RFC3339),
		"entity_ids":               ids,
		"minimal_response":         true,
		"no_attributes":            true,
		"significant_changes_only": false,
	})
	if err != nil {
		return b.cleared, fmt.Errorf("reading the alerts' history: %w", err)
	}

	var hist map[string][]struct {
		S  string  `json:"s"`
		LU float64 `json:"lu"` // seconds
		LC float64 `json:"lc"`
	}
	if err := json.Unmarshal(raw, &hist); err != nil {
		return b.cleared, fmt.Errorf("reading the alerts' history: %w", err)
	}

	var out []Cleared
	for id, states := range hist {
		e := alerts[id]
		prev := ""
		for _, s := range states {
			at := s.LU
			if s.LC > 0 {
				at = s.LC
			}
			if prev == "on" && s.S == "off" {
				out = append(out, Cleared{Title: clearedWords(id, e), Severity: severity(e), At: time.UnixMilli(int64(at * 1000))})
			}
			prev = s.S
		}
	}
	slices.SortFunc(out, func(x, y Cleared) int { return y.At.Compare(x.At) })

	b.cleared, b.clearedAt, b.clearedFor = out, now, key.String()
	return out, nil
}

// maintenance is the board's alerts: every overdue task gathered into one
// Attention, every task due soon into one Info. One line each on Alerts,
// with the board a tap away, rather than the board again.
func (b *Bus) maintenance() []Alert {
	var overdue, soon []taskbus.Task
	for _, t := range b.tasks.Tasks() {
		switch t.Status {
		case taskbus.Overdue:
			overdue = append(overdue, t)
		case taskbus.DueSoon:
			soon = append(soon, t)
		}
	}

	var out []Alert
	if n := len(overdue); n > 0 {
		a := Alert{ID: "maintenance/overdue", Severity: Attention, Href: "/maintenance", Count: n}
		if n == 1 {
			t := overdue[0]
			a.Title = t.Name + " is overdue"
			if d := b.tasks.DaysOverdue(t); d > 0 {
				a.Check = fmt.Sprintf("%s overdue.", days(d))
			}
			if t.How != "" {
				a.Check = strings.TrimSpace(a.Check + " " + t.How)
			}
		} else {
			a.Title = upperFirst(number(n)) + " maintenance jobs are overdue"
			a.Check = names(overdue) + "."
		}
		out = append(out, a)
	}
	if n := len(soon); n > 0 {
		a := Alert{ID: "maintenance/due", Severity: Info, Href: "/maintenance", Count: n}
		if n == 1 {
			a.Title = soon[0].Name + " is due soon"
		} else {
			a.Title = upperFirst(number(n)) + " maintenance jobs are due soon"
			a.Check = names(soon) + "."
		}
		out = append(out, a)
	}
	return out
}

func alertEntities(all map[string]house.Entity) map[string]house.Entity {
	out := map[string]house.Entity{}
	for id, e := range all {
		_, hasSeverity := e.Attributes["severity"]
		if slices.Contains(e.Labels, Label) || (strings.HasPrefix(id, "binary_sensor.") && hasSeverity) {
			out[id] = e
		}
	}
	return out
}

func severity(e house.Entity) Severity {
	switch strings.ToLower(strings.TrimSpace(attr(e, "severity"))) {
	case "urgent":
		return Urgent
	case "info":
		return Info
	}
	return Attention
}

func title(id string, e house.Entity) string {
	if s := attr(e, "title"); s != "" {
		return s
	}
	if s := attr(e, "friendly_name"); s != "" {
		return s
	}
	return id
}

func clearedWords(id string, e house.Entity) string {
	t := title(id, e)
	if s := attr(e, "cleared"); s != "" {
		return t + ": " + s
	}
	return t + ": cleared"
}

func attr(e house.Entity, name string) string {
	s, _ := e.Attributes[name].(string)
	return strings.TrimSpace(s)
}

// names is "Dryer lint housing and washer clean", or "A, b and c".
func names(ts []taskbus.Task) string {
	var ns []string
	for i, t := range ts {
		n := t.Name
		if i > 0 {
			n = lowerFirst(n)
		}
		ns = append(ns, n)
	}
	if len(ns) == 1 {
		return ns[0]
	}
	return strings.Join(ns[:len(ns)-1], ", ") + " and " + ns[len(ns)-1]
}

// lowerFirst lowers a name's first letter in the middle of a sentence,
// unless the name starts with an abbreviation ("HVAC filter").
func lowerFirst(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	if next, _ := utf8.DecodeRuneInString(s[n:]); unicode.IsUpper(next) {
		return s
	}
	return string(unicode.ToLower(r)) + s[n:]
}

func upperFirst(s string) string {
	r, n := utf8.DecodeRuneInString(s)
	return string(unicode.ToUpper(r)) + s[n:]
}

func number(n int) string {
	words := []string{"no", "one", "two", "three", "four", "five", "six", "seven", "eight", "nine", "ten"}
	if n >= 0 && n < len(words) {
		return words[n]
	}
	return fmt.Sprint(n)
}

func days(n int) string {
	if n == 1 {
		return "A day"
	}
	return fmt.Sprintf("%d days", n)
}
