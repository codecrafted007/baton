# baton — High-Level Design

**Status:** Draft v1
**Owner:** Brajesh Pant
**Last updated:** 2026-06-25

## 1. Problem

Developers increasingly use multiple LLMs side by side — Claude for code
generation, Codex (or another model) for review, sometimes a third for
security or performance lenses. Each tool has different strengths, but they
do not talk to each other. The developer becomes the manual bridge: copy a
diff out of one tool, paste it into another, read the response, paste the
relevant parts back. The friction is small per instance but persistent, and
it discourages getting a second opinion when one would help.

Existing multi-agent frameworks (AutoGen, CrewAI, LangGraph) solve a
different problem — they orchestrate agents through long chat-style
conversations, usually against API keys, often producing demo-quality
output that does not survive contact with a real repository. They are also
heavy: they assume you want a framework, a runtime, and a programming model.

The gap baton fills is narrower: a thin, local tool that lets a developer
working in one LLM CLI ask another LLM CLI for help, with the git repository
as the shared context. Not a framework. Not a daemon. A small composable
binary.

## 2. Goals and non-goals

### Goals

- **One-command handoff.** From inside any LLM CLI (Claude Code, Codex,
  etc.), invoke another LLM for a code review or second opinion with a
  single command.
- **Git as the shared substrate.** The diff and commit are the unit of
  exchange. No protocol invention needed.
- **Zero credential handling.** Each LLM CLI handles its own auth. baton
  never sees an API key.
- **Inspectable artifacts.** Every review is written to a file under
  `.baton/`. Users can scroll back, grep, diff, or feed it to the other
  LLM later.
- **Trivial to extend.** Adding a new backend (a new LLM CLI) is a single
  file of ~50 lines.

### Non-goals (v1)

- Multi-step orchestration loops between models.
- Calling LLM APIs directly. baton wraps CLIs, not APIs.
- Hosted or server-side operation. baton is a local CLI.
- Storing or proxying credentials.
- General-purpose multi-agent framework. baton is opinionated about code
  review specifically.

### Explicit anti-goals

These are tempting features that baton will refuse to grow into without
strong evidence they are needed:

- A daemon mode.
- A web UI.
- Hosted SaaS.
- Integration with closed LLM APIs that don't have a CLI.

## 3. Design principles

The principles below are the load-bearing decisions. Every other choice
flows from these.

**Coordinator, not client.** baton invokes other tools. It does not become
one. This is what keeps the surface area small and the credential story
clean.

**Filesystem as protocol.** Inputs and outputs are files on disk —
diffs, reviews, config. No in-memory state to lose, no IPC to design.
A human can inspect, edit, or replay anything baton does.

**Composable with shells.** baton reads stdin where it makes sense, writes
to stdout, exits with meaningful codes. It plays well with pipes, git
hooks, and CI steps. It does not assume an interactive terminal.

**Prompts are the product.** The shell wiring is trivial. The prompts that
turn a generic LLM into a useful reviewer are where craft lives. Prompts
are versioned, separate from code, and ship with the binary.

**Boring Go.** Standard library first, small dependencies, no clever
abstractions. The codebase should be readable by anyone with intermediate
Go knowledge.

## 4. System overview

```
                       ┌────────────────────┐
                       │  Developer's host  │
                       │    LLM CLI         │
                       │ (Claude Code, etc.)│
                       └─────────┬──────────┘
                                 │ slash command
                                 │ /review-codex
                                 ▼
                       ┌────────────────────┐
                       │      baton         │
                       │   (Go binary)      │
                       │                    │
                       │  ┌──────────────┐  │
                       │  │ git wrapper  │──┼──► reads .git/
                       │  ├──────────────┤  │
                       │  │ role+prompt  │  │
                       │  ├──────────────┤  │
                       │  │  backend     │──┼──► exec subprocess
                       │  └──────────────┘  │      │
                       │                    │      ▼
                       │  writes artifact  ─┼──► .baton/reviews/<hash>.md
                       └────────────────────┘
                                                   │
                                                   ▼
                                        ┌──────────────────┐
                                        │ Other LLM CLI    │
                                        │ (codex, gemini)  │
                                        │                  │
                                        │ uses its own     │
                                        │ creds, hits its  │
                                        │ own API          │
                                        └──────────────────┘
```

