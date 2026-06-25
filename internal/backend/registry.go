package backend

import (
	"fmt"
	"sort"
	"strings"
)

// registry maps a backend name to a constructor. Backends register themselves
// in an init() (see claude.go / codex.go), so importing this package makes the
// built-in backends available.
var registry = map[string]func(Runner) Backend{}

// Register adds a backend constructor under name. It panics on a duplicate
// name, since registration happens at init time and a clash is a programming
// error, not a runtime condition.
func Register(name string, ctor func(Runner) Backend) {
	if _, exists := registry[name]; exists {
		panic("backend: duplicate registration for " + name)
	}
	registry[name] = ctor
}

// Override customizes a backend's invocation from config. Empty fields keep
// the backend's built-in defaults.
type Override struct {
	Bin   string
	Flags []string
	Model string
}

// Get constructs the backend registered under name, wired to runner. It returns
// an error naming the known backends if name is unregistered. An optional
// Override (from config) replaces the backend's binary, flags, or default
// model where its fields are non-empty.
func Get(name string, runner Runner, ov ...Override) (Backend, error) {
	ctor, ok := registry[name]
	if !ok {
		return nil, fmt.Errorf("unknown backend: %s (known: %s)", name, strings.Join(Known(), ", "))
	}
	b := ctor(runner)
	if len(ov) > 0 {
		if c, isCLI := b.(*cliBackend); isCLI {
			applyOverride(c, ov[0])
		}
	}
	return b, nil
}

func applyOverride(c *cliBackend, ov Override) {
	if ov.Bin != "" {
		c.bin = ov.Bin
	}
	if ov.Flags != nil {
		c.flags = ov.Flags
	}
	if ov.Model != "" {
		c.defaultModel = ov.Model
	}
}

// Known returns the registered backend names in sorted order.
func Known() []string {
	out := make([]string, 0, len(registry))
	for name := range registry {
		out = append(out, name)
	}
	sort.Strings(out)
	return out
}
