# baton

A small CLI that lets one LLM ask another for help — review a commit, get a
second opinion, explain a change. baton shells out to LLM CLIs you already have
installed (`claude`, `codex`, …); each handles its own authentication. baton is
a coordinator, not an API client: it never sees a credential and never calls an
LLM API directly.

The git repository is the shared context. The diff is the unit of exchange.
Reviews are written to inspectable files under `.baton/`.

## Install

```sh
go install github.com/codecrafted007/baton/cmd/baton@latest
```

Or build from source:

```sh
git clone https://github.com/codecrafted007/baton
cd baton
make build      # produces ./baton
```

baton invokes other CLIs as subprocesses, so install and authenticate the ones
you want to use — e.g. the Claude Code CLI (`claude`) and the Codex CLI
(`codex`) — separately.

## Quick start

```sh
cd your-repo
baton init                       # create .baton/, write starter config, update .gitignore
baton review --reviewer codex    # review HEAD~1..HEAD with Codex
```

The review is printed as a summary and saved to
`.baton/reviews/<short-hash>-codex.md` with a YAML frontmatter header
(baton version, prompt version, backend, timestamp).

## Commands

| Command | What it does |
| --- | --- |
| `baton init` | Set up `.baton/` in the current repo and update `.gitignore`. |
| `baton review [RANGE]` | Review a commit range (default `HEAD~1..HEAD`; `staged` for staged changes). |
| `baton audit [PATH...]` | Full-code review of whole tracked files (all, or narrowed by path/glob). |
| `baton ask BACKEND QUESTION` | One-shot question to a backend, with optional `--include FILE` context. |
| `baton config` | Print the resolved config and detected backends. |
| `baton version` | Print version, commit, and build date. |

Useful `review` flags: `--reviewer NAME`, `--model NAME`, `--stdout`,
`--no-save`, `--output PATH`, `--timeout 5m`.

## Configuration

Two layers of YAML, project overriding user, CLI flags overriding both:

- `~/.baton/config.yaml` — your defaults
- `<repo>/.baton/config.yaml` — project overrides

See [docs/config.md](docs/config.md) for every option, and
[docs/slash-commands.md](docs/slash-commands.md) to wire baton into your LLM
CLI as a slash command (e.g. `/review-codex` inside Claude Code).

## What baton sends where

`baton review --reviewer codex` sends your diff to whichever API the Codex CLI
is configured for. That is your choice when you install and authenticate a
backend. baton itself stores nothing and proxies nothing.

## Design

See [docs/HLD.md](docs/HLD.md) (rationale) and [docs/LLD.md](docs/LLD.md)
(implementation). Contributor conventions live in
[CLAUDE.md](CLAUDE.md).

## Development

```sh
make build   # build ./baton
make test    # unit tests + the tagged end-to-end test
make lint    # gofmt check, go vet, staticcheck, golangci-lint
```
