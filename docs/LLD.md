# baton — Low-Level Design

**Status:** Draft v1
**Owner:** Brajesh Pant
**Last updated:** 2026-06-25

This document specifies the implementation. Read the HLD first for context
and rationale.

## 1. Repository layout

```
baton/
├── cmd/
│   └── baton/
│       ├── main.go                # entrypoint, root command, version
│       ├── cmd_init.go
│       ├── cmd_review.go
│       ├── cmd_ask.go
│       └── cmd_config.go
├── internal/
│   ├── backend/
│   │   ├── backend.go             # Backend interface, ExecOptions
│   │   ├── registry.go            # name → constructor map
│   │   ├── claude.go              # Claude Code CLI backend
│   │   ├── codex.go               # Codex CLI backend
│   │   └── exec_runner.go         # injectable subprocess runner (testable)
│   ├── role/
│   │   ├── role.go                # Role interface, Registry
│   │   ├── reviewer.go
│   │   ├── explainer.go
│   │   └── ask.go
│   ├── prompt/
│   │   ├── prompt.go              # template loading and rendering
│   │   └── versions.go            # role → current prompt version
│   ├── git/
│   │   ├── git.go                 # exposed functions: Diff, LastCommit, etc.
│   │   └── git_test.go
│   ├── config/
│   │   ├── config.go              # struct, Load, resolution
│   │   └── defaults.go
│   ├── artifact/
│   │   └── artifact.go            # write review files with frontmatter
│   └── version/
│       └── version.go             # set at build time via ldflags
├── prompts/
│   ├── reviewer/
│   │   └── v1.md
│   ├── explainer/
│   │   └── v1.md
│   └── ask/
│       └── v1.md
├── testdata/
│   ├── fixture-repo/              # tiny git repo for e2e tests
│   └── responses/                 # canned backend responses
├── docs/
│   ├── install.md
│   ├── config.md
│   └── slash-commands.md          # how to wire baton into Claude Code, Codex
├── go.mod
├── go.sum
├── README.md
├── CLAUDE.md
├── HLD.md
└── LLD.md
```

Prompt templates are embedded into the binary at build time with `//go:embed`.

## 2. Module dependencies

Minimal. The full v1 dependency list:

- `github.com/spf13/cobra` — command parsing
- `gopkg.in/yaml.v3` — config parsing
- Standard library for everything else: `log/slog`, `os/exec`,
  `text/template`, `context`, `time`, `embed`.

No cobra plugins, no viper, no logr, no testify. Standard `testing`
package only.

## 3. Core interfaces

### 3.1 Backend

```go
// internal/backend/backend.go

package backend

import (
    "context"
    "time"
)

type ExecOptions struct {
    Timeout time.Duration
    Model   string  // optional override; empty means backend default
    Extra   []string // extra args passed to the backend CLI
}

type Backend interface {
    // Name returns the canonical lowercase name: "claude", "codex".
    Name() string

    // Available reports whether the backend CLI appears installed
    // and invocable. Implementations should run a cheap check like
    // `<bin> --version` with a short timeout. Returning (false, err)
    // means definitively unavailable with a reason; (false, nil)
    // means unknown/unavailable without a specific error.
    Available(ctx context.Context) (bool, error)

    // Exec sends prompt to the backend CLI on stdin and returns the
    // CLI's stdout. Non-zero exit produces an error whose message
    // includes the CLI's stderr.
    Exec(ctx context.Context, prompt string, opts ExecOptions) (string, error)
}
```

### 3.2 Exec runner (testable subprocess layer)

```go
// internal/backend/exec_runner.go

package backend

import (
    "context"
    "io"
)

// Runner abstracts subprocess execution so backends can be tested
// without invoking real CLIs.
type Runner interface {
    Run(ctx context.Context, bin string, args []string, stdin io.Reader) (stdout string, stderr string, err error)
}

// realRunner uses os/exec. Default in production.
type realRunner struct{}

// fakeRunner is used in tests. Returns canned responses keyed by bin name.
type fakeRunner struct {
    responses map[string]string
    err       error
}
```

Every backend takes a `Runner` in its constructor. Production wires up
`realRunner`; tests wire up `fakeRunner`.

### 3.3 Role

