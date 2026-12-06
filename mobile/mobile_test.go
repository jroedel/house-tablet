package mobile_test

import (
	"io"
	"net/http"
	"net/http/cookiejar"
	"strings"
	"testing"
	"time"

	"github.com/jroedel/house-tablet/foundation/hass/hasstest"
	"github.com/jroedel/house-tablet/mobile"
)

// The core is one per process, so these tests share it and do not run in
// parallel: each starts it and stops it again.

// TestTheShellsPath does what the shell does: start, open the WebView at the
// launch address, and ask whether the core is healthy.
func TestTheShellsPath(t *testing.T) {
	s, err := mobile.Start(&mobile.Options{Version: "v0.0.0-test", TimeZone: "America/Chicago"})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(mobile.Stop)

	if !mobile.Healthy() {
		t.Fatal("not healthy after Start")
	}

	// A WebView: keeps cookies, follows redirects.
	jar, _ := cookiejar.New(nil)
	client := http.Client{Jar: jar}

	resp, err := client.Get(s.OpenURL())
	if err != nil {
		t.Fatal(err)
	}
	body, _ := io.ReadAll(resp.Body)
	resp.Body.Close()

	if resp.StatusCode != http.StatusOK || resp.Request.URL.String() != s.Origin()+"/" {
		t.Fatalf("opening: status %d at %s, want 200 at Home", resp.StatusCode, resp.Request.URL)
	}
	if !strings.Contains(string(body), "Not connected yet") {
		t.Errorf("Home is not what the WebView got:\n%s", body)
	}

	// Without the token's cookie, the same server refuses.
	resp, err = http.Get(s.Origin() + "/")
	if err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Errorf("without the session: status %d, want 401", resp.StatusCode)
	}
}

// TestStartTwice is the shell's activity recreated without the process
// restarting: the same core, a fresh token.
func TestStartTwice(t *testing.T) {
	a, err := mobile.Start(&mobile.Options{})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(mobile.Stop)

	b, err := mobile.Start(&mobile.Options{})
	if err != nil {
		t.Fatal(err)
	}

	if a.Port() != b.Port() {
		t.Errorf("a second Start moved the core from %d to %d", a.Port(), b.Port())
	}
	if a.OpenURL() == b.OpenURL() {
		t.Error("a second Start reused the launch token")
	}
}

func TestStop(t *testing.T) {
	s, err := mobile.Start(nil)
	if err != nil {
		t.Fatal(err)
	}

	mobile.Stop()

	if mobile.Healthy() {
		t.Error("healthy after Stop")
	}
	if _, err := http.Get(s.Origin() + "/healthz"); err == nil {
		t.Error("still answering after Stop")
	}

	mobile.Stop() // twice is nothing
}

func TestABadTimeZoneFailsToStart(t *testing.T) {
	if _, err := mobile.Start(&mobile.Options{TimeZone: "Kitchen/Wall"}); err == nil {
		mobile.Stop()
		t.Fatal("started with a time zone that doesn't exist")
	}
}

// TestConnectedToHomeAssistant is the shell's path with Home Assistant's
// address, a token and a house: the core connects by itself, and Home says
// so, with the water read.
func TestConnectedToHomeAssistant(t *testing.T) {
	fake := hasstest.New("tablet-token")
	defer fake.Close()
	fake.SetStatistics("sensor.example_water_meter", []map[string]any{
		{"start": float64(time.Now().Add(-2 * time.Hour).UnixMilli()), "change": 123.0},
	})

	s, err := mobile.Start(&mobile.Options{
		Version: "v0.0.0-test", TimeZone: "America/Chicago",
		HassURL: fake.URL, HassToken: "tablet-token",
		House: `{"water": {"meter": "sensor.example_water_meter"}}`,
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(mobile.Stop)

	jar, _ := cookiejar.New(nil)
	client := http.Client{Jar: jar}
	if resp, err := client.Get(s.OpenURL()); err != nil {
		t.Fatal(err)
	} else {
		resp.Body.Close()
	}

	deadline := time.Now().Add(5 * time.Second)
	for {
		resp, err := client.Get(s.Origin() + "/")
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(resp.Body)
		resp.Body.Close()

		if strings.Contains(string(body), "Connected") && strings.Contains(string(body), "123") {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("Home never said Connected with the water read:\n%s", body)
		}
		time.Sleep(50 * time.Millisecond)
	}
}
