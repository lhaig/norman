# Norman state files

Reference for the norman skill. Read when creating or editing anything under `prds/`.

## File Structure

Everything lives in `prds/` at the project root. One level only.

```
prds/
  TASKS.md           # Master task list — single source of truth for ACTIVE/TODO/BLOCKED tasks
  TASKS-archive.md   # Append-only archive of fully-completed phases (keeps TASKS.md short)
  config.md          # Project config, session limits, commands
  progress.md        # Append-only execution log (crash recovery)
  verification.md    # Verification results (created by norman verify)
  research/          # PRDs being drafted or researched (norman prd output)
  backlog/           # PRDs reviewed and ready for implementation
  active/            # PRDs currently being worked on
  done/              # Completed PRDs
```

Task status lives only in `prds/TASKS.md` (active) and `prds/TASKS-archive.md` (collapsed phases). Norman keeps no separate task file.

`norman-state` is the only writer of TASKS.md, TASKS-archive.md and PRD folder moves (add-phase, import-prd, start, done, block, prune); never hand-edit or git mv them.

Each of the four folders holds an empty `.gitkeep` so git keeps it when it has no PRDs. PRD folders map to stage: `research/` drafted, `backlog/` ready, `active/` in progress, `done/` completed.

### TASKS.md Format

```markdown
## Phase N: [Name]

| # | Task | PRD | Status | Notes |
|---|------|-----|--------|-------|
| N.1 | Task description | [prd-name.md](backlog/prd-name.md) | TODO | |
| N.2 | Another task | [prd-name.md](active/prd-name.md) | ACTIVE | Started 2026-03-29 |
| N.3 | Done task | [prd-name.md](done/prd-name.md) | DONE (2026-03-29) | Summary note |
| N.4 | Blocked task | [prd-name.md](active/prd-name.md) | BLOCKED | Waiting on N.1 |
```

**Status values:** `TODO`, `ACTIVE`, `DONE (date)`, `BLOCKED`, `PARTIAL`

**Collapsed phase format** (after every task in a phase is DONE):

```markdown
## Phase 2: Core API — 8 tasks completed 2026-05-10 (see [TASKS-archive.md](TASKS-archive.md))
```

The full table is appended to `TASKS-archive.md` under the same heading. Phase numbers are preserved so cross-references like "needs: 2.3" still resolve via the archive.

### config.md

```markdown
# Norman Config

## Session Limits
max_tasks_per_session: 15
warn_at_tasks: 12

## Project
name: [Project Name]
repo: [repo path or URL]
created: [date]

## Commands (auto-detect from project)
build: go build -o app ./cmd/app
test: go test ./...
lint: gosec ./...

## Subagent Defaults
default_subagent: general-purpose

## Model Strategy
advisor_mode: always        # always | auto | never — controls advisory review
advisor_model: opus
default_model: sonnet
quick_model: haiku
progress_compress_after: 10
verify_rigor: single        # single | adversarial — Mode 5 verification depth
security_max_reqs_per_prd: 8  # Mode 10 — requirements verified per PRD; extras are logged, not dropped silently

## Cleanup
sweep_mode: offer           # off | offer | auto — post-phase sweep (Mode 9)
```

Settings are `key: value` lines (a list item `- key: value` also counts) at the start of a line, with an optional `  # comment`. Anything else (notes, prose, indented lines, code blocks) is kept as written and never read as a setting; `norman-state upgrade` and `config-check` list those lines as "kept as text", so a setting missing its colon is noticed.

Model values are the Claude tier aliases (`opus`, `sonnet`, `haiku`) or any model id the harness accepts. On a harness that does not know the alias, apply the tier mapping in the SKILL.md harness table rather than failing.

### progress.md

Append-only log for crash recovery. Each entry records:
- Date and task number
- What changed (files, commits)
- Patterns discovered (`PATTERN: [category] - [description]`)

This file is what allows norman to resume after a crash or new session. Subagents also receive relevant patterns from it.
