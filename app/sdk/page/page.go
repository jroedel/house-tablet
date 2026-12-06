// Package page renders the app's pages and serves its embedded files.
//
// Every page is html/template, parsed once at start: a template that does not
// parse stops the core from starting, so the shell shows its plain fallback
// screen (docs/02-architecture.md) rather than a 500 on the kitchen wall. Each
// app hands over its own templates, which are parsed together with the shared
// base (templates/base.html).
//
// The embedded files (the stylesheet, the script, the fonts and the brand's
// images, docs/06-brand-and-look.md) are served under a hash of their
// contents, so the WebView may keep them for ever and still never runs an old
// script after the app updates itself. Everything is in the binary: nothing
// is fetched from the internet (doc 06, point 4).
//
// Copied from reconcile-checks' app/sdk/page, less its icons and menu.
package page

import (
	"bytes"
	"crypto/sha256"
	"embed"
	"encoding/hex"
	"fmt"
	"html/template"
	"io/fs"
	"log/slog"
	"maps"
	"math"
	"net/http"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/jroedel/house-tablet/app/sdk/mid"
)

//go:embed templates/base.html
var baseFS embed.FS

//go:embed assets
var assetsFS embed.FS

// StaticPrefix is where the embedded files are served.
const StaticPrefix = "/static/"

// View is what every template is given. A page's own data is .Data.
type View struct {
	Session   bool   // the session cookie was presented; loads the script
	FormToken string // for every form that writes
	Version   string

	Stylesheet, Script string

	// Urgent is an Urgent alert on now, drawn as a red band at the top of
	// every screen but Home and Alerts, which draw it themselves (docs/09).
	Urgent *Urgent

	Data any
}

// Urgent is the band: the newest Urgent alert, and how many more.
type Urgent struct {
	Title, Check, Since string
	More                int
}

// Bar is the top bar of every screen behind Home (templates/base.html,
// "bar"): the way back, the screen's name, at most one other way, the time.
type Bar struct {
	Back, BackText string // "/", "Home"
	Title          string
	Aside          *Link
	Time           string // "10:42", kept current by the page's script
}

// Link is a way to another screen.
type Link struct{ Href, Text string }

// Renderer holds the parsed pages and the embedded files.
type Renderer struct {
	log      *slog.Logger
	sessions *mid.Sessions
	version  string

	pages  map[string]*template.Template
	assets map[string]asset // by name, e.g. "app.css", "img/logo-negative.png"

	urgent    func() *Urgent
	ownUrgent map[string]bool
}

// SetUrgent tells every page how to ask for an Urgent alert. Set once,
// before the server serves.
func (r *Renderer) SetUrgent(f func() *Urgent) { r.urgent = f }

// DrawsUrgent marks a page that shows Urgent its own way (Home all red,
// Alerts in its list), so the band isn't drawn over it too. A page can't
// say so in its template: an empty {{define}} doesn't replace the base's
// (text/template's rule), and a body written only to be non-empty would
// read as a mistake.
func (r *Renderer) DrawsUrgent(name string) { r.ownUrgent[name] = true }

type asset struct {
	body []byte
	hash string
	kind string
}

// New loads the embedded files and the shared base.
func New(log *slog.Logger, sessions *mid.Sessions, version string) (*Renderer, error) {
	r := &Renderer{
		log:       log,
		sessions:  sessions,
		version:   version,
		pages:     make(map[string]*template.Template),
		assets:    make(map[string]asset),
		ownUrgent: map[string]bool{},
	}

	err := fs.WalkDir(assetsFS, "assets", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}

		// A script's tests live beside it and are never served.
		if strings.HasSuffix(p, "_test.mjs") {
			return nil
		}

		body, err := assetsFS.ReadFile(p)
		if err != nil {
			return err
		}

		sum := sha256.Sum256(body)
		r.assets[strings.TrimPrefix(p, "assets/")] = asset{
			body: body,
			hash: hex.EncodeToString(sum[:5]),
			kind: contentType(p),
		}

		return nil
	})
	if err != nil {
		return nil, fmt.Errorf("page: reading the embedded files: %w", err)
	}

	for _, need := range []string{"app.css", "app.mjs"} {
		if _, ok := r.assets[need]; !ok {
			return nil, fmt.Errorf("page: the embedded file %s is missing", need)
		}
	}

	return r, nil
}

// Add parses one page: file, in fsys, defining "content" (and, if it likes,
// "title"), together with the base. name is what Render is called with.
func (r *Renderer) Add(name string, fsys fs.FS, file string) error {
	if _, dup := r.pages[name]; dup {
		return fmt.Errorf("page: two pages are both called %q", name)
	}

	// asset is a page's way to name an embedded file, an image usually, at
	// its hashed address.
	t, err := template.New(name).Funcs(template.FuncMap{"asset": r.URL}).ParseFS(baseFS, "templates/base.html")
	if err != nil {
		return fmt.Errorf("page: parsing the base: %w", err)
	}

	if _, err := t.ParseFS(fsys, file); err != nil {
		return fmt.Errorf("page: parsing %s: %w", file, err)
	}

	r.pages[name] = t

	return nil
}

