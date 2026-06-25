package backend

import (
	"context"
	"errors"
	"io"
	"slices"
	"strings"
	"testing"
)

// capture records the arguments a Runner was invoked with.
type capture struct {
	bin   string
	args  []string
	stdin string
}

// recordingRunner returns a RunnerFunc that records its inputs into c and
// replies with the given stdout/stderr/err.
func recordingRunner(c *capture, stdout, stderr string, err error) Runner {
	return RunnerFunc(func(_ context.Context, bin string, args []string, stdin io.Reader) (string, string, error) {
		c.bin = bin
		c.args = append([]string{}, args...)
		if stdin != nil {
			b, _ := io.ReadAll(stdin)
			c.stdin = string(b)
		}
		return stdout, stderr, err
	})
}

func TestRegistry(t *testing.T) {
	// The built-ins must be present and the list sorted. (Other backends, like
	// the fake registered under -tags testbackend, may also appear.)
	known := Known()
	if !slices.Contains(known, "claude") || !slices.Contains(known, "codex") {
		t.Errorf("Known() = %v, want to include claude and codex", known)
	}
	if !slices.IsSorted(known) {
		t.Errorf("Known() = %v, want sorted", known)
	}

	if _, err := Get("nope", NewRealRunner()); err == nil {
		t.Error("Get(unknown) = nil error, want error naming known backends")
	} else if !strings.Contains(err.Error(), "claude") {
		t.Errorf("error %q should list known backends", err)
	}

	b, err := Get("codex", NewRealRunner())
	if err != nil {
		t.Fatalf("Get(codex): %v", err)
	}
	if b.Name() != "codex" {
		t.Errorf("Name() = %q, want codex", b.Name())
	}
}

func TestExecSuccess(t *testing.T) {
	var c capture
	b, err := Get("claude", recordingRunner(&c, "the review\n", "", nil))
	if err != nil {
		t.Fatal(err)
	}

	out, err := b.Exec(context.Background(), "please review", ExecOptions{Model: "opus", Extra: []string{"--json"}})
	if err != nil {
		t.Fatalf("Exec: %v", err)
	}
	if out != "the review\n" {
		t.Errorf("Exec output = %q, want %q", out, "the review\n")
	}
	if c.bin != "claude" {
		t.Errorf("bin = %q, want claude", c.bin)
	}
	// flags (-p) + model override + extra, in order.
	if got := strings.Join(c.args, " "); got != "-p --model opus --json" {
		t.Errorf("args = %q, want %q", got, "-p --model opus --json")
	}
	if c.stdin != "please review" {
		t.Errorf("prompt sent on stdin = %q, want %q", c.stdin, "please review")
	}
}

func TestGetWithOverride(t *testing.T) {
	var c capture
	b, err := Get("codex", recordingRunner(&c, "ok", "", nil), Override{
		Bin:   "codex-next",
		Flags: []string{"run", "--quiet"},
		Model: "gpt-5",
	})
	if err != nil {
		t.Fatal(err)
	}
	// No per-call model: the override's default model should be applied.
	if _, err := b.Exec(context.Background(), "q", ExecOptions{}); err != nil {
		t.Fatal(err)
	}
	if c.bin != "codex-next" {
		t.Errorf("bin = %q, want overridden codex-next", c.bin)
	}
	if got := strings.Join(c.args, " "); got != "run --quiet --model gpt-5" {
		t.Errorf("args = %q, want overridden flags + default model", got)
	}
}

func TestPerCallModelBeatsOverride(t *testing.T) {
	var c capture
	b, _ := Get("codex", recordingRunner(&c, "ok", "", nil), Override{Model: "default-model"})
	if _, err := b.Exec(context.Background(), "q", ExecOptions{Model: "call-model"}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(c.args, " "); got != "exec --model call-model" {
		t.Errorf("args = %q, want per-call model to win", got)
	}
}

func TestExecNoModelOmitsFlag(t *testing.T) {
	var c capture
	b, _ := Get("codex", recordingRunner(&c, "ok", "", nil))
	if _, err := b.Exec(context.Background(), "q", ExecOptions{}); err != nil {
		t.Fatal(err)
	}
	if got := strings.Join(c.args, " "); got != "exec" {
		t.Errorf("args = %q, want just %q (no --model when Model empty)", got, "exec")
	}
}

func TestExecFailureSurfacesStderr(t *testing.T) {
	var c capture
	b, _ := Get("codex", recordingRunner(&c, "", "not logged in\nrun: codex login", errors.New("exit status 1")))
	_, err := b.Exec(context.Background(), "q", ExecOptions{})
	if err == nil {
		t.Fatal("Exec error = nil, want failure")
	}
	if !strings.Contains(err.Error(), "codex exec") {
		t.Errorf("error %q should name the backend", err)
	}
	if !strings.Contains(err.Error(), "not logged in") {
		t.Errorf("error %q should include the CLI stderr", err)
	}
}

func TestAvailable(t *testing.T) {
	var c capture
	ok, _ := Get("claude", recordingRunner(&c, "1.0.0", "", nil))
	avail, err := ok.Available(context.Background())
	if err != nil || !avail {
		t.Errorf("Available(installed) = %v, %v; want true, nil", avail, err)
	}
	if got := strings.Join(c.args, " "); got != "--version" {
		t.Errorf("availability probe args = %q, want --version", got)
	}

	missing, _ := Get("claude", recordingRunner(&capture{}, "", "", errors.New("file not found")))
	if avail, err := missing.Available(context.Background()); avail || err == nil {
		t.Errorf("Available(missing) = %v, %v; want false, err", avail, err)
	}
}
