// Package mid is the request middleware that knows this app's idea of a
// session: who may use the pages, and whether a write came from one of them.
//
// There is one user, the tablet's own WebView, and the proof of it is the
// launch secret (docs/02-architecture.md, "Security on localhost"):
//
//   - The shell starts the Go core in its own process and is handed a launch
//     token by Start (mobile/). It opens the WebView at /open?k=<token>. A
//     token is good once, and only for two minutes. It is traded for the
//     session cookie.
//   - The token never leaves the app's process, so no other app on the tablet
//     can read it, and nothing can guess it.
//
// Adapted from reconcile-checks' app/sdk/mid, less its launch key and
// runtime.json: there a second start of the program, a separate process, had
// to prove itself to the first, and the cookie had to survive a restart for a
// browser tab that stayed open. Here the shell is the only "second start" and
// it lives in the same process, and every start of the core opens the WebView
// afresh at /open, so the session key can be made new at every start and kept
// only in memory.
package mid

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"net/http"
	"sync"
	"time"

	"github.com/jroedel/house-tablet/foundation/web"
)

// CookieName is the session cookie's name.
//
// No __Host- prefix: the prefix requires Secure, and this server speaks plain
// HTTP on 127.0.0.1, which browsers count as a secure context without TLS.
const CookieName = "house_tablet_session"

// FormField is the form field, and FormHeader the request header, that carry
// the form token. A page's script sends the header; a plain form, the field.
const (
	FormField  = "form_token"
	FormHeader = "X-Form-Token"
)

// tokenLife is how long a launch token may wait to be used. The shell opens
// it within a second; two minutes covers a slow start, and a token found in
// the WebView's history later is no good to anybody.
const tokenLife = 2 * time.Minute

// Sessions holds the session key and the launch tokens not yet used.
type Sessions struct {
	cookie string
	form   string
	now    func() time.Time

	mu     sync.Mutex
	tokens map[string]time.Time
}

// New builds the sessions for one start of the core, with a fresh key.
func New() *Sessions {
	key := random(32)

	return &Sessions{
		cookie: derive(key, "house-tablet session v1"),
		form:   derive(key, "house-tablet form token v1"),
		now:    time.Now,
		tokens: make(map[string]time.Time),
	}
}

// Mint makes a launch token, good once, for two minutes.
func (s *Sessions) Mint() string {
	token := base64.RawURLEncoding.EncodeToString(random(32))

	s.mu.Lock()
	defer s.mu.Unlock()

	now := s.now()
	for t, expires := range s.tokens {
		if now.After(expires) {
			delete(s.tokens, t)
		}
	}
	s.tokens[token] = now.Add(tokenLife)

	return token
}

// Redeem uses a launch token up, reporting whether it was good.
func (s *Sessions) Redeem(token string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()

	expires, ok := s.tokens[token]
	if !ok {
		return false
	}
	delete(s.tokens, token)

	return !s.now().After(expires)
}

// Cookie is the session cookie, to set once a launch token is redeemed.
func (s *Sessions) Cookie() *http.Cookie {
	return &http.Cookie{
		Name:     CookieName,
		Value:    s.cookie,
		Path:     "/",
		HttpOnly: true,
		SameSite: http.SameSiteStrictMode,
	}
}

// FormToken is the value every form carries.
func (s *Sessions) FormToken() string { return s.form }

func (s *Sessions) hasSession(r *http.Request) bool {
	c, err := r.Cookie(CookieName)

	return err == nil && subtle.ConstantTimeCompare([]byte(c.Value), []byte(s.cookie)) == 1
}

// --- the gates ----------------------------------------------------------------

type ctxKey int

const sessionKey ctxKey = 1

// Authenticate notes whether the request carries the session cookie, and
// refuses nobody, so that /open and the "not here" page live in the same
// chain as everything they protect.
func Authenticate(s *Sessions) web.Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if s.hasSession(r) {
				r = r.WithContext(context.WithValue(r.Context(), sessionKey, true))
			}

			next.ServeHTTP(w, r)
		})
	}
}

// HasSession reports whether Authenticate found the session.
func HasSession(ctx context.Context) bool {
	ok, _ := ctx.Value(sessionKey).(bool)
	return ok
}

// Require answers a request without the session with refused.
func Require(refused http.Handler) web.Middleware {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !HasSession(r.Context()) {
				refused.ServeHTTP(w, r)
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}

// RequireSameOrigin refuses a write that no page of this server asked for: the
// browser's own word on where it came from (web.SameOriginOnly), and then the
// form token, which only a page of ours could have put in it.
func RequireSameOrigin(s *Sessions, port func() string) web.Middleware {
	origin := web.SameOriginOnly(port)

	return func(next http.Handler) http.Handler {
		token := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if safe(r.Method) {
				next.ServeHTTP(w, r)
				return
			}

			got := r.Header.Get(FormHeader)
			if got == "" {
				got = r.PostFormValue(FormField)
			}

			if subtle.ConstantTimeCompare([]byte(got), []byte(s.form)) != 1 {
				// A page from before the core last started: an update, most
				// likely. Home is always safe to go back to.
				http.Error(w, "This screen is out of date. Go back to Home and try again.", http.StatusForbidden)
				return
			}

			next.ServeHTTP(w, r)
		})

		return origin(token)
	}
}

func safe(method string) bool {
	return method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions
}

// --- helpers --------------------------------------------------------------------

func random(n int) []byte {
	b := make([]byte, n)
	rand.Read(b) // documented never to fail

	return b
}

func derive(key []byte, label string) string {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(label))

	return base64.RawURLEncoding.EncodeToString(m.Sum(nil))
}
