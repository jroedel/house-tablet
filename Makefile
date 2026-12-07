# The commands CLAUDE.md and the skills refer to. Copied from reconcile-checks'
# Makefile (which took them from drop-in forms), less the desktop builds, plus
# the Android side: the Go core bound into an .aar for the Kotlin shell.
#
# Anything added here gets a "## " comment on its target line, which is what
# "make help" reads.

GO                   := go
TOOLS_DIR            := $(shell $(GO) env GOPATH)/bin
GOPLS_VERSION        ?= 0.23.0
STATICCHECK_VERSION  ?= 2026.1

# The Android toolchain (docs/02-architecture.md, "The build"). Defaults are
# where the development machine keeps them; CI sets its own. The NDK is pinned
# to the release the build was proven with, because gomobile has broken on a
# new NDK before and an unpinned one would be a build that changes by itself.
#
# ANDROID_NDK_HOME is set here, not defaulted: GitHub's runners export one of
# their own, and CI's first run built with it instead of this pin, without a
# word, until lint found its library aligned differently.
NDK_VERSION          ?= 29.0.14206865
ANDROID_API          ?= 33
ANDROID_HOME         ?= $(HOME)/Android/Sdk
ANDROID_NDK_HOME     := $(ANDROID_HOME)/ndk/$(NDK_VERSION)
JAVA_HOME            ?= /usr/lib/jvm/java-21-openjdk-amd64
export ANDROID_HOME ANDROID_NDK_HOME JAVA_HOME

# The Java package the core's bound classes are generated under: the app's own
# id (android/), so that nothing about the house is in it and it never needs
# to change. Changing an Android app's id makes it a different app, which on
# the wall means provisioning again (docs/04).
JAVA_PKG             := io.github.jroedel.housetablet.core
AAR                  := build/core.aar

.PHONY: help
help: ## List every target
	@awk 'BEGIN {FS = ":.*?## "} /^[a-zA-Z0-9_-]+:.*?## / \
		{ printf "  \033[36m%-22s\033[0m %s\n", $$1, $$2 }' $(MAKEFILE_LIST)

# ---------------------------------------------------------------------------
# Keeping up with GitHub, as Scanner's. main moves only by a merged pull
# request (CLAUDE.md, section 6), so this checkout's main is never ahead of
# GitHub's: bringing it up to date is always a fast-forward, and anything
# else means something was committed here that shouldn't have been, which is
# said rather than merged.

.PHONY: sync
sync: ## Bring this checkout to GitHub's main: fetch, switch to main, fast-forward, drop merged branches
	@# Refused with changes not committed: switching branches would carry
	@# them along, onto main, which is the one branch nothing is written on.
	@git diff --quiet && git diff --cached --quiet || { \
		echo "sync: there are changes here not yet committed; commit them on their branch, or stash them, first" >&2; \
		exit 1; \
	}
	@git fetch --prune --quiet origin
	@git switch --quiet main
	@# Asked before the merge, not left to it: a main only ahead of GitHub's
	@# is a fast-forward of nothing, which --ff-only reports as success.
	@if [ -n "$$(git rev-list -1 origin/main..main)" ]; then \
		echo "sync: this main has commits GitHub's doesn't; nothing was changed" >&2; \
		echo "      (git log origin/main..main shows them: they belong on a branch, in a pull request)" >&2; \
		exit 1; \
	fi
	@git merge --ff-only --quiet origin/main
	@# A branch whose pull request was merged, and which GitHub then deleted,
	@# is "gone" upstream. git branch -d removes it only if main has every
	@# commit it has, so a branch with work never pushed is kept, and said so.
	@# That needs GitHub's "Automatically delete head branches" on: without
	@# it no branch is ever gone, and none is removed here.
	@for b in $$(git for-each-ref --format='%(refname:short) %(upstream:track)' refs/heads | awk '$$2 == "[gone]" { print $$1 }'); do \
		if git branch -d --quiet "$$b" 2>/dev/null; then \
			echo "sync: removed $$b: merged, and deleted on GitHub"; \
		else \
			echo "sync: kept $$b: deleted on GitHub, but it has commits main doesn't"; \
		fi; \
	done
	@echo "sync: main is at $$(git log --oneline -1)"

