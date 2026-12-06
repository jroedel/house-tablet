package mid_test

import (
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"

	"github.com/jroedel/house-tablet/app/sdk/mid"
	"github.com/jroedel/house-tablet/foundation/web"
)

func TestRedeemOnce(t *testing.T) {
	s := mid.New()
	token := s.Mint()

	if !s.Redeem(token) {
		t.Fatal("a fresh token was refused")
	}
	if s.Redeem(token) {
		t.Fatal("a token was good twice")
	}
	if s.Redeem("") || s.Redeem("made-up") {
		t.Fatal("a token never minted was accepted")
	}
}

func TestTwoStartsDoNotShareASession(t *testing.T) {
	a, b := mid.New(), mid.New()

	if a.Cookie().Value == b.Cookie().Value || a.FormToken() == b.FormToken() {
		t.Fatal("two starts of the core made the same session")
	}
}

// TestRequireSameOrigin drives the gate a write passes through: the browser's
// word on where the request came from, then the form token.
func TestRequireSameOrigin(t *testing.T) {
	s := mid.New()
	port := func() string { return "7461" }

	reached := false
	h := web.Wrap(http.HandlerFunc(func(http.ResponseWriter, *http.Request) { reached = true }),
		mid.RequireSameOrigin(s, port))

	cases := []struct {
		name   string
		method string
		site   string
		token  string
		want   bool
	}{
		{"a read needs no token", http.MethodGet, "cross-site", "", true},
		{"our own form, with its token", http.MethodPost, "same-origin", s.FormToken(), true},
		{"our own page, without the token", http.MethodPost, "same-origin", "", false},
		{"a stale token, from before a restart", http.MethodPost, "same-origin", mid.New().FormToken(), false},
		{"another site, even with the token", http.MethodPost, "cross-site", s.FormToken(), false},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			reached = false

			form := url.Values{mid.FormField: {c.token}}.Encode()
			r := httptest.NewRequest(c.method, "/", strings.NewReader(form))
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
			r.Header.Set("Sec-Fetch-Site", c.site)
			w := httptest.NewRecorder()

			h.ServeHTTP(w, r)

			if reached != c.want {
				t.Errorf("reached the handler: %v, want %v (status %d)", reached, c.want, w.Code)
			}
		})
	}
}