```go
// internal/role/role.go

package role

import "github.com/codecrafted007/baton/internal/git"

type Context struct {
    Diff          string         // unified diff
    CommitMessage string
    CommitHash    string         // short hash
    RepoRoot      string
    ExtraFiles    map[string]string // path → content, from config
    UserQuestion  string         // for "ask" role
}

type Role interface {
    Name() string
    PromptVersion() string  // e.g. "reviewer/v1"
    Render(ctx Context) (string, error)
}
```

Each concrete role (`reviewer`, `explainer`, `ask`) loads its template at
init from the embedded filesystem and implements `Render`.

### 3.4 Registry pattern

Both backends and roles use the same pattern:

```go
// internal/backend/registry.go

package backend

var registry = map[string]func(Runner) Backend{}

func Register(name string, ctor func(Runner) Backend) {
    registry[name] = ctor
}

func Get(name string, r Runner) (Backend, error) {
    ctor, ok := registry[name]
    if !ok {
        return nil, fmt.Errorf("unknown backend: %s (known: %s)",
            name, strings.Join(known(), ", "))
    }
    return ctor(r), nil
}

func known() []string {
    out := make([]string, 0, len(registry))
    for k := range registry {
        out = append(out, k)
    }
    sort.Strings(out)
    return out
}
```

Each backend registers itself in an `init()`:

```go
// internal/backend/codex.go
func init() {
    Register("codex", func(r Runner) Backend {
        return &codex{runner: r, bin: "codex"}
    })
}
```

## 4. Backend implementations

### 4.1 Claude

```go
// internal/backend/claude.go

type claude struct {
    runner Runner
    bin    string
    flags  []string // default: ["-p"]  (print/non-interactive)
}

func (c *claude) Name() string { return "claude" }

func (c *claude) Available(ctx context.Context) (bool, error) {
    ctx, cancel := context.WithTimeout(ctx, 2*time.Second)
    defer cancel()
    _, _, err := c.runner.Run(ctx, c.bin, []string{"--version"}, nil)
    return err == nil, err
}

func (c *claude) Exec(ctx context.Context, prompt string, opts ExecOptions) (string, error) {
    timeout := opts.Timeout
    if timeout == 0 {
        timeout = 5 * time.Minute
    }
    ctx, cancel := context.WithTimeout(ctx, timeout)
    defer cancel()

    args := append([]string{}, c.flags...)
    if opts.Model != "" {
        args = append(args, "--model", opts.Model)
    }
    args = append(args, opts.Extra...)

    stdout, stderr, err := c.runner.Run(ctx, c.bin, args, strings.NewReader(prompt))
    if err != nil {
        return "", fmt.Errorf("claude exec: %w (stderr: %s)", err, strings.TrimSpace(stderr))
    }
    return stdout, nil
}
```

### 4.2 Codex

