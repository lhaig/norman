# Tasks Archive

## Phase 1: Saved workflows

| # | Task | PRD | Status | Notes |
|---|------|-----|--------|-------|
| 1.1 | (spike) Check how the Workflow tool loads saved scripts: run-by-name from ~/.claude/workflows/, scriptPath outside the project, args as object vs string; record in progress.md | [prd-lean-context.md](active/prd-lean-context.md) | DONE (2026-12-17) | Run-by-name ignores ~/.claude/workflows; scriptPath outside the project works; object args arrive as object |
| 1.2 | Move the continue pipeline script into norman/workflows/norman-continue.js; add a no-edits rule to the classify prompt and skip classify when a task names its agent type; add a parse check to make test (FR-1, FR-2) | [prd-lean-context.md](active/prd-lean-context.md) | DONE (2026-12-17) | norman/workflows/norman-continue.js + check-workflows parse check in make test; classifier no-edits rule and per-task agentType skip; review MINOR |
| 1.3 | Move the verify (both rigor modes) and secure scripts into norman-verify.js and norman-secure.js (FR-1) | [prd-lean-context.md](active/prd-lean-context.md) | DONE (2026-12-17) | norman-verify.js (rigor via args.verifyRigor, default single) and norman-secure.js (byte-identical to workflow.md); review MINOR |
| 1.4 | Cut workflow.md to the args contract, result shapes and after-return steps; point continue.md, verify.md, security.md and the SKILL.md harness table at scriptPath (FR-3, FR-4) | [prd-lean-context.md](active/prd-lean-context.md) | DONE (2026-12-17) | workflow.md 34404 -> 7720 B, calling contract only; references call scriptPath; secure ${A.states} fixed; review PASS |
| 1.5 | If the 1.1 spike shows run-by-name works, link the scripts into ~/.claude/workflows/ in make install/uninstall/status; otherwise drop this task | [prd-lean-context.md](active/prd-lean-context.md) | DONE (2026-12-17) | Dropped per 1.1: run-by-name does not load user-level scripts |

## Phase 2: norman-state CLI

| # | Task | PRD | Status | Notes |
|---|------|-----|--------|-------|
| 2.1 | Parse and write TASKS.md, TASKS-archive.md and config.md with byte-for-byte round trip and canonical defaults (FR-5) | [prd-lean-context.md](active/prd-lean-context.md) | DONE (2026-12-17) | Lossless line-based model, FindTask, config Validate, WriteFileAtomic; review MINOR |
| 2.2 | status and next with --json, needs: dependencies resolved through the archive (FR-6) | [prd-lean-context.md](active/prd-lean-context.md) | DONE (2026-12-17) | status, next (--json); --dir = repo root after consolidation; review MINOR |
| 2.3 | start N (ACTIVE, git mv backlog -> active, links) and block N --note (FR-7, FR-8, FR-12) | [prd-lean-context.md](active/prd-lean-context.md) | DONE (2026-12-17) | start, block; PRD move with rollback; review REJECT then fixed, MINOR |
| 2.4 | done N: row update, PRD to done/, phase collapse into the archive, progress.md append, collapsed flag in JSON output (FR-9, FR-12) | [prd-lean-context.md](active/prd-lean-context.md) | DONE (2026-12-17) | done with PRD move, phase collapse, progress append, full rollback; refuses a missing PRD; review MINOR |
| 2.5 | add-phase (JSON on stdin) and import-prd (git mv research -> backlog) (FR-10) | [prd-lean-context.md](active/prd-lean-context.md) | DONE (2026-12-17) | add-phase, import-prd; review MINOR |
| 2.6 | config-check, upgrade [--apply] and prune (FR-11) | [prd-lean-context.md](active/prd-lean-context.md) | DONE (2026-12-17) | config-check, upgrade, prune; CollapsePhase reusable by 2.4; review MINOR |
| 2.8 | Resolve gosec findings in tools/norman-state (G204/G702 on the shared git runner, 11x G703 path taint from --dir) per user decision; no suppression without approval | [prd-lean-context.md](active/prd-lean-context.md) | DONE (2026-12-17) | State I/O through os.Root at prds/; one approved #nosec G204 G702 on gitRun; raw --dir stat removed; gosec 0 issues |
| 2.7 | Makefile: build into ~/.local/bin on install and install-codex, remove on uninstall, report in status, make test runs every Go module (FR-13) | [prd-lean-context.md](active/prd-lean-context.md) | DONE (2026-12-17) | make install/install-codex build norman-state into BIN_DIR (~/.local/bin), uninstall removes only our binary (go version -m), status reports it, make test runs every tools/ module; version subcommand; review MINOR |

