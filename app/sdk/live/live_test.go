package live_test

import (
	"bufio"
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/jroedel/house-tablet/app/sdk/live"
)

func TestAChangeIsSent(t *testing.T) {
	ch := make(chan struct{}, 1)
	stopped := make(chan struct{})
	changes := func() (<-chan struct{}, func()) { return ch, func() { close(stopped) } }

	srv := httptest.NewServer(live.Handler(changes))
	defer srv.Close()

	ctx, cancel := context.WithCancel(t.Context())
	req, _ := http.NewRequestWithContext(ctx, "GET", srv.URL, nil)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if ct := resp.Header.Get("Content-Type"); ct != "text/event-stream" {
		t.Errorf("Content-Type %q", ct)
	}

	lines := bufio.NewScanner(resp.Body)
	ch <- struct{}{}

	found := make(chan bool, 1)
	go func() {
		for lines.Scan() {
			if strings.HasPrefix(lines.Text(), "event: change") {
				found <- true
				return
			}
		}
		found <- false
	}()

	select {
	case ok := <-found:
		if !ok {
			t.Fatal("the stream ended without a change event")
		}
	case <-time.After(5 * time.Second):
		t.Fatal("no change event")
	}

	cancel()
	select {
	case <-stopped:
	case <-time.After(5 * time.Second):
		t.Error("the stream didn't stop following the changes when the page went")
	}
}
