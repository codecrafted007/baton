# Configuration

baton reads two YAML files and layers them:

1. `~/.baton/config.yaml` — your personal defaults.
2. `<repo>/.baton/config.yaml` — project overrides (created by `baton init`).

The project file overrides the user file; CLI flags override both. There is no
environment-variable layer. Missing files are fine; a malformed file is an
error. Where a layer is silent, the lower layer's value is kept.

## Full schema

```yaml
# Backend used by `baton review` when --reviewer is not given.
default_reviewer: codex

# How to invoke each backend CLI. You normally only override these if a CLI's
# flags change or you want to pin a model. A partial entry keeps the built-in
# defaults; an omitted `bin` defaults to the backend's name.
backends:
  claude:
    bin: claude          # executable name or path
    flags: ["-p"]        # non-interactive invocation flags
    model: ""            # optional default model for this backend
  codex:
    bin: codex
    flags: ["exec"]

review:
  # Files (relative to the repo root) attached to the reviewer prompt as
  # additional context. Missing files are skipped with a warning.
  include_context_files:
    - CLAUDE.md
  # Pin a specific prompt version, e.g. "reviewer/v2". Empty uses the current.
  prompt_version: ""
  # Warn (do not truncate) when a diff exceeds this many bytes.
  max_diff_bytes: 50000
  # Backend execution timeout, as a Go duration.
  timeout: 5m

logging:
  level: warn            # warn | info | debug (also set by --verbose / --debug)
```

## Resolution precedence

For any single value: **CLI flag → project config → user config → built-in
default.** Inspect the fully resolved result with:

```sh
baton config        # resolved config + which backends are detected on PATH
baton config path   # the two file paths baton reads
baton config edit   # open the project config in $EDITOR
```
