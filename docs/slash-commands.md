# Wiring baton into your LLM CLI

baton is meant to be invoked from inside the LLM CLI you already work in, as a
slash command. baton does **not** install these for you — auto-writing into
another tool's config is presumptuous — so add them by hand once.

## Claude Code

Create `~/.claude/commands/review-codex.md`:

```markdown
---
description: Ask Codex to review the last commit via baton
allowed-tools: Bash(baton:*)
---

Run baton to get a Codex review of the last commit, then summarize the findings for me:

!`baton review --reviewer codex --stdout`
```

Now `/review-codex` inside Claude Code runs the review and feeds the output back
to Claude, which can act on it.

## Codex

Codex's slash-command layout differs; wire the symmetric command so Codex can
ask Claude:

```sh
baton review --reviewer claude --stdout
```

The exact file location depends on your Codex version's conventions. The
mechanics are identical to the Claude Code case — only the `--reviewer` backend
changes.

## Notes

- `--stdout` makes baton print the review body so the host LLM can read it; the
  artifact is still written under `.baton/reviews/` unless you pass `--no-save`.
- Each backend authenticates itself. If `/review-codex` fails with an auth
  error, run the Codex CLI directly once to log in.
