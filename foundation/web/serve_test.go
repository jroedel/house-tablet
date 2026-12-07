package web_test

import (
	"context"
	"io"
	"log/slog"
	"net"
	"net/http"
	"testing"
	"time"

	"github.com/jroedel/house-tablet/foundation/web"
)

// A stream that waits on Closing ends when shutdown begins, so Serve
// returns well inside its grace; a slow ordinary request in flight is not
// cancelled by it and still finishes.
func TestShutdownEndsStreamsButNotRequests(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}

	started := make(chan struct{}, 2)
	mux := http.NewServeMux()
	mux.HandleFunc("GET /stream", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
		http.NewResponseController(w).Flush()
		started <- struct{}{}
		select {
		case <-web.Closing(r.Context()):
		case <-r.Context().Done():
		}
	})
	mux.HandleFunc("GET /slow", func(w http.ResponseWriter, r *http.Request) {
		started <- struct{}{}
		select {
		case <-time.After(300 * time.Millisecond):
			io.WriteString(w, "done")
		case <-r.Context().Done():
			w.WriteHeader(http.StatusServiceUnavailable)
		}
	})

	ctx, cancel := context.WithCancel(t.Context())
	served := make(chan error, 1)
	go func() {
		served <- web.Serve(ctx, slog.New(slog.DiscardHandler), 10*time.Second, ln, mux)
	}()

	base := "http://" + ln.Addr().String()
	stream, err := http.Get(base + "/stream")
	if err != nil {
		t.Fatal(err)
	}
	defer stream.Body.Close()

	slow := make(chan string, 1)
	go func() {
		resp, err := http.Get(base + "/slow")
		if err != nil {
			slow <- err.Error()
			return
		}
		defer resp.Body.Close()
		b, _ := io.ReadAll(resp.Body)
		slow <- string(b)
	}()

	<-started
	<-started
	begun := time.Now()
	cancel()

	select {
	case err := <-served:
		if err != nil {
			t.Errorf("Serve: %v", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Serve still waiting on the open stream")
	}
	if took := time.Since(begun); took > 2*time.Second {
		t.Errorf("shutdown took %v", took)
	}

	if got := <-slow; got != "done" {
		t.Errorf("the slow request got %q, want it to finish", got)
	}
}

// Outside Serve there is no closing signal, and Closing never receives.
func TestClosingOutsideServe(t *testing.T) {
	if ch := web.Closing(t.Context()); ch != nil {
		t.Errorf("Closing = %v, want nil", ch)
	}
}