# ---------------------------------------------------------------------------
# Navigation. Both of these are gopls, which answers from the same type
# information the compiler uses -- so it knows which "New" is a method on which
# type, and it brings the doc comment with it. grep is still right for a
# setting name, an entity id or a string in a template; this is for the
# declaration of a Go identifier, which is the thing gopls is exact about.

.PHONY: sym
sym: ## Where is a Go symbol, and what is its declaration? (make sym NAME=Sessions.Mint)
	@scripts/sym "$(NAME)"

.PHONY: outline
outline: ## Every symbol in one file, with line numbers (make outline FILE=path/to/x.go)
	@if [ -z "$(FILE)" ]; then echo "usage: make outline FILE=path/to/file.go" >&2; exit 2; fi
	@command -v gopls >/dev/null || { echo "gopls is not installed. Run: make dev-tools" >&2; exit 1; }
	@# Rewritten into "file:line:col  name  kind", because gopls prints the
	@# position last and without the file -- and a position that is not a
	@# whole address is one somebody has to assemble by hand every time.
	@gopls symbols "$(FILE)" | awk -v f="$(FILE)" ' \
		{ \
			where = $$NF; sub(/-.*/, "", where); \
			$$NF = ""; sub(/ +$$/, "", $$0); \
			printf "%-52s %s\n", f ":" where, $$0 \
		} \
	'

.PHONY: dev-tools
dev-tools: ## Install the Go tooling this Makefile navigates and checks with (gopls, staticcheck)
	@# Pinned, so that two machines get the same answers.
	@GOBIN=$(TOOLS_DIR) $(GO) install golang.org/x/tools/gopls@v$(GOPLS_VERSION)
	@echo "installed $(TOOLS_DIR)/gopls ($$($(TOOLS_DIR)/gopls version | head -1))"
	@GOBIN=$(TOOLS_DIR) $(GO) install honnef.co/go/tools/cmd/staticcheck@$(STATICCHECK_VERSION)
	@echo "installed $(TOOLS_DIR)/staticcheck ($$($(TOOLS_DIR)/staticcheck -version))"
	@command -v gopls >/dev/null || echo "NOTE: $(TOOLS_DIR) is not on your PATH"

# ---------------------------------------------------------------------------
# The loop after touching Go, which is ardanlabs/kronk's and is followed here:
# format, vet, staticcheck, build, test -- every time, on the package that
# changed, fixing the code rather than suppressing the diagnostic.
#
# One package rather than the whole module. The module is new and clean, so
# the bound costs nothing today -- and the habit is in place before it is
# needed, which is the only time it can be adopted cheaply.

# The Go release go.mod names, exactly. CI installs it (setup-go reads
# go.mod), so the checks that care run under it here too: a newer local
# toolchain has its own standard-library advisories and its own export data,
# and a check that is red in one place and green in the other, for a reason
# neither reports, is the worst shape for a check to fail in.
GO_MOD_RELEASE       := go$(shell awk '/^go /{print $$2}' go.mod)

.PHONY: go-check
go-check: ## Format, vet, staticcheck, build and test one package (make go-check PKG=./app/sdk/mid)
	@if [ -z "$(PKG)" ]; then \
		echo "usage: make go-check PKG=./app/sdk/mid" >&2; \
		echo "       the package you changed, not ./... -- see the comment above this target" >&2; \
		exit 2; \
	fi
	@gofmt -s -w $(PKG)
	@$(GO) vet $(PKG)/...
	@# Under go.mod's Go release: staticcheck reads the compiler's export data,
	@# and a local toolchain newer than the one staticcheck was built for is
	@# one it can't read.
	@if command -v staticcheck >/dev/null; then \
		GOTOOLCHAIN=$(GO_MOD_RELEASE) staticcheck $(PKG)/...; \
	else \
		echo "staticcheck is not installed; run: make dev-tools"; exit 1; \
	fi
	@$(GO) build ./...
	@GO=$(GO) scripts/go-test -race $(PKG)/...

