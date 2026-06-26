# CLAUDE.md

Project conventions for working on the `baton` codebase. Read this before
making changes. These rules exist because they make the code easier to read,
review, and reason about — not because of dogma.

## What baton is

A small Go CLI that lets one LLM ask another LLM for help — review a commit,
get a second opinion, explain a piece of code. It works by shelling out to
locally-installed LLM CLIs (`claude`, `codex`, etc.) which handle their own
authentication. baton is a coordinator, not an API client.

Keep this framing in mind. baton does not call LLM APIs directly. baton does
not store credentials. baton does not run as a daemon. Anything that pushes
the project toward those things needs a strong justification.

## Status

This document is the working conventions. The Go code it describes is **not
yet implemented** — the package layout, `Backend` interface, and file paths
are the target shape, not files that exist on disk today. When scaffolding,
make reality match this doc; when they later disagree, fix whichever is wrong
and keep them in sync.

## Design docs (source of truth)

The full design lives in `docs/`. Read these before any non-trivial change —
this file is the short version; the docs carry the rationale and the
implementation contract.

- `docs/HLD.md` — problem, goals/non-goals, principles, flows, security
  model. Read this to understand *why* baton is shaped the way it is.
- `docs/LLD.md` — the implementation spec: exact interfaces, registry
  pattern, config schema, command flags, exit codes, artifact format, and
  the v1 milestone order. This is what to build against.

The milestone order in `docs/LLD.md §18` is the intended build sequence —
each milestone is a mergeable, runnable state. Don't leave half-built trunks.

## Commands

```sh
go build ./cmd/baton            # build the binary
go test ./...                   # run all tests
go test ./internal/prompt/      # test a single package
go test -run TestRender ./...   # run a single test by name
go vet ./... && staticcheck ./... && golangci-lint run   # lint gate

# release build: static binary, CGO off, version stamped from git
CGO_ENABLED=0 go build -ldflags "-X github.com/codecrafted007/baton/internal/version.Version=$(git describe --tags)" ./cmd/baton
```

Prompt templates are embedded with `//go:embed`, so the binary is
self-contained — no runtime path resolution for prompts.

## Language and tooling

- Go (latest stable). Module path: `github.com/codecrafted007/baton`.
- Standard layout: `cmd/baton` for the entrypoint, packages under the root.
- No code generation tools at v1. No `wire`, no `mockgen`. Hand-written
  interfaces and fakes.
- `gofmt`, `go vet`, `staticcheck` clean. `golangci-lint` with a minimal
  config — we are not collecting linters.

## Coding philosophy

Simple, readable, C-like in spirit. If a piece of code would be hard to
explain in a code review or interview, it is wrong. Optimize for the person
reading this in six months.

- Prefer plain functions over methods unless state is genuinely involved.
- Prefer struct + small interface over inheritance-flavored abstractions.
- Prefer explicit over implicit. No global state. No init() side effects
  beyond flag registration.
- Prefer one obvious way to do something over multiple flexible ways.
- No frameworks. `cobra` is acceptable for command parsing; `viper` is not.
  Read config with `os.ReadFile` and `yaml.Unmarshal`.
- No ORMs. baton does not use a database at v1. If we ever need one, plain
  SQL with `database/sql` or `sqlx`.

## Package layout

```
baton/
  cmd/baton/            # main, flag wiring, command dispatch
  internal/
    backend/            # Backend interface + per-CLI implementations
      claude.go
      codex.go
    role/               # role definitions: reviewer, developer, explainer
    prompt/             # prompt templates and rendering
    git/                # thin wrapper over `git` shell-outs
    config/             # config loading and resolution
    artifact/           # writing review files to .baton/reviews/
  prompts/              # prompt template files, shipped with the binary
  testdata/             # fixtures for tests
```

Everything under `internal/` is private to the binary. If you find yourself
wanting to expose a package, ask whether baton is becoming a library — it
is not, at v1.

## Backend interface

The single most important abstraction in the codebase. Keep it small.

```go
type Backend interface {
    Name() string
    Available(ctx context.Context) (bool, error)  // is the CLI installed and reachable?
    Exec(ctx context.Context, prompt string, opts ExecOptions) (string, error)
}
```

Adding a new backend means:

1. New file in `internal/backend/`, ~50–80 lines.
2. Implements the interface by shelling out to the CLI in non-interactive mode.
3. Registered in `internal/backend/registry.go`.

A backend does not own prompts, roles, or output formatting. It only knows
how to send a string to a CLI and return the response.

## Roles vs backends

- A **role** is a behavior: reviewer, developer, explainer. It owns the
  prompt template and the expected output shape.
- A **backend** is an LLM CLI: claude, codex, gemini. It owns the subprocess
  invocation.

These are orthogonal. The user picks a role and a backend independently.
Do not couple them. Do not let prompt strings live inside backend files.

## Shell-outs

baton runs subprocesses. Rules:

