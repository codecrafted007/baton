package backend

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
)

// Runner abstracts subprocess execution so backends can be tested without
// invoking real CLIs. Production wires realRunner; tests wire a RunnerFunc.
type Runner interface {
	Run(ctx context.Context, bin string, args []string, stdin io.Reader) (stdout, stderr string, err error)
}

// RunnerFunc adapts a plain function to the Runner interface, so a test in any
// package can build a fake runner from a closure.
type RunnerFunc func(ctx context.Context, bin string, args []string, stdin io.Reader) (string, string, error)

// Run calls f.
func (f RunnerFunc) Run(ctx context.Context, bin string, args []string, stdin io.Reader) (string, string, error) {
	return f(ctx, bin, args, stdin)
}

// realRunner executes subprocesses via os/exec. It is the production Runner.
type realRunner struct{}

// NewRealRunner returns the production Runner backed by os/exec.
func NewRealRunner() Runner { return realRunner{} }

// Run executes bin with args, feeding stdin to the process and capturing
// stdout and stderr separately. The process inherits the caller's environment
// because backend CLIs depend on it for their own config and auth ($HOME,
// $PATH, $XDG_CONFIG_HOME, ...). ctx cancellation kills the subprocess.
func (realRunner) Run(ctx context.Context, bin string, args []string, stdin io.Reader) (string, string, error) {
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Stdin = stdin
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	cmd.Env = os.Environ()
	err := cmd.Run()
	return stdout.String(), stderr.String(), err
}
