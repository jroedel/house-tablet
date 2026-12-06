// Command update-e2e is the updater's test, in an Android emulator
// (docs/13-releases-and-ci.md, "The update test, in an emulator"): the most
// important gate there is, because a broken updater can't be fixed by a
// release.
//
// It plays GitHub. A small server on this machine answers
// /repos/jroedel/house-tablet/releases/latest and serves the files, and
// `adb reverse` makes it 127.0.0.1:{port} on the emulator, the one address
// the app may reach over plain HTTP (android/.../network_security.xml). The
// app is pointed at it through its configuration, over adb (docs/11), so the
// APKs under test are exactly the ones built, with nothing in them for the
// test. That is safe on the wall too: the address is not what protects the
// tablet, the signing key is (docs/12).
//
// On a fresh emulator with no Device Owner, it installs -old, makes it Device
// Owner, and then checks that the app:
//
//   - refuses a draft, a lower version, an APK whose hash is not the one in
//     SHA256SUMS, and an APK signed by another key, each with its reason;
//   - and then takes the good release with no tap: the new version installed,
//     started again by itself, back in lock task, its core healthy.
//
// With -first and no -old, the first release's gate (docs/13): there is no
// release before it to update from, so it installs -new as Device Owner and
// checks only that it starts, in lock task, its core healthy.
//
// make update-e2e builds the APKs, starts the emulator and runs this.
package main

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

const pkg = "io.github.jroedel.housetablet"

func main() {
	var c config
	flag.StringVar(&c.adb, "adb", "adb", "the adb to use")
	flag.StringVar(&c.serial, "serial", "", "the emulator, as adb names it (emulator-5554)")
	flag.StringVar(&c.old, "old", "", "the APK installed first")
	flag.StringVar(&c.oldTag, "old-tag", "v0.0.1", "its version")
	flag.StringVar(&c.new, "new", "", "the APK it should update to")
	flag.StringVar(&c.newTag, "new-tag", "v0.0.2", "its version")
	flag.StringVar(&c.wrongKey, "wrong-key", "", "-new, signed with another key")
	flag.IntVar(&c.port, "port", 8787, "the port the fake GitHub listens on, here and on the emulator")
	flag.BoolVar(&c.first, "first", false, "the first release: install -new and check it starts; no update")
	flag.Parse()

	if err := run(c); err != nil {
		fmt.Fprintln(os.Stderr, "update-e2e: FAIL:", err)
		os.Exit(1)
	}

	fmt.Println("update-e2e: PASS")
}

type config struct {
	adb, serial string
	old, oldTag string
	new, newTag string
	wrongKey    string
	port        int
	first       bool
}

