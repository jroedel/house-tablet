package muxer_test

import (
	"context"
	"encoding/json"
	"io"
	"log/slog"
	"maps"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jroedel/house-tablet/app/sdk/mid"
	"github.com/jroedel/house-tablet/app/sdk/muxer"
	"github.com/jroedel/house-tablet/app/sdk/page"
	"github.com/jroedel/house-tablet/business/sdk/house"
)

const host = "127.0.0.1:7461"

type fixture struct {
	h        http.Handler
	sessions *mid.Sessions
	render   *page.Renderer
}

// setup is the whole server, on a clock stopped at an invented moment.
func setup(t *testing.T) *fixture {
	t.Helper()
	return setupWith(t, nil)
}

// setupWith is the whole server with a house in it; nil is a house never
// configured.
func setupWith(t *testing.T, home muxer.House) *fixture {
	t.Helper()

	log := slog.New(slog.NewTextHandler(io.Discard, nil))
	sessions := mid.New()

	render, err := page.New(log, sessions, "v0.0.0-test")
	if err != nil {
		t.Fatal(err)
	}

	h, err := muxer.New(muxer.Config{
		Log:      log,
		Version:  "v0.0.0-test",
		Port:     func() string { return "7461" },
		Sessions: sessions,
		Render:   render,
		House:    home,
		Location: time.UTC,
		Now:      func() time.Time { return time.Date(2026, 12, 5, 10, 42, 0, 0, time.UTC) },
	})
	if err != nil {
		t.Fatal(err)
	}

	return &fixture{h: h, sessions: sessions, render: render}
}

// do sends one request to the mounted handler, as the WebView would: to
// 127.0.0.1 on the server's port, with the session cookie if asked.
func (f *fixture) do(method, path string, session bool, edit func(*http.Request)) *httptest.ResponseRecorder {
	return f.post(method, path, "", session, edit)
}

// post is do with a form body.
func (f *fixture) post(method, path, form string, session bool, edit func(*http.Request)) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(form))
	if form != "" {
		r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	}
	r.Host = host
	if session {
		r.AddCookie(f.sessions.Cookie())
	}
	if edit != nil {
		edit(r)
	}

	w := httptest.NewRecorder()
	f.h.ServeHTTP(w, r)

	return w
}

func TestHomeWithTheSession(t *testing.T) {
	t.Parallel()
	f := setup(t)

	w := f.do(http.MethodGet, "/", true, nil)
	if w.Code != http.StatusOK {
		t.Fatalf("status %d, want 200", w.Code)
	}

	body := w.Body.String()
	for _, want := range []string{"10:42", "Saturday, 5 December", "Not connected yet", `alt="Schoenstatt Fathers"`, "app.mjs"} {
		if !strings.Contains(body, want) {
			t.Errorf("Home is missing %q", want)
		}
	}
}

// TestTheGates reaches the app by every wrong way in, and checks each is
// refused by the gate that should refuse it.
func TestTheGates(t *testing.T) {
	t.Parallel()
	f := setup(t)

	cases := []struct {
		name    string
		path    string
		session bool
		edit    func(*http.Request)
		want    int
	}{
		{"no session", "/", false, nil, http.StatusUnauthorized},
		{"the events stream, with no session", "/events", false, nil, http.StatusUnauthorized},
		{"Water and power, with no session", "/water", false, nil, http.StatusUnauthorized},
		{"Maintenance, with no session", "/maintenance", false, nil, http.StatusUnauthorized},
		{"the events stream, by another name for this server", "/events", true, func(r *http.Request) { r.Host = "evil.example:7461" }, http.StatusMisdirectedRequest},
		{"DNS rebinding: another name for this server", "/", true, func(r *http.Request) { r.Host = "evil.example:7461" }, http.StatusMisdirectedRequest},
		{"localhost is not the address the WebView uses", "/", true, func(r *http.Request) { r.Host = "localhost:7461" }, http.StatusMisdirectedRequest},
		{"another port", "/", true, func(r *http.Request) { r.Host = "127.0.0.1:7462" }, http.StatusMisdirectedRequest},
		{"a forged cookie", "/", false, func(r *http.Request) { r.AddCookie(&http.Cookie{Name: mid.CookieName, Value: "guess"}) }, http.StatusUnauthorized},
		{"a cookie from an earlier start of the core", "/", false, func(r *http.Request) { r.AddCookie(mid.New().Cookie()) }, http.StatusUnauthorized},
		{"a page that doesn't exist, without the session", "/settings", false, nil, http.StatusUnauthorized},
		{"a page that doesn't exist, with it", "/settings", true, nil, http.StatusNotFound},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if w := f.do(http.MethodGet, c.path, c.session, c.edit); w.Code != c.want {
				t.Errorf("status %d, want %d", w.Code, c.want)
			}
		})
	}
}

