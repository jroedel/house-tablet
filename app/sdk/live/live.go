// Package live is /events: a stream of server-sent events that tells the
// page when the house has changed, so the screens change as Home Assistant
// does without the page polling (docs/05; .claude/skills/writing-go-web,
// "the server-sent events route sets its own write deadline per event").
//
// An event says only that something changed, never what: the page fetches
// itself again and takes the new screen (app.mjs). So the stream carries no
// house data, and a screen is drawn in one place, its template.
package live

import (
	"net/http"
	"time"

	"github.com/jroedel/house-tablet/foundation/web"
)

// Changes is what the stream follows: a channel that receives when
// anything changed, and a function to stop following (house.House.Changes).
type Changes func() (<-chan struct{}, func())

// heartbeat is how often an idle stream says it is alive: a comment line,
// so a connection a proxy or the WebView has given up on is found and
// redialled by the page's EventSource, rather than waiting silently.
const heartbeat = 25 * time.Second

// gap is the least time between two change events. A house's sensors
// report every few seconds; each change on its own would have the page
// fetch itself again that often, for a screen that changes far less. What
// arrives in between is gathered into the next event.
const gap = 2 * time.Second

// writeWait is the deadline for each write: the server's own WriteTimeout
// would end a stream that is meant to stay open.
const writeWait = 10 * time.Second

// Handler streams the changes until the page goes away or the server
// shuts down (web.Closing). The page's EventSource redials after a break,
// and after a restart the shell opens the new core anyway.
func Handler(changes Changes) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		rc := http.NewResponseController(w)

		h := w.Header()
		h.Set("Content-Type", "text/event-stream")
		h.Set("Cache-Control", "no-store")

		send := func(s string) bool {
			if err := rc.SetWriteDeadline(time.Now().Add(writeWait)); err != nil {
				return false
			}
			if _, err := w.Write([]byte(s)); err != nil {
				return false
			}
			return rc.Flush() == nil
		}

		closing := web.Closing(r.Context())

		ch, stop := changes()
		defer stop()

		// The page reconnects by itself after a break; three seconds is
		// soon enough for a kitchen and gentle on a core restarting.
		if !send("retry: 3000\n\n") {
			return
		}

		beat := time.NewTicker(heartbeat)
		defer beat.Stop()

		var last time.Time
		for {
			select {
			case <-ch:
				if wait := time.Until(last.Add(gap)); wait > 0 {
					t := time.NewTimer(wait)
					select {
					case <-t.C:
					case <-r.Context().Done():
						t.Stop()
						return
					case <-closing:
						t.Stop()
						return
					}
				}

				// Whatever came while waiting is in this one event.
				select {
				case <-ch:
				default:
				}

				last = time.Now()
				if !send("event: change\ndata: \n\n") {
					return
				}
			case <-beat.C:
				if !send(": still here\n\n") {
					return
				}
			case <-r.Context().Done():
				return
			case <-closing:
				return
			}
		}
	}
}