func run(c config) error {
	if c.first {
		if c.serial == "" || c.new == "" {
			return errors.New("-first needs -serial and -new")
		}

		return startsHealthy(device{adb: c.adb, serial: c.serial}, c.new, c.newTag)
	}

	if c.serial == "" || c.old == "" || c.new == "" || c.wrongKey == "" {
		return errors.New("-serial, -old, -new and -wrong-key are all needed")
	}

	newAPK, err := os.ReadFile(c.new)
	if err != nil {
		return err
	}
	wrongAPK, err := os.ReadFile(c.wrongKey)
	if err != nil {
		return err
	}

	d := device{adb: c.adb, serial: c.serial}

	abi, err := d.shell("getprop", "ro.product.cpu.abi")
	if err != nil {
		return err
	}
	apkName := "house-tablet-" + c.newTag + "-" + strings.TrimSpace(abi) + ".apk"

	// --- the fake GitHub -------------------------------------------------

	gh := &github{files: map[string][]byte{}}
	ln, err := net.Listen("tcp", "127.0.0.1:"+strconv.Itoa(c.port))
	if err != nil {
		return err
	}
	srv := &http.Server{Handler: gh, ReadHeaderTimeout: 5 * time.Second}
	go srv.Serve(ln)
	defer srv.Shutdown(context.Background())

	// --- the old version, as Device Owner ----------------------------------

	if err := startsHealthy(d, c.old, c.oldTag); err != nil {
		return err
	}

	if _, err := d.run("reverse", fmt.Sprintf("tcp:%d", c.port), fmt.Sprintf("tcp:%d", c.port)); err != nil {
		return err
	}
	defer d.run("reverse", "--remove", fmt.Sprintf("tcp:%d", c.port))

	if err := d.configure(map[string]string{"update_api": fmt.Sprintf("http://127.0.0.1:%d", c.port)}); err != nil {
		return err
	}

	// --- what it must refuse ------------------------------------------------

	sum := func(b []byte) string { s := sha256.Sum256(b); return hex.EncodeToString(s[:]) }

	refusals := []struct {
		name   string
		rel    release
		reason string
	}{
		{"a draft", release{Tag: c.newTag, Draft: true, APK: apkName, Body: newAPK, Sum: sum(newAPK)}, "is a draft or a pre-release"},
		{"a lower version", release{Tag: "v0.0.0", APK: "house-tablet-v0.0.0-x.apk", Body: newAPK, Sum: sum(newAPK)}, "is not newer than"},
		{"a wrong hash", release{Tag: c.newTag, APK: apkName, Body: newAPK, Sum: strings.Repeat("0", 64)}, "does not match SHA256SUMS"},
		{"another key", release{Tag: c.newTag, APK: apkName, Body: wrongAPK, Sum: sum(wrongAPK)}, "is signed by another key"},
	}

	for _, r := range refusals {
		step("refuses %s", r.name)
		gh.set(r.rel)
		d.run("logcat", "-c")

		if err := d.check(); err != nil {
			return err
		}
		if err := d.waitLog("HouseUpdater", `refused: .*`+regexp.QuoteMeta(r.reason), time.Minute); err != nil {
			return fmt.Errorf("%s: %w", r.name, err)
		}
		if v, _ := d.versionName(); v != c.oldTag {
			return fmt.Errorf("%s: the app is now %s", r.name, v)
		}
	}

	// --- and what it must take ------------------------------------------------

	step("updates itself to %s, with no tap", c.newTag)
	gh.set(release{Tag: c.newTag, APK: apkName, Body: newAPK, Sum: sum(newAPK)})
	d.run("logcat", "-c")

	if err := d.check(); err != nil {
		return err
	}
	if err := waitFor(3*time.Minute, func() bool { v, _ := d.versionName(); return v == c.newTag }); err != nil {
		return fmt.Errorf("never became %s: %w\n%s", c.newTag, err, d.logs("HouseUpdater"))
	}
	if err := d.waitLog("HouseUpdater", `updated to `+regexp.QuoteMeta(c.newTag)+`; the core is healthy`, time.Minute); err != nil {
		return fmt.Errorf("%s did not report a healthy core: %w", c.newTag, err)
	}
	if err := d.waitLockTask(time.Minute); err != nil {
		return fmt.Errorf("after the update: %w", err)
	}

	return nil
}

// startsHealthy installs apk as Device Owner, starts it, and checks its core
// started at tag, answered its health check, and the tablet is in lock task.
func startsHealthy(d device, apk, tag string) error {
	step("installing %s as Device Owner", tag)
	if _, err := d.run("install", apk); err != nil {
		return err
	}
	if out, err := d.shell("dpm", "set-device-owner", pkg+"/.Admin"); err != nil || !strings.Contains(out, "Success") {
		return fmt.Errorf("set-device-owner: %v: %s", err, out)
	}

	// Not cleared first: on a freshly booted emulator the boot broadcast may
	// already have started the app (android/.../Restart.kt), and then this
	// start finds it running and its core's line is already in the log.
	if _, err := d.shell("am", "start", "-n", pkg+"/.MainActivity"); err != nil {
		return err
	}
	if err := d.waitLog("GoLog", `core started"? version=`+regexp.QuoteMeta(tag), time.Minute); err != nil {
		return fmt.Errorf("%s did not start its core: %w", tag, err)
	}
	if err := d.waitLog("GoLog", `path=/healthz status=200`, time.Minute); err != nil {
		return fmt.Errorf("%s's core is not healthy: %w", tag, err)
	}

	return d.waitLockTask(time.Minute)
}

func step(format string, args ...any) {
	fmt.Printf("update-e2e: "+format+"\n", args...)
}

// --- the fake GitHub ------------------------------------------------------------

