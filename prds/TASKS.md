# Tasks

## Phase 1: Saved workflows — 5 tasks completed 2026-12-17 (see [TASKS-archive.md](TASKS-archive.md))

## Phase 2: norman-state CLI — 8 tasks completed 2026-12-17 (see [TASKS-archive.md](TASKS-archive.md))

## Phase 3: Use the CLI in the references — 3 tasks completed 2026-12-17 (see [TASKS-archive.md](TASKS-archive.md))

## Phase 4: Coverage follow-ups — 2 tasks completed 2026-12-17 (see [TASKS-archive.md](TASKS-archive.md))

## Phase 5: Close sweep gaps — 2 tasks completed 2026-12-17 (see [TASKS-archive.md](TASKS-archive.md))

## Phase 6: Older projects — 3 tasks completed 2026-12-17 (see [TASKS-archive.md](TASKS-archive.md))

## Phase 7: Migrate older phase headings and duplicate hints

| # | Task | PRD | Status | Notes |
|---|------|-----|--------|-------|
| 7.1 | FR-1: promote an archive `# Phase N: Name` to `## Phase N: Name` in place when N is free or used only by the matching TASKS.md stub; no new number, no inserted heading | [prd-migrate-headings.md](backlog/prd-migrate-headings.md) | TODO |  |
| 7.2 | FR-2: leave `Phase N <words>: Name` headings unchanged and list them under needs a decision, suggesting a ### sub-section of Phase N | [prd-migrate-headings.md](backlog/prd-migrate-headings.md) | TODO | needs: 7.1 |
| 7.3 | FR-3: when an id is in TASKS.md (not DONE) and TASKS-archive.md, the decision says the archive copy is likely stale | [prd-migrate-headings.md](backlog/prd-migrate-headings.md) | TODO | needs: 7.2 |
| 7.4 | FR-4: never repair a row listed under needs a decision in the same run; after --apply a second dry run is a no-op and every stub links to an existing archive heading | [prd-migrate-headings.md](backlog/prd-migrate-headings.md) | TODO | needs: 7.3 |
