// Package health answers /healthz: whether the core is up, and which version.
//
// The shell asks it after every update, through mobile.Healthy, to decide
// whether the new version came up (docs/12-install-and-update.md). Today the
// answer is only that the server answers; when the core holds things that can
// be wrong at start (the configuration, the connection to Home Assistant), it
// says here which of them would make the new version one to record as bad.
package health

import "net/http"

// Handler answers 200 with the version.
func Handler(version string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain; charset=utf-8")
		w.Write([]byte("ok " + version + "\n"))
	}
}
