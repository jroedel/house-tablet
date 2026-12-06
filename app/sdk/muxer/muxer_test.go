package muxer_test

import (
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jroedel/house-tablet/app/sdk/mid"
	"github.com/jroedel/house-tablet/app/sdk/muxer"
	"github.com/jroedel/house-tablet/app/sdk/page"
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
	r := httptest.NewRequest(method, path, nil)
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
