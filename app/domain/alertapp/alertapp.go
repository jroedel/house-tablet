// Package alertapp is Alerts (docs/09; design/mockups/screens-calm.html,
// "alerts"): what needs seeing to now, each with what to check and since
// when; what is worth knowing; and what cleared in the last days, quiet
// and grey.
//
// Nothing here writes. No acknowledging in the first version (docs/09,
// open question 3): an alert leaves the screen when its cause does.
package alertapp

import (
	"context"
	"embed"
	"log/slog"
	"net/http"
	"time"

	"github.com/jroedel/house-tablet/app/sdk/page"
	"github.com/jroedel/house-tablet/business/domain/alert/alertbus"
	"github.com/jroedel/house-tablet/business/sdk/house"
)

//go:embed templates
var templates embed.FS

// Alerts is what the screen reads.
type Alerts interface {
	Active() []alertbus.Alert
	Cleared(ctx context.Context) ([]alertbus.Cleared, error)
}

// Config is what the app needs.
type Config struct {
	Log      *slog.Logger
	Render   *page.Renderer
	Alerts   Alerts
	House    interface{ Snapshot() house.Snapshot }
	Location *time.Location
	Now      func() time.Time
}

// App holds the handler.
type App struct{ cfg Config }

// New parses the screen.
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
	if err := cfg.Render.Add("alerts", templates, "templates/alerts.html"); err != nil {
		return nil, err
	}
	cfg.Render.DrawsUrgent("alerts")
	return &App{cfg: cfg}, nil
}

// View is the screen.
type View struct {
	Bar     page.Bar
	Warning string
	Now     []Row // Urgent and Attention
	Know    []Row // Info
	Cleared []Row
	Empty   string
}

// Row is one alert.
type Row struct {
	Icon  string // "urgent", "attn", "info"
	Name  string
	Check string
	When  string
	Link  *page.Link
}

// Alerts draws the screen.
func (a *App) Alerts(w http.ResponseWriter, r *http.Request) {
	now := a.cfg.Now().In(a.cfg.Location)
	v := View{Bar: page.Bar{Back: "/", BackText: "Home", Title: "Alerts", Time: now.Format("3:04")}}

	status := house.NotConfigured
	if a.cfg.House != nil {
		status = a.cfg.House.Snapshot().Status
	}
	switch status {
	case house.NotConfigured:
		v.Empty = "Alerts show here once the tablet is connected to the house."
		a.cfg.Render.Render(w, r, http.StatusOK, "alerts", v)
		return
	case house.Connecting:
		v.Warning = "Connecting to Home Assistant."
	case house.Unreachable:
		v.Warning = "Can't reach Home Assistant, so these may be out of date."
	case house.Refused:
		v.Warning = "Can't sign in to Home Assistant, so these may be out of date."
	}

	for _, al := range a.cfg.Alerts.Active() {
		row := Row{Name: al.Title, Check: al.Check}
		if !al.Since.IsZero() {
			row.When = "Since " + page.When(al.Since.In(a.cfg.Location), now)
		}
		if al.Href != "" && al.Href != "/alerts" {
			row.Link = &page.Link{Href: al.Href, Text: "See them"}
			if al.Count == 1 {
				row.Link.Text = "See it"
			}
		}

		switch al.Severity {
		case alertbus.Urgent:
			row.Icon = "urgent"
			v.Now = append(v.Now, row)
		case alertbus.Attention:
			row.Icon = "attn"
			v.Now = append(v.Now, row)
		default:
			row.Icon = "info"
			v.Know = append(v.Know, row)
		}
	}

	cleared, err := a.cfg.Alerts.Cleared(r.Context())
	if err != nil {
		a.cfg.Log.Warn("alerts: cleared lately", "err", err)
	}
	for _, c := range cleared {
		v.Cleared = append(v.Cleared, Row{Icon: "info", Name: c.Title, When: page.When(c.At.In(a.cfg.Location), now)})
	}

	if len(v.Now) == 0 && len(v.Know) == 0 && len(v.Cleared) == 0 && v.Warning == "" {
		v.Empty = "Nothing to see to."
	}

	a.cfg.Render.Render(w, r, http.StatusOK, "alerts", v)
}
