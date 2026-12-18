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
| 7.1 | FR-1: promote an archive `# Phase N: Name` to `## Phase N: Name` in place when N is free or used only by the matching TASKS.md stub; no new number, no inserted heading | [prd-migrate-headings.md](active/prd-migrate-headings.md) | DONE (2026-12-18) | Archive "# Phase N: Name" promoted in place when N is free or held only by the matching TASKS.md stub (claimed once); advisor MINOR, all 3 test issues fixed by orchestrator; 7 mutations GUARDED, level-1 restriction kept per FR-1 (level-2 near miss with matching stub still renumbered, raised with user) |
| 7.2 | FR-2: leave `Phase N <words>: Name` headings unchanged and list them under needs a decision, suggesting a ### sub-section of Phase N | [prd-migrate-headings.md](active/prd-migrate-headings.md) | DONE (2026-12-18) | "Phase N <words>: Name" headings (archive sections with rows, level 1 or 2, and level-2 TASKS.md stubs) are left as written with one needs-a-decision entry suggesting a ### sub-section of Phase N; verify allows unphased rows only under such headings; advisor MINOR: orchestrator added a full heading-line comparison, removed two redundant checks in isHeld found by mutation, added a colon-in-name case and a shared migrateTwice test helper; 7 mutations GUARDED. Not covered: a level-1 TASKS.md stub of this form (consistent with the existing level-2-only stub handling) |
| 7.3 | FR-3: when an id is in TASKS.md (not DONE) and TASKS-archive.md, the decision says the archive copy is likely stale | [prd-migrate-headings.md](active/prd-migrate-headings.md) | DONE (2026-12-18) | A duplicate id with exactly one TASKS.md copy (not DONE after status mapping) and one archive copy gets "; the archive copy at TASKS-archive.md:M is likely stale"; other duplicates keep the old text; advisor PASS; orchestrator reworded a comment and added two cases (1+2 copies, both in archive with the first not DONE) for two surviving mutations; 7 mutations GUARDED |
| 7.4 | FR-4: never repair a row listed under needs a decision in the same run; after --apply a second dry run is a no-op and every stub links to an existing archive heading | [prd-migrate-headings.md](active/prd-migrate-headings.md) | TODO | needs: 7.3 |