### Components

- **Host LLM CLI** — Claude Code, Codex, or any tool that supports
  user-defined slash commands. Hosts a thin slash command that shells
  out to `baton`. Not part of baton.

- **baton binary** — Go CLI. Reads config, resolves the requested role
  and backend, gathers git context, renders the prompt, invokes the
  backend CLI as a subprocess, writes the response to a file, prints a
  summary to stdout.

- **Backend CLIs** — `claude`, `codex`, future additions. Installed and
  authenticated independently. baton does not manage them.

- **Filesystem** — the git repo (read), `.baton/reviews/` (written), and
  config files (read).

## 5. Key flows

### 5.1 Review last commit from inside Claude Code

1. User commits work in their repo.
2. User types `/review-codex` in Claude Code.
3. Claude Code's slash command shells out to
   `baton review --reviewer codex`.
4. baton reads `git diff HEAD~1 HEAD`, commit message, and short hash.
5. baton renders the `reviewer` role's prompt template with the diff
   and message embedded.
6. baton invokes `codex exec` as a subprocess, passing the prompt on
   stdin.
7. Codex (separate process, with its own auth) calls its API and
   streams a response.
8. baton captures the response, writes it to
   `.baton/reviews/<short-hash>-codex.md` with a YAML frontmatter
   header (baton version, prompt version, timestamp).
9. baton prints a short summary to stdout — file path, model, a
   one-line verdict if the response is structured enough to extract one.
10. Claude Code picks up the stdout, the user sees it, and Claude can
    read the artifact file to act on the review.

### 5.2 One-shot question to a specific backend

1. User runs `baton ask codex "is this approach idiomatic Go?"` from
   their terminal or via a slash command.
2. baton loads the `ask` role prompt — much simpler than review, just
   passes the question through with optional repo context.
3. baton invokes `codex exec` with the rendered prompt.
4. Response is printed to stdout. No artifact written by default
   (use `--save` to persist).

### 5.3 Symmetric reverse direction

The same binary, invoked from Codex's slash commands as
`baton review --reviewer claude`. The mechanics are identical; only
the backend differs.

## 6. Backends

A backend is the integration point with one LLM CLI. The interface is
intentionally minimal:

- Identify itself by name.
- Report whether it is available (CLI on PATH, auth probably valid).
- Execute a prompt and return the response.

baton ships v1 with two backends: `claude` and `codex`. Future backends
(`gemini`, `ollama` for local models, others) are additive — each is a
new file implementing the interface and a one-line registration.

Backends own subprocess invocation and nothing else. They do not own
prompts (those live in roles), output parsing (that's left to the
caller), or auth (that's the CLI's job).

## 7. Roles

A role is a named behavior with a prompt template and an expected
output convention. v1 roles:

- **reviewer** — given a diff, produce structured findings (severity,
  file, line, comment, suggestion).
- **explainer** — given code or a diff, produce a clear explanation
  for a human reader.
- **ask** — general-purpose passthrough for a one-off question, with
  optional repo context attached.

Roles are independent of backends. A user picks both — "I want the
`reviewer` role, backed by `codex`."

## 8. Configuration

Two-tier YAML configuration:

```yaml
# ~/.baton/config.yaml — user defaults
default_reviewer: codex
backends:
  claude:
    bin: claude
    flags: ["-p"]
  codex:
    bin: codex
    flags: ["exec"]
```

```yaml
# <repo>/.baton/config.yaml — project overrides
default_reviewer: claude
review:
  include_context_files:
    - REVIEW_CONTEXT.md
    - CLAUDE.md
  prompt_version: v2
```

Resolution: project overrides user; CLI flags override both. No
environment variable layer.

## 9. Artifacts and persistence

Reviews are markdown files written to `<repo>/.baton/reviews/`.

Filename convention: `<short-commit-hash>-<backend>.md`. Re-running for
the same commit overwrites cleanly.

File structure:

