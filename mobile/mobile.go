// Package mobile is the Go core's face to the Android shell: the few calls
// `gomobile bind` exports into the .aar the Kotlin shell loads
// (docs/02-architecture.md, "How the shell and the core talk").
//
//	Start    starts the core's web server on 127.0.0.1, and hands back the
//	         port and a one-time launch token for the WebView
//	Stop     stops it
//	Healthy  whether it answers, asked by the shell after an update
//
// Everything on the screen goes through the web server, not through here: a
// new call in this package is a change to the shell's contract, and said so
// in its PR (CLAUDE.md, section 0). gomobile can only bind what Java can say,
// so the surface is kept to strings, ints, bools and two small structs.
//
// The core runs in the shell's own process. That is what lets the launch
// token be handed over in memory, where no other app can read it, rather
// than through a file (docs/02, "Security on localhost").
package mobile

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strconv"
	"sync"
	"time"

	// The time-zone database, in the binary. Android keeps its own in a
	// place and format Go's lookup has changed its mind about between
	// releases, and a kitchen clock an hour out because a zone couldn't be
	// found is worse than half a megabyte.
	_ "time/tzdata"

	"github.com/jroedel/house-tablet/app/sdk/mid"
	"github.com/jroedel/house-tablet/app/sdk/muxer"
	"github.com/jroedel/house-tablet/app/sdk/page"
	"github.com/jroedel/house-tablet/business/domain/alert/alertbus"
	"github.com/jroedel/house-tablet/business/domain/task/taskbus"
	"github.com/jroedel/house-tablet/business/sdk/house"
	"github.com/jroedel/house-tablet/foundation/logger"
	"github.com/jroedel/house-tablet/foundation/web"
)

// Options is what the shell tells the core at start. In Java it is a class
// with a constructor and a getter and setter for each field.
type Options struct {
	// ConfigDir holds the house's configuration and credentials, put on at
	// provisioning (docs/11); DataDir is the core's own (docs/02, "Where
	// files live on the tablet"). Neither is read yet: the core reads Home
	// Assistant from a later PR on.
	ConfigDir string
	DataDir   string

	// Version is the app's versionName, from the shell's build, so that the
	// version /healthz reports is the one Android installed.
	Version string

	// TimeZone is the tablet's zone as Android knows it, an IANA name
	// ("America/Chicago"). Go inside an Android app does not reliably find
	// the local zone by itself, and the shell does. Empty means the core's
	// own idea, which on a development machine is right.
	TimeZone string

	// HassURL and HassToken are Home Assistant's address and the tablet's
	// own long-lived token (docs/07, docs/11); House is the house's
	// description for the screens, a JSON object naming its entities and
	// rates (docs/11, "Configuration, beside the credentials"). The shell
	// keeps them encrypted and hands them over here, in memory, at every
	// start. Empty until provisioning puts them on: the core then says "Not
	// connected yet". The token is never logged.
	HassURL   string
	HassToken string
	House     string
}

// Session is what Start hands back.
type Session struct {
	port  int
	token string
}

// Port is the port the core listens on, on 127.0.0.1. A new free port at
// every start (docs/02): the shell owns the only page and reopens it after
// every start, so a fixed port would buy nothing and could collide.
func (s *Session) Port() int { return s.port }

// Origin is the only address the WebView may show: the shell refuses to
// navigate anywhere else (docs/02, "Security on localhost", point 5).
func (s *Session) Origin() string { return "http://127.0.0.1:" + strconv.Itoa(s.port) }

// OpenURL is where the WebView opens: the launch token, traded for the
// session cookie (app/domain/launchapp). Good once, for two minutes.
func (s *Session) OpenURL() string { return s.Origin() + "/open?k=" + s.token }

// grace is how long Stop waits for requests in flight.
const grace = 2 * time.Second

type core struct {
	port     int
	sessions *mid.Sessions
	stop     context.CancelFunc
	done     chan struct{}
	alerts   *alertbus.Bus
}

var (
	mu      sync.Mutex
	running *core
)