// Pages lists the pages added, for a test that every one renders.
func (r *Renderer) Pages() []string { return slices.Sorted(maps.Keys(r.pages)) }

// URL is the address an embedded file is served at, with its hash.
func (r *Renderer) URL(name string) string {
	a, ok := r.assets[name]
	if !ok {
		return ""
	}

	return StaticPrefix + a.hash + "/" + name
}

// Render writes a page. It renders into a buffer first, so a template that
// fails half way never sends half a page under a 200.
func (r *Renderer) Render(w http.ResponseWriter, req *http.Request, status int, name string, data any) {
	t, ok := r.pages[name]
	if !ok {
		r.log.ErrorContext(req.Context(), "no such page", "page", name)
		http.Error(w, "Something went wrong on this screen.", http.StatusInternalServerError)

		return
	}

	view := View{
		Session:    mid.HasSession(req.Context()),
		FormToken:  r.sessions.FormToken(),
		Version:    r.version,
		Stylesheet: r.URL("app.css"),
		Script:     r.URL("app.mjs"),
		Data:       data,
	}
	if r.urgent != nil && view.Session && !r.ownUrgent[name] {
		view.Urgent = r.urgent()
	}

	var buf bytes.Buffer
	if err := t.ExecuteTemplate(&buf, "base", view); err != nil {
		r.log.ErrorContext(req.Context(), "rendering a page", "page", name, "err", err)
		http.Error(w, "Something went wrong on this screen.", http.StatusInternalServerError)

		return
	}

	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	w.Write(buf.Bytes())
}

// contentType names the type of each kind of embedded file.
//
// Stated here rather than asked of mime.TypeByExtension, which reads the
// system's own tables: Android's and a development machine's differ, and a
// WebView refuses a module script served as anything but JavaScript, so the
// page would quietly lose its script on exactly one of the two.
func contentType(name string) string {
	switch path.Ext(name) {
	case ".css":
		return "text/css; charset=utf-8"
	case ".mjs", ".js":
		return "text/javascript; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".png":
		return "image/png"
	case ".ttf":
		return "font/ttf"
	case ".otf":
		return "font/otf"
	case ".txt":
		return "text/plain; charset=utf-8"
	default:
		return "application/octet-stream"
	}
}

// Static serves the embedded files at /static/{hash}/{name}.
//
// A file asked for under its current hash may be kept for ever. One asked for
// under another hash -- a page rendered by the version before an update, or a
// font named by a path relative to the stylesheet's -- is still served, the
// current content, but not to be kept, so the next load asks again.
func (r *Renderer) Static(w http.ResponseWriter, req *http.Request) {
	hash := req.PathValue("hash")
	name := req.PathValue("name")

	a, ok := r.assets[name]
	if !ok {
		http.NotFound(w, req)
		return
	}

	h := w.Header()
	if hash == a.hash {
		h.Set("Cache-Control", "public, max-age=31536000, immutable")
	} else {
		h.Set("Cache-Control", "no-cache")
	}
	h.Set("Content-Type", a.kind)

	w.Write(a.body)
}

// Thousands is a whole number with its thousands marked, as a kitchen reads
// it: 2,870.
func Thousands(f float64) string {
	n := int64(math.Round(f))
	s := strconv.FormatInt(max(n, -n), 10)

	var out []byte
	for i, c := range []byte(s) {
		if i > 0 && (len(s)-i)%3 == 0 {
			out = append(out, ',')
		}
		out = append(out, c)
	}

	if n < 0 {
		return "-" + string(out)
	}
	return string(out)
}

// Clock is a time as a kitchen reads it: "6:52 a.m.".
func Clock(t time.Time) string { return meridiem.Replace(t.Format("3:04 PM")) }

var meridiem = strings.NewReplacer("AM", "a.m.", "PM", "p.m.")

// When is a past moment from now's point of view: "6:52 a.m.",
// "yesterday, 6:00 p.m.", "Thursday, 6:00 p.m.", "20 November".
func When(t, now time.Time) string {
	y, m, d := now.Date()
	today := time.Date(y, m, d, 0, 0, 0, 0, now.Location())
	switch {
	case !t.Before(today):
		return Clock(t)
	case !t.Before(today.AddDate(0, 0, -1)):
		return "yesterday, " + Clock(t)
	case !t.Before(today.AddDate(0, 0, -6)):
		return t.Format("Monday") + ", " + Clock(t)
	}
	return t.Format("2 January")
}