.PHONY: vet
vet: ## go vet the whole module, for this machine and for the tablet
	$(GO) vet ./...
	@# The core runs on Android; a file that only builds there is vetted there.
	GOOS=android GOARCH=arm64 $(GO) vet ./...

.PHONY: fmt
fmt: ## Format all Go sources in place
	$(GO) fmt ./...

.PHONY: fmt-check
fmt-check: ## Fail, naming the files, if anything is not gofmt-clean
	@out=$$(gofmt -s -l .); \
	if [ -n "$$out" ]; then echo "not gofmt-clean:"; echo "$$out"; exit 1; fi

.PHONY: tidy-check
tidy-check: ## Fail if go.mod or go.sum is not tidy
	@cp go.mod go.mod.orig; cp go.sum go.sum.orig; \
	$(GO) mod tidy; \
	ok=1; cmp -s go.mod go.mod.orig && cmp -s go.sum go.sum.orig || ok=0; \
	mv go.mod.orig go.mod; mv go.sum.orig go.sum; \
	[ $$ok = 1 ] || { echo "go.mod or go.sum is not tidy; run: go mod tidy" >&2; exit 1; }

.PHONY: lint
lint: vet fmt-check ## vet (here and for Android) + gofmt check

.PHONY: vuln-check
vuln-check: ## Check dependencies against the Go vulnerability database, under go.mod's Go release (needs network)
	GOTOOLCHAIN=$(GO_MOD_RELEASE) $(GO) tool govulncheck ./...

.PHONY: test-unit
test-unit: ## Run unit tests, with the race detector
	@# The passing packages are counted rather than listed, by scripts/go-test.
	@GO=$(GO) scripts/go-test -race ./...

.PHONY: test-js
test-js: ## The pages' scripts' unit tests, under Node's own test runner. No browser
	node --test 'app/**/*_test.mjs'

.PHONY: test
test: test-unit lint test-js ## Full local check: unit tests + lint + the scripts' tests

# ---------------------------------------------------------------------------
# Running and building.

.PHONY: run
run: ## Run the Go core on this machine and print the address to open (make run; Ctrl-C to stop)
	$(GO) run ./cmd/house-tablet-dev

# The library is linked for 16 KB memory pages (-z max-page-size): Android 15
# and later run on devices that use them, and a library aligned only for 4 KB
# won't load there. The tablet's Android 13 uses 4 KB, which 16 KB alignment
# also suits, so this costs nothing on the wall and keeps the build from
# depending on whichever default an NDK release ships with.
#
# Both processors, unless a target names one: the update test binds and
# builds x86_64 alone, the emulator's, which halves the work before it.
AAR_TARGETS ?= android/arm64,android/amd64

# gomobile and gobind are tool lines in go.mod, so the version that binds the
# core is the one the repository names, here and in CI alike. gomobile looks
# for gobind on PATH, so both are built into bin/ and bin/ goes first.
bin/gomobile bin/gobind: go.mod go.sum
	@mkdir -p bin
	$(GO) build -o bin/ golang.org/x/mobile/cmd/gomobile golang.org/x/mobile/cmd/gobind

.PHONY: aar
aar: bin/gomobile bin/gobind ## Bind the Go core (mobile/) into build/core.aar, for the tablet (arm64) and the emulator (x86_64)
	@mkdir -p build
	PATH="$(CURDIR)/bin:$$PATH" bin/gomobile bind \
		-target=$(AAR_TARGETS) -androidapi $(ANDROID_API) \
		-ldflags="-s -w -extldflags=-Wl,-z,max-page-size=16384" \
		-javapkg $(JAVA_PKG) -o $(AAR) ./mobile
	@ls -l $(AAR)

