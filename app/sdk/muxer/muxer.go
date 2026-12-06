// Package muxer assembles the one handler the server answers with: every route,
// and what each sits behind. Adding a route should be one line in the right
// list below, and the thing most easily got wrong about a new route is which
// list that is.
//
// The chain, outermost first (.claude/skills/writing-go-web/SKILL.md):
//
//	RequestID              mints the id every line of this request will carry
//	Logging                writes the one "request" line, whatever answers
//	Panics                 recovers, logs it, answers 500
//	SecureHeaders          the Content-Security-Policy and the rest, on everything
//	RequireLocalHost       refuses a Host that is not 127.0.0.1:{port}: DNS rebinding
//	Authenticate           reads the session cookie, and refuses nobody
//	MaxBody                caps every body
//	  -- the open routes: the embedded files, /healthz, /open
//	  Require              refuses a request with no session
//	    RequireSameOrigin  refuses a write that no page of this server asked for
//	      the app
//
// The open routes, and why each is outside the session:
//
//   - /static/ is the stylesheet, the script, the fonts and the images, which
//     the "not here" page needs too.
//   - /healthz is asked by the shell after an update (mobile.Healthy), a
//     program and not the WebView; it says the version and nothing else.
//   - /open is how a session begins (app/domain/launchapp).
//
// Behind the session: Home; /events, the stream that tells the page the
// house has changed (app/sdk/live); Maintenance, whose Done is the one
// write; Water and power; and Alerts, whose Urgent is also drawn over every
// other screen.
//
// Copied from reconcile-checks' muxer, less its routes.
package muxer

import (
	"context"
	"encoding/json"
	"log/slog"
	"net/http"
	"time"

	"github.com/jroedel/house-tablet/app/domain/alertapp"
	"github.com/jroedel/house-tablet/app/domain/homeapp"
	"github.com/jroedel/house-tablet/app/domain/launchapp"
	"github.com/jroedel/house-tablet/app/domain/maintenanceapp"
	"github.com/jroedel/house-tablet/app/domain/usageapp"
	"github.com/jroedel/house-tablet/app/sdk/health"
	"github.com/jroedel/house-tablet/app/sdk/live"
	"github.com/jroedel/house-tablet/app/sdk/mid"
	"github.com/jroedel/house-tablet/app/sdk/page"
	"github.com/jroedel/house-tablet/business/domain/alert/alertbus"
	"github.com/jroedel/house-tablet/business/domain/task/taskbus"
	"github.com/jroedel/house-tablet/business/domain/usage/usagebus"
	"github.com/jroedel/house-tablet/business/sdk/house"
	"github.com/jroedel/house-tablet/foundation/web"
)

// maxBody is the most any request may send. Nothing here sends more than a
// form of a few fields.
const maxBody = 64 << 10

// Policy is the response headers for every answer. Nothing from the internet:
// the page never talks to Home Assistant or GitHub; the core and the shell do.
var Policy = web.Policy{
	ContentSecurityPolicy: "default-src 'none'; script-src 'self'; style-src 'self'; " +
		"img-src 'self' data: blob:; font-src 'self'; connect-src 'self'; " +
		"form-action 'self'; base-uri 'none'; frame-ancestors 'none'",
	ReferrerPolicy: "no-referrer",
	CacheControl:   "no-store",
	FrameOptions:   "DENY",
}

// Config is everything the routes need.
type Config struct {
	Log      *slog.Logger
	Version  string
	Port     func() string // the port this server is bound to, known once bound
	Sessions *mid.Sessions
	Render   *page.Renderer

	// Location is the tablet's time zone, for Home's clock.
	Location *time.Location
	Now      func() time.Time

	// House is the house as Home Assistant reports it (business/sdk/house);
	// nil is a house not configured, which says so.
	House House
}

// House is what the screens and the events stream read, and the board
// writes through.
type House interface {
	Snapshot() house.Snapshot
	Changes() (<-chan struct{}, func())
	Entities() map[string]house.Entity
	Command(ctx context.Context, cmd map[string]any) (json.RawMessage, error)
	Config() house.Config
}

// noHouse is a house never configured: nothing in it, nothing changes.
type noHouse struct{}

