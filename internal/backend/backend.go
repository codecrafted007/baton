// Package backend integrates baton with locally-installed LLM CLIs. A backend
// knows one thing: how to send a prompt to a CLI subprocess and return its
// response. Backends do not own prompts (those live in roles), output parsing
// (left to the caller), or authentication (the CLI's own concern).
//
// Adding a backend is a small registration — see claude.go / codex.go.
package backend

import (
	"context"
	"time"
)

// Default timeouts for backend operations. ExecOptions.Timeout overrides the
// exec default per call.
const (
	defaultExecTimeout  = 5 * time.Minute
	availabilityTimeout = 2 * time.Second
)

// ExecOptions tunes a single backend invocation.
type ExecOptions struct {
	Timeout time.Duration // zero means defaultExecTimeout
	Model   string        // optional model override; empty means backend default
	Extra   []string      // extra args appended to the backend CLI invocation
}

// Backend is the integration point with one LLM CLI. Keep this interface small.
type Backend interface {
	// Name returns the canonical lowercase name, e.g. "claude", "codex".
	Name() string

	// Available reports whether the backend CLI appears installed and
	// invocable. Implementations run a cheap probe (e.g. `<bin> --version`).
	// (false, err) means definitively unavailable with a reason; (false, nil)
	// means unavailable without a specific error.
	Available(ctx context.Context) (bool, error)

	// Exec sends prompt to the backend CLI on stdin and returns its stdout. A
	// non-zero exit produces an error whose message includes the CLI's stderr.
	Exec(ctx context.Context, prompt string, opts ExecOptions) (string, error)
}