func TestOpen(t *testing.T) {
	t.Parallel()
	f := setup(t)
	token := f.sessions.Mint()

	w := f.do(http.MethodGet, "/open?k="+token, false, nil)
	if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/" {
		t.Fatalf("a good token: status %d to %q, want 303 to /", w.Code, w.Header().Get("Location"))
	}

	cookie := w.Result().Cookies()
	if len(cookie) != 1 || cookie[0].Name != mid.CookieName || !cookie[0].HttpOnly || cookie[0].SameSite != http.SameSiteStrictMode {
		t.Fatalf("the session cookie: %+v", cookie)
	}

	if w := f.do(http.MethodGet, "/open?k="+token, false, nil); w.Code != http.StatusForbidden {
		t.Errorf("the same token again: status %d, want 403", w.Code)
	}

	if w := f.do(http.MethodGet, "/open?k="+token, true, nil); w.Code != http.StatusSeeOther {
		t.Errorf("a used token, but the session already held: status %d, want 303", w.Code)
	}
}

func TestOpenRoutes(t *testing.T) {
	t.Parallel()
	f := setup(t)

	if w := f.do(http.MethodGet, "/healthz", false, nil); w.Code != http.StatusOK || w.Body.String() != "ok v0.0.0-test\n" {
		t.Errorf("/healthz: %d %q", w.Code, w.Body.String())
	}

	for _, name := range []string{"app.css", "app.mjs", "fonts/Ubuntu-Light.ttf", "img/logo-negative.png"} {
		w := f.do(http.MethodGet, f.render.URL(name), false, nil)
		if w.Code != http.StatusOK || !strings.Contains(w.Header().Get("Cache-Control"), "immutable") {
			t.Errorf("%s: status %d, Cache-Control %q", name, w.Code, w.Header().Get("Cache-Control"))
		}
	}

	if f.render.URL("app_test.mjs") != "" {
		t.Error("a script's tests have an address")
	}
	if w := f.do(http.MethodGet, page.StaticPrefix+"0000000000/app_test.mjs", false, nil); w.Code != http.StatusNotFound {
		t.Errorf("a script's tests were served")
	}
}

func TestHeaders(t *testing.T) {
	t.Parallel()
	f := setup(t)

	h := f.do(http.MethodGet, "/", true, nil).Header()
	if h.Get("Content-Security-Policy") != muxer.Policy.ContentSecurityPolicy {
		t.Errorf("Content-Security-Policy: %q", h.Get("Content-Security-Policy"))
	}
	if h.Get("Cache-Control") != "no-store" || h.Get("X-Content-Type-Options") != "nosniff" {
		t.Errorf("headers: %v", h)
	}
}

// TestEveryPageRenders renders each page the apps added, so a template that
// parses but fails when run is found here and not on the wall.
func TestEveryPageRenders(t *testing.T) {
	t.Parallel()
	f := setup(t)

	if got := f.render.Pages(); len(got) == 0 {
		t.Fatal("no pages")
	}

	if w := f.do(http.MethodGet, "/", false, nil); !strings.Contains(w.Body.String(), "kitchen tablet") {
		t.Errorf("the refused page: %q", w.Body.String())
	}
}

// stubHouse is a connected house with one task overdue, which records the
// commands it is sent.
type stubHouse struct {
	mu   sync.Mutex
	cmds []map[string]any

	// noTasks empties the board; alerts adds entities.
	noTasks bool
	alerts  map[string]house.Entity
}

func (*stubHouse) Snapshot() house.Snapshot { return house.Snapshot{Status: house.Connected} }

func (*stubHouse) Changes() (<-chan struct{}, func()) { return make(chan struct{}), func() {} }

func (*stubHouse) Config() house.Config { return house.Config{} }

func (h *stubHouse) Entities() map[string]house.Entity {
	out := map[string]house.Entity{}
	if !h.noTasks {
		out["sensor.washer_clean"] = house.Entity{State: "overdue", Attributes: map[string]any{"friendly_name": "Washer clean", "room": "Laundry", "next_due": "2026-12-03"}}
		out["input_datetime.washer_clean_last_done"] = house.Entity{State: "2026-11-03"}
	}
	maps.Copy(out, h.alerts)
	return out
}

func (h *stubHouse) Command(_ context.Context, cmd map[string]any) (json.RawMessage, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.cmds = append(h.cmds, cmd)
	if cmd["type"] == "history/history_during_period" {
		return json.RawMessage(`{}`), nil
	}
	if cmd["type"] == "todo/item/list" {
		return json.RawMessage(`{"items":[{"summary":"Washer clean · 3 Nov 2026","due":"2026-11-03"}]}`), nil
	}
	return json.RawMessage(`{}`), nil
}

func (h *stubHouse) calls() int {
	h.mu.Lock()
	defer h.mu.Unlock()
	n := 0
	for _, c := range h.cmds {
		if c["type"] == "call_service" {
			n++
		}
	}
	return n
}