func (noHouse) Snapshot() house.Snapshot { return house.Snapshot{Status: house.NotConfigured} }

func (noHouse) Config() house.Config { return house.Config{} }

func (noHouse) Changes() (<-chan struct{}, func()) { return make(chan struct{}), func() {} }

func (noHouse) Entities() map[string]house.Entity { return nil }

func (noHouse) Command(context.Context, map[string]any) (json.RawMessage, error) {
	return nil, house.ErrNotConnected
}

// New builds the handler.
func New(cfg Config) (http.Handler, error) {
	launch, err := launchapp.New(launchapp.Config{Sessions: cfg.Sessions, Render: cfg.Render})
	if err != nil {
		return nil, err
	}

	if cfg.House == nil {
		cfg.House = noHouse{}
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	if cfg.Location == nil {
		cfg.Location = time.Local
	}

	tasks := taskbus.New(cfg.House, cfg.Now, cfg.Location)
	alerts := alertbus.New(cfg.House, tasks, cfg.Now)

	// Urgent over every screen (docs/09): each page asks as it is drawn,
	// and /events redraws it when the alert's sensor changes.
	cfg.Render.SetUrgent(func() *page.Urgent {
		u := alerts.Urgent()
		if len(u) == 0 {
			return nil
		}
		b := &page.Urgent{Title: u[0].Title, Check: u[0].Check, More: len(u) - 1}
		if !u[0].Since.IsZero() {
			b.Since = "Since " + page.When(u[0].Since.In(cfg.Location), cfg.Now().In(cfg.Location))
		}
		return b
	})

	home, err := homeapp.New(homeapp.Config{Render: cfg.Render, House: cfg.House, Alerts: alerts, Location: cfg.Location, Now: cfg.Now})
	if err != nil {
		return nil, err
	}

	// The routes behind the session. Every write among them is checked for
	// where it came from.
	app := http.NewServeMux()
	maintenance, err := maintenanceapp.New(maintenanceapp.Config{
		Log: cfg.Log, Render: cfg.Render, Tasks: tasks, House: cfg.House, Location: cfg.Location, Now: cfg.Now,
	})
	if err != nil {
		return nil, err
	}
	alertScreen, err := alertapp.New(alertapp.Config{
		Log: cfg.Log, Render: cfg.Render, Alerts: alerts, House: cfg.House, Location: cfg.Location, Now: cfg.Now,
	})
	if err != nil {
		return nil, err
	}
	water, err := usageapp.New(usageapp.Config{
		Log: cfg.Log, Render: cfg.Render, House: cfg.House, Location: cfg.Location, Now: cfg.Now,
		Usage: usagebus.New(cfg.House, cfg.House.Config(), cfg.Now, cfg.Location),
	})
	if err != nil {
		return nil, err
	}

	app.HandleFunc("GET /{$}", home.Home)
	app.HandleFunc("GET /events", live.Handler(cfg.House.Changes))
	app.HandleFunc("GET /maintenance", maintenance.Board)
	app.HandleFunc("GET /maintenance/log", maintenance.Log)
	app.HandleFunc("GET /maintenance/{task}/done", maintenance.DoneSheet)
	app.HandleFunc("GET /maintenance/{task}/when", maintenance.WhenSheet)
	app.HandleFunc("POST /maintenance/{task}/done", maintenance.Done)
	app.HandleFunc("GET /water", water.Water)
	app.HandleFunc("GET /alerts", alertScreen.Alerts)

	// The open routes.
	root := http.NewServeMux()
	root.HandleFunc("GET "+page.StaticPrefix+"{hash}/{name...}", cfg.Render.Static)
	root.HandleFunc("GET /healthz", health.Handler(cfg.Version))
	root.HandleFunc("GET /open", launch.Open)
	root.Handle("/", web.Wrap(app,
		mid.Require(http.HandlerFunc(launch.Refused)),
		mid.RequireSameOrigin(cfg.Sessions, cfg.Port),
	))

	return web.Wrap(root,
		web.RequestID(),
		web.Logging(cfg.Log),
		web.Panics(cfg.Log),
		web.SecureHeaders(Policy),
		web.RequireLocalHost(cfg.Port),
		mid.Authenticate(cfg.Sessions),
		web.MaxBody(maxBody),
	), nil
}