# The app: the Kotlin shell around the core (android/). A debug build, signed
# with the debug key Android's build makes for itself on this machine: never
# the release key (CLAUDE.md, section 6), and never one that could update the
# tablet. One APK per kind of processor, in android/app/build/outputs/apk/debug/.
.PHONY: apk
apk: aar ## The app, as debug APKs for arm64 (the tablet) and x86_64 (the emulator)
	cd android && ./gradlew --quiet assembleDebug
	@ls -l android/app/build/outputs/apk/debug/*.apk

.PHONY: android-lint
android-lint: aar ## Android's lint on the shell; a warning fails it
	cd android && ./gradlew --quiet lintDebug

# ---------------------------------------------------------------------------
# The house's configuration onto a device (docs/11): Home Assistant's
# address, the tablet's token and the way out's PIN from sexton (fd 3 and 4),
# and the house setting from a file kept in ../shrine-network, never here.
# Run against the tablet only with Jeff's yes, each time (CLAUDE.md, "Who
# does what"). `tablet-pin` puts the PIN alone, before anything else, so the
# way out can be tried first. SCREEN_ON= and SCREEN_OFF= (HH:MM) go with
# either; unset, the tablet keeps 09:00 and 20:00.
#
#   make tablet-config SERIAL=<adb serial> HA_URL=http://192.0.2.10:8123 HOUSE=../shrine-network/<file>.json
#   make tablet-pin SERIAL=<adb serial>
#
# sexton stops a command after 30 seconds unless told otherwise; the script
# waits up to a minute for the tablet's answer, hence the timeout.

screen_hours = $(if $(SCREEN_ON),--screen-on "$(SCREEN_ON)") $(if $(SCREEN_OFF),--screen-off "$(SCREEN_OFF)")

.PHONY: tablet-config
tablet-config: ## Put Home Assistant, the house and the PIN on a device, from sexton (SERIAL= HA_URL= HOUSE=)
	@test -n "$(SERIAL)" -a -n "$(HA_URL)" -a -n "$(HOUSE)" || { echo "make tablet-config SERIAL=<adb serial> HA_URL=<address> HOUSE=<file>"; exit 2; }
	sexton secret run HOMEASSISTANT_TABLET_TOKEN HOUSE_TABLET_KIOSK_PIN --site ../shrine-network \
		--reason "the kitchen tablet's configuration (make tablet-config)" --timeout 2m -- \
		scripts/tablet-config --serial "$(SERIAL)" --ha-url "$(HA_URL)" --house "$(HOUSE)" \
		--token /dev/fd/3 --pin /dev/fd/4 $(screen_hours)

.PHONY: tablet-pin
tablet-pin: ## Put the way out's PIN alone on a device, from sexton (SERIAL=)
	@test -n "$(SERIAL)" || { echo "make tablet-pin SERIAL=<adb serial>"; exit 2; }
	sexton secret run HOUSE_TABLET_KIOSK_PIN --site ../shrine-network \
		--reason "the kitchen tablet's way-out PIN (make tablet-pin)" --timeout 2m -- \
		scripts/tablet-config --serial "$(SERIAL)" --pin /dev/fd/3 $(screen_hours)

# The tablet onto a Wi-Fi network (docs/03): the app joins it as Device
# Owner, the password from sexton on fd 3 (PSK_KEY= names the key, which
# Jeff puts there). Against the tablet only with Jeff's yes, each time.
#
#   make tablet-wifi SERIAL=<adb serial> SSID=<name> PSK_KEY=<sexton key>

.PHONY: tablet-wifi
tablet-wifi: ## Join a device to a Wi-Fi network, the password from sexton (SERIAL= SSID= PSK_KEY=)
	@test -n "$(SERIAL)" -a -n "$(SSID)" -a -n "$(PSK_KEY)" || { echo "make tablet-wifi SERIAL=<adb serial> SSID=<name> PSK_KEY=<sexton key>"; exit 2; }
	sexton secret run "$(PSK_KEY)" --site ../shrine-network \
		--reason "the kitchen tablet onto the $(SSID) Wi-Fi (make tablet-wifi)" --timeout 2m -- \
		scripts/tablet-wifi --serial "$(SERIAL)" --ssid "$(SSID)" /dev/fd/3

# ---------------------------------------------------------------------------
# The updater's test (docs/13, "The update test, in an emulator"): the app at
# E2E_OLD installed as Device Owner, refusing four wrong releases and then
# updating itself to E2E_NEW with no tap. Two debug builds with those
# versions, and the new one signed again with a throwaway key for the "another
# key" case: made with openssl, never keytool, and nothing to do with the
# release key (CLAUDE.md, section 6).
#
# It launches a wiped emulator first, builds while the emulator boots, and
# stops it after, pass or fail. E2E_SERIAL names an emulator already running
# instead, which is then left alone.

BUILD_TOOLS          ?= $(ANDROID_HOME)/build-tools/36.0.0
E2E_OLD              ?= v0.0.1
E2E_NEW              ?= v0.0.2
E2E_SERIAL           ?=
E2E                  := build/e2e
APK_X86              := android/app/build/outputs/apk/debug/app-x86_64-debug.apk

.PHONY: update-e2e e2e-apks
update-e2e: ## The updater's test in an Android emulator (needs KVM; about two minutes)
	@mkdir -p $(E2E)
	@if [ -n "$(E2E_SERIAL)" ]; then \
		$(MAKE) --no-print-directory $(E2E_APKS) && $(MAKE) --no-print-directory e2e-run SERIAL=$(E2E_SERIAL); \
	else \
		scripts/emulator launch || exit 1; \
		$(MAKE) --no-print-directory $(E2E_APKS) && \
		serial=$$(scripts/emulator await) && \
		$(MAKE) --no-print-directory e2e-run SERIAL=$$serial; \
		status=$$?; scripts/emulator stop; exit $$status; \
	fi

# How update-e2e gets its APKs: built there and then, or, with
# E2E_APKS=e2e-apks-wait, from a build e2e-apks-start began earlier.
E2E_APKS             ?= e2e-apks

# The three APKs the test installs: old, new, and new signed with another
# key. The emulator's processor only: the core bound for x86_64 alone, and
# the x86_64 APK alone.
e2e-apks:
	@mkdir -p $(E2E)
	$(MAKE) --no-print-directory aar AAR_TARGETS=android/amd64
	cd android && ./gradlew --quiet assembleDebug -Pabis=x86_64 -PappVersion=$(E2E_OLD)
	cp $(APK_X86) $(E2E)/old.apk
	cd android && ./gradlew --quiet assembleDebug -Pabis=x86_64 -PappVersion=$(E2E_NEW)
	cp $(APK_X86) $(E2E)/new.apk
	@[ -f $(E2E)/throwaway.pk8 ] || { \
		openssl req -x509 -newkey rsa:2048 -nodes -days 3650 -subj "/CN=house-tablet update-e2e (throwaway)" \
			-keyout $(E2E)/throwaway.pem -out $(E2E)/throwaway.crt 2>/dev/null && \
		openssl pkcs8 -topk8 -nocrypt -in $(E2E)/throwaway.pem -outform DER -out $(E2E)/throwaway.pk8; }
	$(BUILD_TOOLS)/apksigner sign --key $(E2E)/throwaway.pk8 --cert $(E2E)/throwaway.crt \
		--out $(E2E)/wrong-key.apk $(E2E)/new.apk

# CI starts the APKs before it restores the emulator's image from its cache,
# so the build (about a minute) and the restore (half a minute to a minute)
# overlap instead of following each other; the step that runs the test then
# waits for the build with e2e-apks-wait. The build's output goes to a file
# and none of the step's own output is held open, so the step ends at once
# and the build goes on in the background. The status file is emptied at the
# start and holds the build's exit status at the end. A build that died
# without writing it fails the wait rather than hanging it.
.PHONY: e2e-apks-start e2e-apks-wait
e2e-apks-start:
	@mkdir -p $(E2E)
	@: > $(E2E)/apks.status
	@( $(MAKE) --no-print-directory e2e-apks > $(E2E)/apks.log 2>&1; echo $$? > $(E2E)/apks.status ) < /dev/null > /dev/null 2>&1 & \
		echo $$! > $(E2E)/apks.pid
	@echo "building the APKs in the background; the log will be $(E2E)/apks.log"

e2e-apks-wait:
	@while [ ! -s $(E2E)/apks.status ]; do \
		if ! kill -0 $$(cat $(E2E)/apks.pid) 2>/dev/null && [ ! -s $(E2E)/apks.status ]; then \
			cat $(E2E)/apks.log; echo "the APK build stopped without a status"; exit 1; \
		fi; \
		sleep 1; \
	done
	@cat $(E2E)/apks.log
	@exit $$(cat $(E2E)/apks.status)

.PHONY: e2e-run
e2e-run:
	$(GO) run ./scripts/update-e2e -adb $(ANDROID_HOME)/platform-tools/adb -serial "$(SERIAL)" \
		-old $(E2E)/old.apk -old-tag $(E2E_OLD) -new $(E2E)/new.apk -new-tag $(E2E_NEW) \
		-wrong-key $(E2E)/wrong-key.apk

# ---------------------------------------------------------------------------
# The release (docs/13): the release job's, on a merge to main.

.PHONY: release-apks
release-apks: aar ## The release's APKs and SHA256SUMS in dist/, signed from RELEASE_APK_KEY/CERT (the release job's; VERSION=vX.Y.Z)
	@case "$(VERSION)" in v[0-9]*.[0-9]*.[0-9]*) ;; *) echo "usage: make release-apks VERSION=vX.Y.Z" >&2; exit 2;; esac
	cd android && ./gradlew --quiet assembleRelease -PappVersion=$(VERSION)
	BUILD_TOOLS=$(BUILD_TOOLS) scripts/sign-release $(VERSION)

# ---------------------------------------------------------------- the release key
#
# These read secrets.env, which is not in the repository; it lives in the
# password vault. They are a person's, at a terminal: .claude/settings.json
# denies them to agents (CLAUDE.md, section 6). secrets.env.example says what
# goes in the file and in what order these are run.

.PHONY: release-keygen
release-keygen: ## Make the release key into secrets.env, and its certificate's SHA-256 into release-cert.sha256 (once)
	$(GO) run ./scripts/releasekey keygen

.PHONY: release-send-secret
release-send-secret: ## Send the key and certificate to the GitHub secrets RELEASE_APK_KEY and RELEASE_APK_CERT
	$(GO) run ./scripts/releasekey check
	$(GO) run ./scripts/releasekey secret key | gh secret set RELEASE_APK_KEY
	$(GO) run ./scripts/releasekey secret cert | gh secret set RELEASE_APK_CERT

.PHONY: release-status
release-status: ## Is the release key in place: secrets.env, release-cert.sha256 on main, the GitHub secrets?
	@$(GO) run ./scripts/releasekey check
	@git fetch -q origin main
	@if [ "$$(git show origin/main:release-cert.sha256 2>/dev/null)" = "$$($(GO) run ./scripts/releasekey fingerprint)" ]; then \
		echo "release-cert.sha256 on main matches."; \
	else echo "release-cert.sha256 is not on main yet, or differs: commit it by pull request."; fi
	@for s in RELEASE_APK_KEY RELEASE_APK_CERT; do \
		if gh secret list | grep -q "^$$s\b"; then echo "GitHub has the secret $$s."; \
		else echo "GitHub has no secret $$s: run make release-send-secret."; fi; \
	done
