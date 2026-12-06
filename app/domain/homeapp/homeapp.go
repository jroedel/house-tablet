// Package homeapp is Home: the screen the kitchen sees all day
// (docs/05-screens.md, docs/06-brand-and-look.md).
//
// Calm by design: from across the kitchen it should look fine nearly all the
// time. Today, before the core reads Home Assistant, it shows the time and
// the date, the brand, and says plainly that the house is not connected yet
// -- never a green it can't vouch for (docs/05, "When Home Assistant can't be
// reached").
package homeapp

import (
	"embed"
	"net/http"
	"time"

	"github.com/jroedel/house-tablet/app/sdk/page"
)

//go:embed templates
var templates embed.FS

// Config is what the app needs.
type Config struct {
	Render *page.Renderer

	// Location is the tablet's time zone, as the shell reports it. Go on
	// Android can't always find the local zone by itself (mobile/), and a
	// kitchen clock an hour out is worse than none.
	Location *time.Location

	// Now is the clock; tests set their own.
	Now func() time.Time
}

// App holds the handlers.
type App struct{ cfg Config }

// New parses Home.
func New(cfg Config) (*App, error) {
	if cfg.Location == nil {
		cfg.Location = time.Local
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}

	if err := cfg.Render.Add("home", templates, "templates/home.html"); err != nil {
		return nil, err
	}

	return &App{cfg: cfg}, nil
}

// View is what Home's template is given.
type View struct {
	Time string // "10:42"
	Date string // "Saturday, 5 December"
}

// Home draws Home.
func (a *App) Home(w http.ResponseWriter, r *http.Request) {
	a.cfg.Render.Render(w, r, http.StatusOK, "home", clock(a.cfg.Now().In(a.cfg.Location)))
}

// clock is the time and the date as Home shows them, in the same words as
// the page's script keeps them (app/sdk/page/assets/app.mjs, clockText):
// twelve-hour with no a.m. or p.m., and the day before the month.
func clock(t time.Time) View {
	return View{Time: t.Format("3:04"), Date: t.Format("Monday, 2 January")}
}
