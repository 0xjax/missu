---
name: writing-rules
description: Use when creating/editing AGENTS.md or SKILL.md files
---

# Writing Rules

`AGENTS.md` injects into every conversation. Skills load on demand, with descriptions shaping trigger selection. Every token is a tax. Goal: **smallest sufficient context for reliable behavior.**

## Iron Rules

1. **Default delete** — remove duplicated, stale, or unjustified low-impact text; retire high-impact rules only for an equivalent guard or evidence the risk is no longer decision-relevant
2. **Constraints over knowledge** — omit what the model already knows; context stays only when it changes how the constraint applies
3. **Every line must earn its context** — provide a unique constraint, decision, or navigation aid
4. **Explanations are tax** — default to bare constraints; keep minimal mechanism or intent when needed to judge applicability or variants; delete history, generic motivation, and restatements
5. **Merge by scope** — merge only the same audience and trigger; split bulky references for on-demand loading
6. **Self-describing things don't repeat** — skill/tool already documents itself; rule states only the constraint it adds
7. **Naming follows scope** — content evolved past the filename? Rename

## Skills

- **Invocation**: automatic triggers need narrow descriptions; explicit-only target skills set `disableModelInvocation: true`, which applies to the whole skill, never a section.
- **Scope**: project skills must be project-specific or frequently used; general low-frequency capabilities stay where they are used.
- **Porting**: preserve source behavior and invocation semantics; correct upstream errors instead of copying them.
- **References**: bundle required scripts and references; never leave dangling skill or file links.
- **Overlap**: extend an existing skill instead of creating a competing trigger for the same task.
- **Verification**: check scripts and references; run external commands. Pin versions only for known issues or explicit reproducibility requirements.

## Compression Arsenal

- **Terminology over description**: `RFC 2119` not "MUST means required"; `Conventional Commits` not "commit messages should have feat:/fix: prefixes"
- **Language**: default to concise, precise English with consistent terminology; allow other languages for trigger phrases or clearer domain terms; NEVER maintain bilingual duplicates.
- **`→` for mappings**: `cat → Read`, `FetchURL fails → agent-browser`
- **Negative-space**: use "NEVER X" for simple prohibitions; add the required action, stop, or recovery path when it is not obvious
- **Parallel bullets**: one bullet, comma-separated directives

## Quality Gate

> **Delete this line. What behavior, navigation, or risk control is lost?**
> - None → permanently delete
> - A real loss → keep only the minimum effective text

## Good vs Bad

<good-example>
- **FetchURL** (default): known URLs, docs, static content
- **WebSearch**: discovery; never a substitute for a required primary source
- FetchURL fails (403/empty/SPA) → agent-browser
- Vite API mock: isolate business requests, not source modules → exact `<origin>/api/...`; bare `**/api/*` also matches `/src/api/*`
</good-example>

<bad-example>
# Web Fetching

## Tool Selection

- **FetchURL** (default): known URLs, docs, static content
- **WebSearch**: discovery and source finding
- **agent-browser**: CSR SPA, interaction (click/fill/scroll), visual verification

## Fallback Chain

FetchURL fails (403/empty/SPA) → agent-browser snapshot → curl (last resort)
</bad-example>

## Anti-Patterns

Each violates an Iron Rule — self-check before finalizing:

| Anti-pattern | Violates | Fix |
|---|---|---|
| History, generic motivation, or restated explanation | #4 | Keep only causal detail that changes application |
| Repeats tool/skill description | #6 | Only state what the rule *adds* |
| States model-known facts | #2 | Delete — knowledge ≠ constraint |
| `##` subsections in short files | — | Flat bullets only |
| Heading + <6 lines body | — | Drop the heading |
| "A; B" where B restates A | #5 | Keep A only |
| Overlapping files | #5 | Merge within the same scope; split on-demand references |
| Hypothetical edge cases | #3 | If no real scenario triggers it, delete |
