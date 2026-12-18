# PRD: norman-state migrate - older phase headings and duplicate hints

## Problem

Running `norman upgrade` on lhaig/qm (2026-12-18, norman-state 6dc79c0) turned up four problems in `norman-state migrate`. The code-span pipe bug was fixed in 4de789e. Three remain. None corrupts data silently: each shows in the dry run and can be fixed by hand before `--apply`. They do make migrate propose wrong changes that the user has to spot.

1. **H1 phase headings in TASKS-archive.md.** An archive heading `# Phase 13: Name` with a matching TASKS.md stub `## Phase 13: Name — ... (see [TASKS-archive.md](...))` is not recognised. The stub is a valid heading, so 13 is marked used (`numberHeadings`, migrate_plan.go:170-178). The archive heading then gets a new number from `alloc()` (migrate_plan.go:204-212). Because it is level 1, migrate inserts `## Phase 44: Phase 13: Name` below it (migrate_plan.go:348-351). Old work gets a high new number and the TASKS.md stub points at nothing.
2. **Non-numeric suffix after the phase number.** `## Phase 15 follow-up: Name`, present as a stub in TASKS.md and as a section in the archive, does not match `nearMissRe` (migrate_plan.go:58, needs `—`, `-`, `.` or `:` right after the number), so it is renumbered to Phase 47.
3. **Duplicate id hint.** A row id present both in TASKS.md and TASKS-archive.md is reported as `duplicate task id at ...` (migrate_plan.go:304) with no indication of which copy to drop.

## Functional requirements

- FR-1: A level-1 `# Phase N: Name` heading is promoted in place to `## Phase N: Name` when N is unused, or when the only other heading using N is a collapsed TASKS.md stub that names the same phase. It is not given a new number and no heading is inserted below it.
- FR-2: A heading of the form `Phase N <words>: Name` where `<words>` is not a separator (for example `Phase 15 follow-up: ...`) is listed under "needs a decision" and left unchanged, not renumbered. The decision text suggests making it a `###` sub-section of Phase N.
- FR-3: When a duplicate id appears once in TASKS.md and once in TASKS-archive.md, and the TASKS.md row is not DONE, the "needs a decision" entry says the archive copy is likely stale.
- FR-4: A row listed under "needs a decision" is never also repaired in the same run (guard against the class of bug fixed in 4de789e).

## Acceptance criteria

- Table-driven tests in `tools/norman-state/cmd_migrate_test.go` for each FR, built from the qm cases: archive `# Phase 13/14/15` with TASKS.md stubs; `## Phase 15 follow-up:` in both files; id 33.7 in both files with the TASKS.md copy TODO; a row with an unrecognised status and a repairable pipe.
- After applying, a second dry run reports "nothing to do" and every TASKS.md stub links to an existing archive heading.
- `go test ./...`, `go vet ./...` and `gosec ./...` pass in `tools/norman-state`.

## Source

Findings from the QM session's `norman upgrade` run on lhaig/qm (qm PR #85).