Same shape as Claude, with these differences:
- `bin` defaults to `"codex"`
- `flags` defaults to `["exec"]` (Codex's non-interactive subcommand)
- `--version` probe used for availability

Exact CLI flag set is verified at integration time; the config layer
allows overriding both `bin` and `flags` if a future Codex release changes
its surface.

## 5. Roles and prompts

### 5.1 Prompt templates

Templates are `text/template` strings. Embedded with `//go:embed`:

```go
// internal/prompt/prompt.go

import "embed"

//go:embed all:prompts
var promptsFS embed.FS

func Load(version string) (*template.Template, error) {
    data, err := promptsFS.ReadFile("prompts/" + version + ".md")
    if err != nil {
        return nil, fmt.Errorf("loading prompt %s: %w", version, err)
    }
    return template.New(version).Parse(string(data))
}
```

### 5.2 Reviewer prompt (v1)

```
prompts/reviewer/v1.md
```

```
You are a senior code reviewer. Review the following commit. Focus on
correctness, concurrency, error handling, security, and clarity. Skip
style nitpicks unless they affect readability.

Commit: {{.CommitHash}}
Message:
{{.CommitMessage}}

Diff:
```
{{.Diff}}
```

{{if .ExtraFiles}}
Project context:
{{range $path, $content := .ExtraFiles}}
--- {{$path}} ---
{{$content}}
{{end}}
{{end}}

Output format: For each finding, write a section like

### <severity>: <short title>
- file: <path>:<line>
- issue: <one or two sentences>
- suggestion: <one or two sentences, optionally with a code snippet>

Use severity levels: blocker, major, minor. End with a single-line
verdict on its own line: VERDICT: approve | request-changes | block.
```

### 5.3 Explainer and ask prompts

Shorter, role-appropriate. Not reproduced here in full — pattern is the
same.

## 6. git wrapper

```go
// internal/git/git.go

package git

type Repo struct {
    Root string
    run  func(args ...string) (string, error) // injectable for tests
}

func Open(workdir string) (*Repo, error) { /* git rev-parse --show-toplevel */ }

func (r *Repo) Diff(rangeSpec string) (string, error) {
    // rangeSpec like "HEAD~1..HEAD" or "--staged"
    return r.run("diff", rangeSpec)
}

func (r *Repo) LastCommitMessage() (string, error) {
    return r.run("log", "-1", "--pretty=%B")
}

func (r *Repo) ShortHash(ref string) (string, error) {
    return r.run("rev-parse", "--short", ref)
}

func (r *Repo) IsClean() (bool, error) {
    out, err := r.run("status", "--porcelain")
    if err != nil {
        return false, err
    }
    return strings.TrimSpace(out) == "", nil
}
```

`run` is set in production to invoke `git` via `os/exec`. Tests inject
a closure returning canned strings.

## 7. Configuration

### 7.1 Schema

```go
// internal/config/config.go

type Config struct {
    DefaultReviewer string                  `yaml:"default_reviewer"`
    Backends        map[string]BackendConf  `yaml:"backends"`
    Review          ReviewConf              `yaml:"review"`
    Logging         LoggingConf             `yaml:"logging"`
}

type BackendConf struct {
    Bin   string   `yaml:"bin"`
    Flags []string `yaml:"flags"`
    Model string   `yaml:"model,omitempty"`
}

type ReviewConf struct {
    IncludeContextFiles []string `yaml:"include_context_files"`
    PromptVersion       string   `yaml:"prompt_version"`  // overrides default
    MaxDiffBytes        int      `yaml:"max_diff_bytes"`   // warn threshold
    Timeout             string   `yaml:"timeout"`          // e.g. "5m"
}

type LoggingConf struct {
    Level string `yaml:"level"` // warn | info | debug
}
```

### 7.2 Defaults

```go
func Defaults() Config {
    return Config{
        DefaultReviewer: "codex",
        Backends: map[string]BackendConf{
            "claude": {Bin: "claude", Flags: []string{"-p"}},
            "codex":  {Bin: "codex",  Flags: []string{"exec"}},
        },
        Review: ReviewConf{
            MaxDiffBytes:  50_000,
            Timeout:       "5m",
            PromptVersion: "", // empty = use role's current version
        },
        Logging: LoggingConf{Level: "warn"},
    }
}
```

### 7.3 Resolution

```go
func Load(workdir string) (Config, error) {
    cfg := Defaults()

    // Layer 1: user config
    if home, err := os.UserHomeDir(); err == nil {
        applyFile(&cfg, filepath.Join(home, ".baton", "config.yaml"))
    }

    // Layer 2: project config
    if root, err := findRepoRoot(workdir); err == nil {
        applyFile(&cfg, filepath.Join(root, ".baton", "config.yaml"))
    }

    return cfg, nil
}
```

`applyFile` is a tolerant merger: missing files are not errors, present
but malformed files are. CLI flags are applied by the command layer
after `Load` returns.

## 8. Command surface

Built with cobra. Concrete signatures:

### 8.1 `baton init`

```
baton init [--reviewer NAME] [--force]
```

- Creates `<repo>/.baton/` directory.
- Writes a starter `.baton/config.yaml` (only if missing or `--force`).
- Appends `.baton/` to `.gitignore` if not already present.
- Prints a pointer to `docs/slash-commands.md` so the user can wire up
  their LLM CLI.

### 8.2 `baton review`

```
baton review [RANGE]
             [--reviewer NAME]
             [--model NAME]
             [--prompt-version VERSION]
             [--output PATH]
             [--stdout]
             [--no-save]
             [--timeout DURATION]
             [-v|--verbose]
```

- `RANGE` defaults to `HEAD~1..HEAD`. Accepts any git revision range,
  or the literal string `staged` (translated to `--staged`).
- `--reviewer` overrides config; required if config has no default.
- `--stdout` prints the review body to stdout in addition to the file.
- `--no-save` skips writing the file (stdout only).
- Default output path:
  `<repo>/.baton/reviews/<short-hash>-<backend>.md`.

Exit codes:
- 0: review produced successfully (regardless of verdict)
- 1: usage error
- 2: not a git repo / nothing to review
- 3: backend unavailable or auth error
- 4: backend execution failed

### 8.3 `baton ask`

```
baton ask BACKEND QUESTION [--include FILE]... [--save]
```

- Sends a one-shot question to the named backend with optional file
  context attached.
- Prints response to stdout. With `--save`, also writes to
  `.baton/asks/<timestamp>.md`.

### 8.4 `baton config`

```
baton config         # print resolved effective config + detected backends
baton config edit    # open the project config in $EDITOR
baton config path    # print the resolved config file paths
```

### 8.5 `baton version`

Prints version, commit, build date.

## 9. Artifact format

Every review file follows this structure:

```
---
baton_version: 0.1.0
prompt_version: reviewer/v1
backend: codex
model: gpt-5
commit: abc1234
commit_message_first_line: "Add rate limiter middleware"
created_at: 2026-06-25T14:30:00Z
duration_ms: 8421
---

# Review by codex

<raw response>
```

Implementation:

```go
// internal/artifact/artifact.go

type Metadata struct {
    BatonVersion         string    `yaml:"baton_version"`
    PromptVersion        string    `yaml:"prompt_version"`
    Backend              string    `yaml:"backend"`
    Model                string    `yaml:"model,omitempty"`
    Commit               string    `yaml:"commit"`
    CommitMessageFirstLine string  `yaml:"commit_message_first_line"`
    CreatedAt            time.Time `yaml:"created_at"`
    DurationMS           int64     `yaml:"duration_ms"`
}

func Write(path string, meta Metadata, body string) error {
    var buf bytes.Buffer
    buf.WriteString("---\n")
    if err := yaml.NewEncoder(&buf).Encode(meta); err != nil {
        return err
    }
    buf.WriteString("---\n\n")
    buf.WriteString(body)
    if !strings.HasSuffix(body, "\n") {
        buf.WriteString("\n")
    }
    return os.WriteFile(path, buf.Bytes(), 0644)
}
```

## 10. Stdout summary format

After writing the artifact, baton prints to stdout:

```
Review by codex (gpt-5) for abc1234 — "Add rate limiter middleware"
Saved to .baton/reviews/abc1234-codex.md (4.2 KB, 8.4s)
Verdict: request-changes (3 findings: 1 major, 2 minor)
```

The verdict line is extracted by scanning the response for the trailing
`VERDICT: ...` line specified by the reviewer prompt. If the line is
absent, the verdict field is omitted from the summary.

baton does not otherwise parse the body. The full response is in the
file.

## 11. Subprocess invocation details

```go
// internal/backend/exec_runner.go (realRunner)

func (realRunner) Run(ctx context.Context, bin string, args []string, stdin io.Reader) (string, string, error) {
    cmd := exec.CommandContext(ctx, bin, args...)
    cmd.Stdin = stdin
    var stdout, stderr bytes.Buffer
    cmd.Stdout = &stdout
    cmd.Stderr = &stderr
    // Inherit environment — backend CLIs need their own config + auth.
    cmd.Env = os.Environ()
    err := cmd.Run()
    return stdout.String(), stderr.String(), err
}
```

Notes:
- `CommandContext` ensures the subprocess is killed when the context's
  timeout expires.
- Environment is inherited, not stripped. Backend CLIs depend on
  `$HOME`, `$PATH`, possibly `$XDG_CONFIG_HOME`.
- Stdin is the prompt. Stdout is captured for the response. Stderr is
  captured for diagnostics and surfaced in errors.

## 12. Logging

Set up once in `cmd/baton/main.go`:

```go
func setupLogging(level string) {
    var lvl slog.Level
    switch level {
    case "debug": lvl = slog.LevelDebug
    case "info":  lvl = slog.LevelInfo
    case "warn":  lvl = slog.LevelWarn
    default:      lvl = slog.LevelWarn
    }
    h := slog.NewTextHandler(os.Stderr, &slog.HandlerOptions{Level: lvl})
    slog.SetDefault(slog.New(h))
}
```

Logs go to stderr so stdout stays clean for piping. Default level is
`warn`; `--verbose` raises to `info`; `--debug` raises to `debug`.

## 13. Testing strategy

### 13.1 Unit tests

- `internal/config`: layering, defaults, malformed YAML rejection.
- `internal/prompt`: template loading, rendering with various contexts,
  missing template error.
- `internal/git`: each function with a fake `run` closure returning
  canned strings.
- `internal/role`: render correctness for reviewer, explainer, ask.
- `internal/backend`: each backend with `fakeRunner`, covering
  available/exec success/exec failure paths.
- `internal/artifact`: frontmatter encoding, file write.

### 13.2 Integration test

One end-to-end test that:
1. Creates a fixture git repo in a temp dir with one commit.
2. Invokes `baton review --reviewer fake` where `fake` is a test-only
   backend that returns a canned reviewer-formatted response.
3. Asserts the artifact file exists at the expected path with correct
   frontmatter and body.
4. Asserts stdout contains the verdict line.

The `fake` backend is registered only in test builds via a build tag.

### 13.3 What is not tested

- Real invocations of `claude` or `codex` — CI doesn't have credentials
  or the binaries. Document a manual smoke test in `docs/smoke-test.md`.

## 14. Error message conventions

All user-facing errors follow this shape:

```
baton: <what failed>: <why>
hint: <what to do next, if applicable>
```

Examples:

```
baton: backend codex not available: exec: "codex": executable file not found in $PATH
hint: install the Codex CLI — https://...
```

```
baton: not in a git repository
hint: run baton from inside a repo, or pass --repo PATH
```

```
baton: diff exceeds max size (62KB > 50KB)
hint: narrow the range, e.g. baton review HEAD~1..HEAD, or raise review.max_diff_bytes in config
```

## 15. Build and release

- `go build -ldflags "-X .../version.Version=$(git describe --tags)"`
- Single static binary, CGO disabled.
- Release artifacts: `baton_<version>_<os>_<arch>.tar.gz` for linux-amd64,
  linux-arm64, darwin-amd64, darwin-arm64.
- Distribution at v1: GitHub Releases. Homebrew tap later if traction.

## 16. Slash command wiring (consumer-side)

For Claude Code, the user creates `~/.claude/commands/review-codex.md`:

```markdown
---
description: Ask Codex to review the last commit via baton
allowed-tools: Bash(baton:*)
---

Run baton to get a Codex review of the last commit, then summarize the findings for me:

!`baton review --reviewer codex --stdout`
```

For Codex, the analogous file in Codex's command directory (exact path
depends on Codex's slash command conventions; documented in
`docs/slash-commands.md` once verified).

This is part of `baton init` documentation, not done automatically.

## 17. Open implementation questions

- **Exact Codex CLI flag for non-interactive mode.** Verified during
  initial implementation; config-overridable in case it changes.
- **Whether to embed prompt templates or load from disk.** Current
  plan: embed. Easier deployment, no path resolution issues. If users
  ask for custom prompts, add `prompts_dir` to config to override the
  embedded fs.
- **Model selection per role.** Should the `reviewer` role pin a
  specific model on each backend (e.g. "always use gpt-5 for codex
  reviews")? Probably yes via config, but defer until needed.

## 18. v1 milestones

1. Skeleton — `cmd/baton`, cobra, version command. Builds and prints.
2. git wrapper + tests.
3. Backend interface, Runner, claude + codex backends with fake runner
   tests.
4. Prompt embedding, reviewer role.
5. `baton review` happy path, including artifact writing.
6. Config loading, layering, validation.
7. `baton init` and the docs for slash command wiring.
8. `baton ask`, `baton config`.
9. Error messages, exit codes, edge cases (missing CLI, large diff, no
   commits).
10. Integration test, README, release artifacts.

Each milestone should be a mergeable, runnable state. No half-built
trunks.
