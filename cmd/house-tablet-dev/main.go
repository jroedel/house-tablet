// Command house-tablet-dev runs the Go core on a development machine, the
// same way the tablet's shell does (mobile.Start), and prints the address to
// open it at. It is for working on the screens without a tablet: open the
// address in a browser window sized 1072 x 640, the Tab M9's WebView.
//
//	make run
//
// Nothing here is in the app; the shell is the tablet's only way in.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"syscall"

	"github.com/jroedel/house-tablet/mobile"
)

func main() {
	zone := flag.String("tz", "", "the time zone to draw the clock in, e.g. America/Chicago (default: this machine's)")
	flag.Parse()

	if err := run(*zone); err != nil {
		fmt.Fprintln(os.Stderr, "house-tablet-dev:", err)
		os.Exit(1)
	}
}

func run(zone string) error {
	s, err := mobile.Start(&mobile.Options{Version: "dev", TimeZone: zone})
	if err != nil {
		return err
	}
	defer mobile.Stop()

	fmt.Printf("\nOpen this, once (the token is good once, for two minutes):\n\n  %s\n\n", s.OpenURL())

	ctx, cancel := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer cancel()
	<-ctx.Done()

	return nil
}
