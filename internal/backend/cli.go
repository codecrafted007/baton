package backend

import (
	"context"
	"fmt"
	"strings"
)

// cliBackend is the shared implementation for backends that shell out to an
// LLM CLI which reads a prompt on stdin and writes its response to stdout.
// The concrete backends (claude, codex) are just registrations that supply
// the name, binary, and invocation flags — see claude.go / codex.go.
type cliBackend struct {
	name      string
	runner    Runner
	bin       string
	flags     []string // non-interactive invocation flags, e.g. ["-p"], ["exec"]
	modelFlag string   // flag used to pass a model override, e.g. "--model"
}

func (c *cliBackend) Name() string { return c.name }

func (c *cliBackend) Available(ctx context.Context) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, availabilityTimeout)
	defer cancel()
	_, _, err := c.runner.Run(ctx, c.bin, []string{"--version"}, nil)
	return err == nil, err
}

func (c *cliBackend) Exec(ctx context.Context, prompt string, opts ExecOptions) (string, error) {
	timeout := opts.Timeout
	if timeout == 0 {
		timeout = defaultExecTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	args := append([]string{}, c.flags...)
	if opts.Model != "" && c.modelFlag != "" {
		args = append(args, c.modelFlag, opts.Model)
	}
	args = append(args, opts.Extra...)

	stdout, stderr, err := c.runner.Run(ctx, c.bin, args, strings.NewReader(prompt))
	if err != nil {
		stderr = strings.TrimSpace(stderr)
		if stderr == "" {
			return "", fmt.Errorf("%s exec: %w", c.name, err)
		}
		return "", fmt.Errorf("%s exec: %w (stderr: %s)", c.name, err, stderr)
	}
	return stdout, nil
}