- Always use `exec.CommandContext` with a context that has a timeout.
- Never pass user input via shell string interpolation. Use argv.
- Capture stdout and stderr separately. Surface stderr in error messages.
- If a backend CLI is missing, fail with a message that names the CLI and
  links to its install docs. Do not try to auto-install.
- Inherit the user's environment. Do not strip or rewrite env vars —
  the backend CLI needs its own config and auth.

## Error handling

- Errors are values. Wrap with `fmt.Errorf("doing X: %w", err)` to preserve
  the chain.
- No `panic` in library code. `cmd/baton` may `log.Fatal` at the top level.
- Errors surfaced to the user should tell them what to do next. Not just
  "failed to invoke codex" but "codex CLI not found on PATH — install from
  https://... and run `codex login`".

## Logging

- Use `log/slog` with a text handler by default.
- Default level: warn. `--verbose` → info. `--debug` → debug.
- No log lines in the happy path at default level. The user should see
  their review output, not our diagnostics.

## Testing

- Tests written after the implementation, not before. We are not doing TDD.
- Unit tests for `prompt`, `config`, `role`, `git` packages.
- Backend tests use a fake `exec` runner — do not invoke real `claude` or
  `codex` in CI.
- One end-to-end smoke test that runs baton against a fake backend over a
  fixture git repo.
- Table-driven tests where it fits. No DSLs, no test frameworks beyond
  the standard library.

## Git interactions

`internal/git` wraps `git` as a subprocess. Do not pull in `go-git` at v1 —
it's a large dependency for what we need. We can revisit if we ever need
to read packfiles directly, which we won't.

Only these git operations exist at v1:
- `git diff <range>` — get a patch
- `git log -1 --pretty=%B` — get the last commit message
- `git rev-parse --short HEAD` — get the short hash
- `git rev-parse --show-toplevel` — find repo root

If you need a new git operation, add it to `internal/git` with tests.
Do not sprinkle `exec.Command("git", ...)` across the codebase.

## Configuration

Two-tier config:
- `~/.baton/config.yaml` — user defaults
- `<repo>/.baton/config.yaml` — project overrides

Project values override user values. Within a single file, later keys
override earlier ones. CLI flags override both. There is no environment
variable layer at v1 — we do not need it and it complicates debugging.

The config struct lives in `internal/config`. Adding a new field means:
1. Add to the struct with a yaml tag.
2. Add a default in `Defaults()`.
3. Document it in `docs/config.md`.

## Prompts

Prompts are the product. Version them.

- Templates live in `prompts/<role>/v<n>.md`, embedded into the binary.
- Each role has a `current` symlink or constant pointing at the active
  version.
- Prompts are rendered with `text/template`. No fancy templating engine.
- The active prompt version is stamped into every artifact for traceability.
- Users can override a template without recompiling by dropping it at
  `<repo>/.baton/prompts/<version>.md` (or `~/.baton/prompts/...`). `prompt.Load`
  searches those dirs (project before user) before the embedded copy. A
  `version` containing `..` is ignored as a traversal guard.

When changing a prompt, bump the version. Do not edit `v1.md` in place
once it has shipped — write `v2.md` and update the pointer.

## Artifacts

Reviews are written to `<repo>/.baton/reviews/<commit-hash>-<backend>.md`.

- Filename is deterministic — re-running overwrites cleanly.
- File starts with a YAML frontmatter block: baton version, prompt version,
  backend, model (if known), timestamp, commit hash.
- Body is the raw model response, unedited.
- The directory `.baton/` should be added to `.gitignore` by `baton init`.

## CLI surface

Stable verbs. Do not add new top-level commands casually.

- `baton init` — set up `.baton/` in the current repo
- `baton review` — review a commit (default: HEAD)
- `baton audit` — full-code review of whole tracked files (the `auditor` role)
- `baton ask` — one-shot question to a specific backend
- `baton config` — print resolved config and detected backends
- `baton version` — print version

Flags are kebab-case. Short flags only for the most common ones
(`-v` for verbose, `-r` for reviewer). Do not invent short flags
for everything.

`baton review` has a defined exit-code contract (see `docs/LLD.md §8.2`) —
treat these as stable: `0` review produced (any verdict), `1` usage error,
`2` not a git repo / nothing to review, `3` backend unavailable or auth
error, `4` backend execution failed. Scripts and slash commands depend on
these; don't renumber casually.

## What baton does not do

Listed explicitly because the temptation will come up:

- Does not call LLM APIs directly.
- Does not store API keys or credentials.
- Does not run as a daemon or background process.
- Does not orchestrate multi-step loops between models at v1.
  (Pipelines are a v2 idea, lives in a separate doc.)
- Does not parse model output into structured data at v1. We pass through.
- Does not modify source files. Reviews are read-only artifacts. The user
  decides what to do with them.

## When in doubt

Ship the simplest thing that solves the user's actual problem. The user
is a developer at a terminal who wants a second opinion. That's the
whole bar.
