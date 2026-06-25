// Package version holds build-time version information.
//
// Values are overridden at build time via -ldflags, e.g.
//
//	go build -ldflags "-X github.com/codecrafted007/baton/internal/version.Version=v0.1.0"
package version

// These are set via -ldflags at build time. The defaults below apply to
// plain `go build` and `go run` during development.
var (
	Version = "dev"
	Commit  = "none"
	Date    = "unknown"
)