## Phase 3: Use the CLI in the references

| # | Task | PRD | Status | Notes |
|---|------|-----|--------|-------|
| 3.1 | continue.md Steps 0, 1, 2, 4, 6.3, 7 call norman-state; SKILL.md names the CLI and the missing-binary rule, under 7.4 KB (FR-14) | [prd-lean-context.md](done/prd-lean-context.md) | DONE (2026-12-17) | continue.md Steps 0,1,2,4,6.3,7 and the FAILED/REJECTED paths call norman-state; SKILL.md names the CLI and the make install rule (7209 B); review MINOR, follow-ups fixed by orchestrator |
| 3.2 | plan.md, maintenance.md, verify.md, security.md use the CLI; state.md keeps formats only (FR-15) | [prd-lean-context.md](done/prd-lean-context.md) | DONE (2026-12-17) | plan/maintenance/verify/security use add-phase, import-prd, prune, upgrade; state.md formats only (4363 -> 3530 B); review MINOR, follow-ups fixed by orchestrator |
| 3.3 | End-to-end check on a fixture prds/ in a scratch repo, measure bytes read before/after, update README | [prd-lean-context.md](done/prd-lean-context.md) | DONE (2026-12-17) | e2e golden test add-phase -> start -> done (collapse) -> next; README documents norman-state, workflows/ and the 58% measurement; e2e found start failing without prds/active/ (fixed, shared ensureDir with cleanup); review MINOR |

## Phase 4: Coverage follow-ups

