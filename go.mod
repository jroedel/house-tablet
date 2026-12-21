module github.com/jroedel/house-tablet

// The Go release, to the patch, and on purpose (as reconcile-checks). CI
// installs exactly what this line says (setup-go reads go.mod), so `go 1.26`
// would build against the first 1.26 release and govulncheck would report
// every standard library advisory fixed since. go-version.yml raises it when
// a 1.26 patch release ships. One directive and no toolchain line:
// .claude/skills/writing-go.
go 1.26.12

tool (
	golang.org/x/mobile/cmd/gobind
	golang.org/x/mobile/cmd/gomobile
	golang.org/x/vuln/cmd/govulncheck
)

require github.com/coder/websocket v1.8.17

require (
	golang.org/x/mobile v0.0.0-20261202152028-1141fba19917 // indirect
	golang.org/x/mod v0.44.0 // indirect
	golang.org/x/sync v0.25.0 // indirect
	golang.org/x/sys v0.51.0 // indirect
	golang.org/x/telemetry v0.0.0-20261209163622-71384a4e5764 // indirect
	golang.org/x/tools v0.54.0 // indirect
	golang.org/x/vuln v1.11.0 // indirect
)
