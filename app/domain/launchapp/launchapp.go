// Package launchapp is how the WebView gets in: trading a launch token for the
// session, and the page for anything that arrives without either
// (docs/02-architecture.md, "Security on localhost").
//
// Adapted from reconcile-checks' launchapp, less its /launch (a second start
// of a desktop program asking for a token) and Quit: the shell holds the
// token already, and the kiosk is never quit.
package launchapp

import (
	"embed"
	"net/http"

	"github.com/jroedel/house-tablet/app/sdk/mid"
	"github.com/jroedel/house-tablet/app/sdk/page"
)

//go:embed templates
var templates embed.FS

// Config is what the app needs.
type Config struct {
	Sessions *mid.Sessions
	Render   *page.Renderer
}

// App holds the handlers.
type App struct{ cfg Config }

// New parses the app's pages.
func New(cfg Config) (*App, error) {
	if err := cfg.Render.Add("refused", templates, "templates/refused.html"); err != nil {
		return nil, err
	}

	return &App{cfg: cfg}, nil
}

// Open trades a launch token for the session cookie, and goes Home.
//
// A token already used -- the WebView reloading, or going back in its
// history -- is no good; but if the WebView already has the session, it is
// simply sent on rather than told off.
func (a *App) Open(w http.ResponseWriter, r *http.Request) {
	// Always Home, never an address from the query: nothing here sends the
	// WebView anywhere a link chose.
	if a.cfg.Sessions.Redeem(r.URL.Query().Get("k")) {
		http.SetCookie(w, a.cfg.Sessions.Cookie())
		http.Redirect(w, r, "/", http.StatusSeeOther)

		return
	}

	if mid.HasSession(r.Context()) {
		http.Redirect(w, r, "/", http.StatusSeeOther)
		return
	}

	a.cfg.Render.Render(w, r, http.StatusForbidden, "refused", nil)
}

// Refused is the page for a request without the session.
func (a *App) Refused(w http.ResponseWriter, r *http.Request) {
	a.cfg.Render.Render(w, r, http.StatusUnauthorized, "refused", nil)
}