| # | Task | PRD | Status | Notes |
|---|------|-----|--------|-------|
| 4.1 | Stub-agent test harness for norman/workflows/*.js plus tests that kill sweep survivors M4-M8, and a two-file check-workflows test for M1; wire into make test |  | DONE (2026-12-17) | tools/workflow-harness.mjs runs workflow scripts with stub agents; 13 node:test cases; M1, M4-M8 all killed (M5 re-checked by orchestrator); review MINOR, unrouted-label test tightened |
| 4.2 | Sweep Phases 2 and 3 (invariants via go test -overlay on tools/norman-state, comments on changed files) |  | DONE (2026-12-17) | Sweep of Phases 2-3: 44 invariants, 28 guarded, 14 confirmed unguarded, 2 refuted (os.Root makes the symlink-escape check defence in depth; gitMv only ever gets absolute paths). Comments: no stale scaffolding; long blocks are contracts and output formats, kept |

## Phase 5: Close sweep gaps

| # | Task | PRD | Status | Notes |
|---|------|-----|--------|-------|
| 5.1 | Concurrency re-check tests: test seam between read and write in done, prune, start and upgrade; tests for the 6 confirmed re-check gaps |  | DONE (2026-12-17) | testHook seam (no-op in production) at five named points; tests change a state file between read and recheck; breaks 1-6 killed (orchestrator re-ran all via overlay) |
| 5.2 | Input validation tests: add-phase prd folder, directory prd, input limit; import-prd nested name and symlink source; next with a PARTIAL dependency; config-check empty project key |  | DONE (2026-12-17) | Tests only: add-phase prd folder/directory/input limit, import-prd nested and symlinked names, next PARTIAL dependency, empty project keys; breaks 7-13 killed |

## Phase 6: Older projects

| # | Task | PRD | Status | Notes |
|---|------|-----|--------|-------|
| 6.1 | Read old TASKS.md layouts in place: header-driven columns, folded stray pipes, short rows, Needs column, warning for task tables outside a phase |  | DONE (2026-12-17) | Header-driven parser: 4/5/6-column tables, folded pipes, short rows, Needs column, non-numeric ids, non-task tables ignored, unphased rows warned; orchestrator fixed Needs non-id values and fenced # headings. status and next exit 0 on all 32 local projects, read-only |
| 6.2 | norman-state migrate: dry run and --apply to bring old prds/ to the current layout; norman upgrade runs it before config |  | DONE (2026-12-17) | norman-state migrate: dry run, --diff, --apply with compare-before-write (migrate.before-recheck); canonical 5-col tables, phases for unphased headings, status mapping with 'was:' in Notes, needs-a-decision list. Orchestrator re-ran on fresh copies of all 32 projects: all rc=0, no warnings, task ids unchanged, second run no-op. Deviations: unreadable config.md is skipped with a note; extra cells in a table without Notes fold into the new Notes; 'DONE <extra>' left as is (parses as DONE); plain integer ids in a Needs column go to needs-text |
| 6.3 | Binary check: make norman-state target; skill compares norman-state version with the repo and prints the build command when missing or stale |  | DONE (2026-12-17) | make norman-state target; norman/scripts/check-norman-state.sh (missing / not on PATH / no version / stale vs last tools/norman-state commit -> prints build command, exit 1; no git checkout -> note, exit 0); SKILL.md and continue.md call it before the first norman-state call; tools/check-norman-state.test.sh (17 cases, 4 mutations guarded) |

## Phase 7: Migrate older phase headings and duplicate hints

| # | Task | PRD | Status | Notes |
|---|------|-----|--------|-------|
| 7.1 | FR-1: promote an archive `# Phase N: Name` to `## Phase N: Name` in place when N is free or used only by the matching TASKS.md stub; no new number, no inserted heading | [prd-migrate-headings.md](done/prd-migrate-headings.md) | DONE (2026-12-18) | Archive "# Phase N: Name" promoted in place when N is free or held only by the matching TASKS.md stub (claimed once); advisor MINOR, all 3 test issues fixed by orchestrator; 7 mutations GUARDED, level-1 restriction kept per FR-1 (level-2 near miss with matching stub still renumbered, raised with user) |
| 7.2 | FR-2: leave `Phase N <words>: Name` headings unchanged and list them under needs a decision, suggesting a ### sub-section of Phase N | [prd-migrate-headings.md](done/prd-migrate-headings.md) | DONE (2026-12-18) | "Phase N <words>: Name" headings (archive sections with rows, level 1 or 2, and level-2 TASKS.md stubs) are left as written with one needs-a-decision entry suggesting a ### sub-section of Phase N; verify allows unphased rows only under such headings; advisor MINOR: orchestrator added a full heading-line comparison, removed two redundant checks in isHeld found by mutation, added a colon-in-name case and a shared migrateTwice test helper; 7 mutations GUARDED. Not covered: a level-1 TASKS.md stub of this form (consistent with the existing level-2-only stub handling) |
| 7.3 | FR-3: when an id is in TASKS.md (not DONE) and TASKS-archive.md, the decision says the archive copy is likely stale | [prd-migrate-headings.md](done/prd-migrate-headings.md) | DONE (2026-12-18) | A duplicate id with exactly one TASKS.md copy (not DONE after status mapping) and one archive copy gets "; the archive copy at TASKS-archive.md:M is likely stale"; other duplicates keep the old text; advisor PASS; orchestrator reworded a comment and added two cases (1+2 copies, both in archive with the first not DONE) for two surviving mutations; 7 mutations GUARDED |
| 7.4 | FR-4: never repair a row listed under needs a decision in the same run; after --apply a second dry run is a no-op and every stub links to an existing archive heading | [prd-migrate-headings.md](done/prd-migrate-headings.md) | DONE (2026-12-18) | Rows with a decision (unrecognised status, duplicate id) are never repaired: kept byte-identical in canonical tables (verify exempts them by exact text), or only moved into the canonical columns in a converted table, with the decision saying so; migrate refuses with the line number only when a converted decision row has extra cells it would have to fold. Golden test checks every collapsed stub links to an archive phase and apply+dry run is a no-op. Advisor MINOR: orchestrator narrowed the refusal (one extra cell in a table without Notes moves as written), kept Notes raw when Needs moves in, added 4 cases, merged duplicated test and report code. All 31 phase 7 mutations GUARDED; dry run on all 31 projects rc=0, no project reaches the refusal |

## Phase 8: Keep prds/ folders in git

| # | Task | PRD | Status | Notes |
|---|------|-----|--------|-------|
| 8.1 | migrate adds .gitkeep to the four prds/ folders; start, done and import-prd add it when they create a folder; plan.md, maintenance.md and state.md say so | [prd-gitkeep.md](done/prd-gitkeep.md) | DONE (2026-12-19) | migrate adds an empty .gitkeep to research/backlog/active/done when missing (a folder without one is a change); start, done and import-prd add it when they create a folder; rollbacks remove .gitkeep before the folder; docs in plan.md, maintenance.md, state.md |
