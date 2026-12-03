---
name: agent-browser
description: When you need a browser, read this Skill by default. Use it to open and operate websites, fill forms, click buttons, take screenshots, extract page data, inspect network traffic, capture HAR files, reverse engineer web APIs, test web apps, investigate bugs, and review app quality. Prefer agent-browser for scriptable, reproducible browser automation with isolated sessions.
---

# agent-browser

Before any browser task, run:

```bash
bunx agent-browser skills get core
```

Follow its output. The CLI ships this guide itself, so the instructions always
match the version resolved by `bunx`. Run it again when the CLI output tells you
to or when loading a more detailed reference.

The guide's examples use `agent-browser`; invoke them as `bunx agent-browser`
unless the command is already installed on `PATH`. Do not add a global
installation or an application dependency just to use this skill.

If the guide is truncated, save it under `.local` and read it in parts:

```bash
mkdir -p .local
bunx agent-browser skills get core > .local/agent-browser-core.md
```

Use a separate named session for each independent browser task, following the
core guide's worktree-scoped session workflow. Pass that session explicitly to
every command; shell environment variables do not persist between tool calls.

For API reverse engineering, use the guide's network inspection, HAR capture,
and page evaluation workflows rather than guessing endpoints from links. Store
captures under `.local/reverse/`; they may contain cookies, authorization
headers, or other sensitive data and must not be committed.
