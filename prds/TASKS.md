# Tasks

## Phase 1: Saved workflows — 5 tasks completed 2026-12-17 (see [TASKS-archive.md](TASKS-archive.md))

## Phase 2: norman-state CLI — 8 tasks completed 2026-12-17 (see [TASKS-archive.md](TASKS-archive.md))

## Phase 3: Use the CLI in the references — 3 tasks completed 2026-12-17 (see [TASKS-archive.md](TASKS-archive.md))

## Phase 4: Coverage follow-ups

| # | Task | PRD | Status | Notes |
|---|------|-----|--------|-------|
| 4.1 | Stub-agent test harness for norman/workflows/*.js plus tests that kill sweep survivors M4-M8, and a two-file check-workflows test for M1; wire into make test |  | DONE (2026-12-17) | tools/workflow-harness.mjs runs workflow scripts with stub agents; 13 node:test cases; M1, M4-M8 all killed (M5 re-checked by orchestrator); review MINOR, unrouted-label test tightened |
| 4.2 | Sweep Phases 2 and 3 (invariants via go test -overlay on tools/norman-state, comments on changed files) |  | ACTIVE | Started 2026-12-17 |