// Start starts the core, or, if it is already running, hands back a fresh
// launch token for it: Android may recreate the shell's activity (and so its
// WebView) without restarting the process, and the new WebView needs a token
// of its own.
func Start(o *Options) (*Session, error) {
	mu.Lock()
	defer mu.Unlock()

	if running != nil {
		return &Session{port: running.port, token: running.sessions.Mint()}, nil
	}

	if o == nil {
		o = &Options{}
	}

	version := o.Version
	if version == "" {
		version = "dev"
	}

	loc := time.Local
	if o.TimeZone != "" {
		l, err := time.LoadLocation(o.TimeZone)
		if err != nil {
			return nil, fmt.Errorf("the time zone %q: %w", o.TimeZone, err)
		}
		loc = l
	}

	// stderr reaches Android's log (logcat) through gomobile's runtime.
	log := logger.New(os.Stderr, slog.LevelInfo)

	// 127.0.0.1 only, never every interface: nothing else on the network
	// reaches the tablet's screens.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return nil, fmt.Errorf("listening on 127.0.0.1: %w", err)
	}

	// The house: a bad "house" setting is logged and treated as empty
	// rather than failing the start, so the wall shows the time and says
	// what it can, instead of the fallback screen. The shell checks it is
	// JSON as it arrives (Config.kt), so this is a JSON object of the wrong
	// shape, at worst.
	hcfg, err := house.ParseConfig(o.House)
	if err != nil {
		log.Warn("the house setting can't be read; showing none", "err", err)
	}
	home := house.New(house.Settings{URL: o.HassURL, Token: o.HassToken, Config: hcfg, Log: log, Location: loc})

	port := ln.Addr().(*net.TCPAddr).Port
	portText := strconv.Itoa(port)
	sessions := mid.New()

	render, err := page.New(log, sessions, version)
	if err != nil {
		ln.Close()
		return nil, err
	}

	handler, err := muxer.New(muxer.Config{
		Log:      log,
		Version:  version,
		Port:     func() string { return portText },
		Sessions: sessions,
		Render:   render,
		Location: loc,
		House:    home,
	})
	if err != nil {
		ln.Close()
		return nil, err
	}

	ctx, stop := context.WithCancel(context.Background())
	c := &core{port: port, sessions: sessions, stop: stop, done: make(chan struct{}),
		alerts: alertbus.New(home, taskbus.New(home, nil, loc), nil)}

	// Connected for as long as the core runs; Stop ends it with the rest.
	go home.Run(ctx)

	go func() {
		defer close(c.done)

		// A listener that fails is logged by Serve; the shell finds out
		// through Healthy, which is the question it asks anyway.
		web.Serve(ctx, log, grace, ln, handler)
	}()

	// Whether Home Assistant is configured, never what with: the address is
	// house data and the token a credential.
	log.Info("core started", "version", version, "port", port, "zone", loc.String(),
		"home_assistant", o.HassURL != "" && o.HassToken != "", "house", o.House != "")
	running = c

	return &Session{port: port, token: sessions.Mint()}, nil
}

// Stop stops the core, waiting for requests in flight. Stopping a core that
// is not running does nothing.
func Stop() {
	mu.Lock()
	c := running
	running = nil
	mu.Unlock()

	if c != nil {
		c.stop()
		<-c.done
	}
}

// Healthy reports whether the core is running and answers /healthz, the way
// the shell judges a version after it updates (docs/12). It asks over HTTP,
// as anything else would, rather than looking at the core's own state: a
// server that thinks it is running but doesn't answer is not healthy.
func Healthy() bool {
	mu.Lock()
	c := running
	mu.Unlock()

	if c == nil {
		return false
	}

	return healthz(c.port) == nil
}

// Urgent is when the newest Urgent alert began, in milliseconds since 1970,
// or 0 when none is on: what the shell asks to wake the screen at any hour
// and chime once in the day (docs/09). It grows when another begins, so
// the shell chimes for each new one and never again for the same.
//
// A number rather than a yes or no for that reason, and asked of the core
// rather than told by the page: the page may not be showing (the screen
// off at night is exactly when it matters), the core always runs.
func Urgent() int64 {
	mu.Lock()
	c := running
	mu.Unlock()

	if c == nil {
		return 0
	}

	var newest int64
	for _, a := range c.alerts.Urgent() {
		newest = max(newest, a.Since.UnixMilli(), 1)
	}
	return newest
}

func healthz(port int) error {
	client := http.Client{Timeout: 2 * time.Second}

	resp, err := client.Get("http://127.0.0.1:" + strconv.Itoa(port) + "/healthz")
	if err != nil {
		return err
	}
	resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return errors.New(resp.Status)
	}

	return nil
}
