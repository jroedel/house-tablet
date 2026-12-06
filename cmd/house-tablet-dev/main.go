// Command house-tablet-dev runs the Go core on a development machine, the
// same way the tablet's shell does (mobile.Start), and prints the address to
// open it at. It is for working on the screens without a tablet: open the
// address in a browser window sized 1072 x 640, the Tab M9's WebView.
//
//	make run                         # no Home Assistant: "Not connected yet"
//	go run ./cmd/house-tablet-dev -fake
//	                                 # a fake Home Assistant with an invented house
//	go run ./cmd/house-tablet-dev -fake -outage 20s
//	                                 # ...which goes away after 20 s: "Can't reach"
//	go run ./cmd/house-tablet-dev -ha-url http://192.0.2.10:8123 \
//	    -ha-token-file /dev/fd/3 -house-file house.json
//	                                 # a real one, read only
//
// With a real Home Assistant, the token comes from a file, never a flag
// (flags show in the process list): under sexton, /dev/fd/3. The house
// file is kept outside this repository (CLAUDE.md: nothing of the real
// house is committed).
//
// Nothing here is in the app; the shell is the tablet's only way in.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/jroedel/house-tablet/foundation/hass/hasstest"
	"github.com/jroedel/house-tablet/mobile"
)

func main() {
	zone := flag.String("tz", "", "the time zone to draw the clock in, e.g. America/Chicago (default: this machine's)")
	fake := flag.Bool("fake", false, "run against a fake Home Assistant with an invented house")
	outage := flag.Duration("outage", 0, "with -fake: stop the fake after this long, to see Home out of reach")
	urgent := flag.Duration("urgent", 0, "with -fake: an Urgent alert begins after this long, to see it over every screen")
	haURL := flag.String("ha-url", "", "a real Home Assistant's address")
	tokenFile := flag.String("ha-token-file", "", "the file to read its token from (under sexton: /dev/fd/3)")
	houseFile := flag.String("house-file", "", "the house setting's JSON, from a file outside this repository")
	flag.Parse()

	if err := run(*zone, *fake, *outage, *urgent, *haURL, *tokenFile, *houseFile); err != nil {
		fmt.Fprintln(os.Stderr, "house-tablet-dev:", err)
		os.Exit(1)
	}
}

func run(zone string, fake bool, outage, urgent time.Duration, haURL, tokenFile, houseFile string) error {
	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()

	o := mobile.Options{Version: "dev", TimeZone: zone}

	switch {
	case fake:
		loc := time.Local
		if zone != "" {
			l, err := time.LoadLocation(zone)
			if err != nil {
				return err
			}
			loc = l
		}

		f := hasstest.New(fakeToken)
		defer f.Close()
		exampleHouse(f, loc)
		o.HassURL, o.HassToken, o.House = f.URL, fakeToken, fakeHouse

		if urgent > 0 {
			time.AfterFunc(urgent, func() {
				fmt.Println("the fake's Urgent alert has begun")
				drainPan(f, "on")
			})
		}

		if outage > 0 {
			time.AfterFunc(outage, func() {
				fmt.Println("the fake Home Assistant has stopped")
				f.Close()
			})
		}

	case haURL != "":
		token, err := os.ReadFile(tokenFile)
		if err != nil {
			return fmt.Errorf("the token: %w", err)
		}
		o.HassURL, o.HassToken = haURL, strings.TrimSpace(string(token))

		if houseFile != "" {
			h, err := os.ReadFile(houseFile)
			if err != nil {
				return fmt.Errorf("the house: %w", err)
			}
			o.House = string(h)
		}
	}

	s, err := mobile.Start(&o)
	if err != nil {
		return err
	}
	defer mobile.Stop()

	fmt.Printf("\nOpen this, once (the token is good once, for two minutes):\n\n  %s\n\n", s.OpenURL())

	<-ctx.Done()
	return nil
}
