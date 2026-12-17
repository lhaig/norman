# Tasks

## Phase 1: Saved workflows — 5 tasks completed 2026-12-17 (see [TASKS-archive.md](TASKS-archive.md))

## Phase 2: norman-state CLI — 8 tasks completed 2026-12-17 (see [TASKS-archive.md](TASKS-archive.md))

## Phase 3: Use the CLI in the references — 3 tasks completed 2026-12-17 (see [TASKS-archive.md](TASKS-archive.md))

## Phase 4: Coverage follow-ups — 2 tasks completed 2026-12-17 (see [TASKS-archive.md](TASKS-archive.md))

## Phase 5: Close sweep gaps — 2 tasks completed 2026-12-17 (see [TASKS-archive.md](TASKS-archive.md))

## Phase 6: Older projects

| # | Task | PRD | Status | Notes |
|---|------|-----|--------|-------|
| 6.1 | Read old TASKS.md layouts in place: header-driven columns, folded stray pipes, short rows, Needs column, warning for task tables outside a phase |  | DONE (2026-12-17) | Header-driven parser: 4/5/6-column tables, folded pipes, short rows, Needs column, non-numeric ids, non-task tables ignored, unphased rows warned; orchestrator fixed Needs non-id values and fenced # headings. status and next exit 0 on all 32 local projects, read-only |
| 6.2 | norman-state migrate: dry run and --apply to bring old prds/ to the current layout; norman upgrade runs it before config |  | DONE (2026-12-17) | norman-state migrate: dry run, --diff, --apply with compare-before-write (migrate.before-recheck); canonical 5-col tables, phases for unphased headings, status mapping with 'was:' in Notes, needs-a-decision list. Orchestrator re-ran on fresh copies of all 32 projects: all rc=0, no warnings, task ids unchanged, second run no-op. Deviations: unreadable config.md is skipped with a note; extra cells in a table without Notes fold into the new Notes; 'DONE <extra>' left as is (parses as DONE); plain integer ids in a Needs column go to needs-text |
| 6.3 | Binary check: make norman-state target; skill compares norman-state version with the repo and prints the build command when missing or stale |  | TODO |  |