// release is what the fake GitHub answers as the latest: one APK, and a
// SHA256SUMS naming it with Sum (right or wrong, as the case wants).
type release struct {
	Tag   string
	Draft bool
	APK   string
	Body  []byte
	Sum   string
}

type github struct {
	mu    sync.Mutex
	rel   release
	files map[string][]byte
}

func (g *github) set(r release) {
	g.mu.Lock()
	defer g.mu.Unlock()

	g.rel = r
	g.files = map[string][]byte{
		r.APK:        r.Body,
		"SHA256SUMS": []byte(r.Sum + "  " + r.APK + "\n"),
	}
}

func (g *github) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	g.mu.Lock()
	defer g.mu.Unlock()

	switch {
	case r.URL.Path == "/repos/jroedel/house-tablet/releases/latest":
		if g.rel.Tag == "" {
			http.NotFound(w, r)
			return
		}

		type asset struct {
			Name string `json:"name"`
			URL  string `json:"browser_download_url"`
		}
		var assets []asset
		for name := range g.files {
			assets = append(assets, asset{name, "http://" + r.Host + "/files/" + name})
		}

		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("ETag", `"`+g.rel.Tag+strconv.FormatBool(g.rel.Draft)+g.rel.Sum[:8]+`"`)
		json.NewEncoder(w).Encode(map[string]any{
			"tag_name":   g.rel.Tag,
			"draft":      g.rel.Draft,
			"prerelease": false,
			"assets":     assets,
		})

	case strings.HasPrefix(r.URL.Path, "/files/"):
		b, ok := g.files[strings.TrimPrefix(r.URL.Path, "/files/")]
		if !ok {
			http.NotFound(w, r)
			return
		}
		w.Write(b)

	default:
		http.NotFound(w, r)
	}
}

// --- the emulator, through adb ----------------------------------------------------

type device struct{ adb, serial string }

func (d device) run(args ...string) (string, error) {
	var out bytes.Buffer
	cmd := exec.Command(d.adb, append([]string{"-s", d.serial}, args...)...)
	cmd.Stdout, cmd.Stderr = &out, &out

	err := cmd.Run()
	if err != nil {
		return out.String(), fmt.Errorf("adb %s: %w: %s", strings.Join(args, " "), err, out.String())
	}

	return out.String(), nil
}

func (d device) shell(args ...string) (string, error) {
	return d.run(append([]string{"shell"}, args...)...)
}

// configure sends settings the way a person provisioning the tablet does.
func (d device) configure(settings map[string]string) error {
	args := []string{"am", "broadcast", "-a", pkg + ".CONFIG", "-n", pkg + `/.Config\$Receiver`}
	for k, v := range settings {
		args = append(args, "--es", k, v)
	}

	_, err := d.shell(args...)
	return err
}

// check asks the updater to look now rather than within five minutes.
func (d device) check() error {
	_, err := d.shell("am", "broadcast", "-a", pkg+".CONFIG", "-n", pkg+`/.Config\$Receiver`, "--ez", "check", "true")
	return err
}

func (d device) logs(tag string) string {
	out, _ := d.run("logcat", "-d", "-s", tag)
	return out
}

func (d device) waitLog(tag, pattern string, limit time.Duration) error {
	re := regexp.MustCompile(pattern)

	if err := waitFor(limit, func() bool { return re.MatchString(d.logs(tag)) }); err != nil {
		return fmt.Errorf("no %q in the log: %w\n%s", pattern, err, d.logs(tag))
	}

	return nil
}

func (d device) versionName() (string, error) {
	out, err := d.shell("dumpsys", "package", pkg)
	if err != nil {
		return "", err
	}

	m := regexp.MustCompile(`versionName=(\S+)`).FindStringSubmatch(out)
	if m == nil {
		return "", errors.New("no versionName")
	}

	return m[1], nil
}

func (d device) waitLockTask(limit time.Duration) error {
	return waitFor(limit, func() bool {
		out, _ := d.shell("dumpsys", "activity", "activities")
		return strings.Contains(out, "mLockTaskModeState=LOCKED")
	})
}

func waitFor(limit time.Duration, ok func() bool) error {
	deadline := time.Now().Add(limit)
	for time.Now().Before(deadline) {
		if ok() {
			return nil
		}
		time.Sleep(2 * time.Second)
	}

	return fmt.Errorf("not within %s", limit)
}