```
---
baton_version: 0.1.0
prompt_version: reviewer/v1
backend: codex
model: gpt-5
commit: abc1234
created_at: 2026-06-25T14:30:00Z
---

# Review by Codex

[raw model response below]
```

The `.baton/` directory is gitignored by default (`baton init` writes
the gitignore entry). Users can opt to commit reviews, but the default
treats them as ephemeral local artifacts.

## 10. Security and privacy considerations

- **Credentials.** baton never touches credentials. Each backend CLI
  manages its own auth. If a CLI's auth is broken, baton's error path
  is to surface the backend's stderr and exit.

- **Code leaving the machine.** Diffs are sent to whichever LLM API
  the backend CLI is configured for. This is the user's choice when
  they install and authenticate a backend. baton documents this
  prominently — running `baton review --reviewer codex` will send the
  diff to OpenAI via the Codex CLI.

- **Prompt injection.** The diff is user-controlled content. A
  malicious diff could attempt to manipulate the reviewer. baton does
  not act on review output programmatically at v1 — the user reads it
  and decides. This is the main defense.

- **Subprocess safety.** All exec calls use argv, never shell-string
  interpolation. Timeouts on every subprocess.

## 11. Failure modes and degradation

- **Backend CLI missing.** Fail fast with a message naming the CLI and
  pointing to install docs. Do not attempt to install.

- **Backend not authenticated.** Surface the backend's own error
  (typically a clear "run X to log in" message).

- **Backend returns an error.** Print stderr, exit non-zero. Do not
  write a partial artifact.

- **Network failure mid-stream.** Backend CLI's responsibility to
  detect and report. baton sees a non-zero exit and surfaces it.

- **No commits yet / not a git repo.** Detect early in `baton review`,
  exit with a clear message before invoking any backend.

- **Large diff.** Warn if the diff exceeds a configurable threshold
  (default 50KB). Suggest narrowing the range. Do not silently truncate.

## 12. Extensibility — what's intentionally easy

Three extension points are designed to be additive without refactoring:

1. **New backend.** One file in `internal/backend/`, one registration.
2. **New role.** One prompt template in `prompts/<role>/v1.md`, one
   registration.
3. **New command verb.** One file in `cmd/baton/`, wired into the
   dispatch.

Things explicitly not designed to be easy (because they would compromise
the core design):

- Adding a daemon mode.
- Adding a web UI.
- Adding direct API clients.

These would require redesign, and that is the point. The constraints
are load-bearing.

## 13. Future considerations (not v1)

These are noted so they are not designed against, but are not in scope:

- **Pipelines.** Declarative multi-stage flows where a developer agent
  proposes, a reviewer agent reviews, and the developer agent revises.
  Would extend baton with a `run` verb and YAML pipeline definitions.
  Sketched separately if pursued.

- **Watch mode.** A `baton watch` that triggers reviews on every commit
  to a branch. Useful for CI-like local feedback. Adds a long-running
  process — a meaningful design shift.

- **Structured output extraction.** Parsing reviewer responses into
  typed findings (file, line, severity) so other tools can consume them.
  Requires committing to an output schema and getting the LLM to follow
  it reliably. v1 stays passthrough.

- **Caching.** Avoid re-running the same review on the same commit hash.
  Easy to add later if cost matters.

## 14. Open questions

- Should `baton init` write the slash command files into the host LLM's
  config directory, or document it manually? Leaning toward documenting
  manually at v1 — auto-installing into another tool's config is
  presumptuous.

- What's the right default for context files passed to the reviewer
  (CLAUDE.md, README.md, neither)? Probably none by default, opt-in
  via config.

- How does baton discover which host called it, if at all? Current
  answer: it doesn't. The caller passes `--reviewer` explicitly. May
  revisit if this becomes friction.

## 15. Success criteria for v1

baton v1 is successful if:

1. The author uses it daily for two weeks without working around it.
2. A second developer can install it, configure both backends, and run
   a useful review within 15 minutes of reading the README.
3. Adding a third backend takes under an hour and touches one new file.
4. The binary is under 10MB and starts in under 100ms.

Anything beyond that is gravy.