func TestMaintenance(t *testing.T) {
	t.Parallel()
	h := &stubHouse{}
	f := setupWith(t, h)

	pages := []struct{ path, want string }{
		{"/", "1 to see to"},
		{"/maintenance", "Washer clean"},
		{"/maintenance/washer_clean/done", "done today?"},
		{"/maintenance/washer_clean/when", "Earlier"},
		{"/maintenance/log", "Washer clean"},
		{"/water", "once the tablet is connected"},
	}
	for _, p := range pages {
		w := f.do(http.MethodGet, p.path, true, nil)
		if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), p.want) {
			t.Errorf("%s: status %d, want 200 with %q", p.path, w.Code, p.want)
		}
	}

	// A task the site has since removed: back to the board, not an error.
	if w := f.do(http.MethodGet, "/maintenance/no_such_task/done", true, nil); w.Code != http.StatusSeeOther {
		t.Errorf("an unknown task: status %d, want 303 to the board", w.Code)
	}

	// Marking a job done is the one thing on the tablet that changes the
	// house's record, so each wrong way of asking is refused before it
	// reaches Home Assistant.
	token := "form_token=" + f.sessions.FormToken()
	refused := []struct {
		name    string
		form    string
		session bool
		edit    func(*http.Request)
	}{
		{"without the session", token + "&date=2026-12-05", false, nil},
		{"without the form's token", "date=2026-12-05", true, nil},
		{"with a stale token", "form_token=" + mid.New().FormToken() + "&date=2026-12-05", true, nil},
		{"from another site", token + "&date=2026-12-05", true, func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "cross-site") }},
		{"by another name for this server", token + "&date=2026-12-05", true, func(r *http.Request) { r.Host = "evil.example:7461" }},
	}
	for _, c := range refused {
		t.Run(c.name, func(t *testing.T) {
			if w := f.post(http.MethodPost, "/maintenance/washer_clean/done", c.form, c.session, c.edit); w.Code < 400 {
				t.Errorf("status %d, want a refusal", w.Code)
			}
		})
	}
	if n := h.calls(); n != 0 {
		t.Fatalf("%d calls reached Home Assistant from refused requests", n)
	}

	if w := f.post(http.MethodPost, "/maintenance/washer_clean/done", token+"&date=2026-12-06", true, nil); w.Code != http.StatusUnprocessableEntity {
		t.Errorf("tomorrow: status %d, want 422", w.Code)
	}

	w := f.post(http.MethodPost, "/maintenance/washer_clean/done", token+"&date=2026-12-05", true, func(r *http.Request) { r.Header.Set("Sec-Fetch-Site", "same-origin") })
	if w.Code != http.StatusSeeOther || !strings.HasPrefix(w.Header().Get("Location"), "/maintenance") {
		t.Fatalf("Done: status %d to %q, want 303 to Maintenance", w.Code, w.Header().Get("Location"))
	}
	if n := h.calls(); n != 1 {
		t.Errorf("%d calls, want the one Done script", n)
	}
}

func TestAllWell(t *testing.T) {
	t.Parallel()
	f := setupWith(t, &stubHouse{noTasks: true})

	if body := f.do(http.MethodGet, "/", true, nil).Body.String(); !strings.Contains(body, "All well") {
		t.Errorf("Home with nothing to see to:\n%s", body)
	}
	if body := f.do(http.MethodGet, "/alerts", true, nil).Body.String(); !strings.Contains(body, "Nothing to see to.") {
		t.Errorf("Alerts with nothing on:\n%s", body)
	}
}

// TestUrgentOverEveryScreen: Home turns red, every other screen has the
// band, and Alerts lists it instead.
func TestUrgentOverEveryScreen(t *testing.T) {
	t.Parallel()
	f := setupWith(t, &stubHouse{alerts: map[string]house.Entity{
		"binary_sensor.example_drain_pan": {State: "on", Changed: time.Date(2026, 12, 5, 10, 39, 0, 0, time.UTC), Labels: []string{"alert"},
			Attributes: map[string]any{"severity": "urgent", "title": "Water at the air handler", "check": "Check the drain pan in the attic now."}},
	}})

	home := f.do(http.MethodGet, "/", true, nil).Body.String()
	for _, want := range []string{`<body class="urgent">`, "Water at the air handler", "Since 10:39 a.m.", `href="/alerts">What to do`} {
		if !strings.Contains(home, want) {
			t.Errorf("Home is missing %q", want)
		}
	}
	if strings.Contains(home, "urgent-band") {
		t.Error("Home drew the band as well")
	}

	for _, path := range []string{"/maintenance", "/maintenance/log", "/water"} {
		body := f.do(http.MethodGet, path, true, nil).Body.String()
		if !strings.Contains(body, "urgent-band") || !strings.Contains(body, "Check the drain pan in the attic now. Since 10:39 a.m.") {
			t.Errorf("%s has no Urgent band", path)
		}
	}

	alerts := f.do(http.MethodGet, "/alerts", true, nil).Body.String()
	if strings.Contains(alerts, "urgent-band") || !strings.Contains(alerts, "#g-urgent") || !strings.Contains(alerts, "Water at the air handler") {
		t.Errorf("Alerts:\n%s", alerts)
	}

	// The refused page, without the session, says nothing about the house.
	if body := f.do(http.MethodGet, "/", false, nil).Body.String(); strings.Contains(body, "air handler") {
		t.Error("an Urgent alert shown without the session")
	}
}
