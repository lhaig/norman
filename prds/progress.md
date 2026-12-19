# Progress

## 2026-12-17 — Plan created

- PRD: prds/backlog/prd-lean-context.md (saved workflows + norman-state CLI), 15 tasks in 3 phases.
- Decisions: workflows invoked by scriptPath (spike 1.1 checks run-by-name); make install builds the CLI into ~/.local/bin, no prose fallback; CLI v1 covers core loop, status, import helpers and maintenance.
- Deferred: Homebrew distribution (see PRD Future work).
- Baseline to beat (3.3): a continue session on Claude Code reads SKILL.md 6.9 KB + continue.md 13.7 KB + workflow.md 33.6 KB + state.md 4.1 KB before the first spawn.

## 2026-12-17 — 1.1 (spike) Workflow tool loading — DONE

- Run-by-name (`Workflow name: X`) does not see `~/.claude/workflows/`: a probe there failed with "Available: deep-research" (built-ins only). Project-level `.claude/workflows/` untested; this repo gitignores `**/.claude/` anyway. Probe file and folder removed.
- `scriptPath` to a file outside the project works (2.1 ran from a scratchpad copy of the continue script).
- `args` passed as a JSON object arrives as `object`. Keep the string normalisation for other harnesses.
- `log()` lines come back in the result's `logs` array, not in `journal.jsonl`.
- 1.5 dropped as a result.
- PATTERN: workflow - the haiku classifier implemented task 2.1 itself during the Classify stage (it wrote the whole module) before the advisor and worker ran. The classify prompt does not forbid edits. Follow-up: tell the classifier it must not create or edit files, or skip classification when the specialist is obvious (workflow.md already suggests this).

## 2026-12-17 — 2.1 norman-state parse/write layer — DONE

- Files: tools/norman-state/{main,lines,tasks,config,atomicfile}.go plus tests and testdata/ (real prds/TASKS.md and config.md copies, fixtures); maintenance.md gains the `security_max_reqs_per_prd` row (was in state.md, missing from the canonical table); .gitignore gains .deslop/ and the built binary.
- Tests: go test -race -cover 94.4%, go vet clean, gosec 0 issues (re-run by orchestrator).
- Advisor plan review: REVISE (the classifier's first draft broke round trip on config comment spacing); worker reworked to a lossless line-based model.
- Code review: MINOR. Improvement notes for later tasks:
  - Collapsed heading regex accepts only "tasks completed"; accept "task" for one-task phases (relevant to 2.4).
  - ParseConfig fails on any prose/bullet line in config.md; later commands must report that clearly or keep such lines verbatim (relevant to 2.6). A tab before `#` is not treated as a comment start.
  - WriteFileAtomic has no locking; read-modify-write commands should check the file is unchanged since it was read.
- PATTERN: go - Lossless line-based parsing: keep the raw text of every line, re-render only modified rows or entries; gives byte-identical round trip and single-line diffs by design.
- PATTERN: go - Atomic write via temp file in the same dir, with a package-level rename var for failure injection.
- PATTERN: go - Built Go binaries in new tool modules need a .gitignore entry.

## 2026-12-17 — 1.2 continue script as a saved file — DONE

- Files: norman/workflows/norman-continue.js, tools/check-workflows.mjs (+ .test.sh), Makefile test target, workflow.md (args shape documents per-task agentType/files/context/complexity; reference block kept byte-identical to the file and checked in make test).
- Tests: make test passes; a broken copy in norman/workflows/ fails make test.
- Review MINOR, notes for 1.4/2.7: the unknown-agent log line still says "classifier returned" on the agentType path; make test now needs node on PATH; the help text for `test` is stale.
- PATTERN: workflow - plain `node --check` rejects top-level return; parse-check Workflow scripts by stripping `export` and compiling with new AsyncFunction(...) without running them.
- PATTERN: docs - keep a doc reference block and its source file in sync with an awk-extract + diff step in make test.

## 2026-12-17 — 2.2, 2.3, 2.5, 2.6 norman-state commands — DONE (parallel batch + consolidation)

- Ran as one isolated batch with golang-pro passed directly (no classify stage). 2.3 was REJECTED once in review (flag-order bug, re-read check placement) and fixed in the fix round; all four ended MINOR.
- The four patches applied cleanly but did not build together (duplicate runCmd test helper) and carried four copies of repo/git discovery with different --dir meanings. A consolidation worker merged them into repo.go (gitRun is the only exec.Command; resolveRepo; gitMv; loadState; runReadCommand) and helpers_test.go; --dir now means the repo root for every command; LC_ALL=C on git. Also fixed review gaps: vacuous TestNextRealSnapshot assertion, added concurrent-change rollback test for start, path.Clean on both sides in RowsLinking, removed dead errUsage.
- A #nosec G204 added by the 2.2 worker without user approval was removed.
- Tests: go test -race ok, go vet clean, gofmt clean, make test ok. gosec: 13 findings, 0 nosec -- G204 + G702 on gitRun, and 11 G703 path-taint findings from --dir that appeared after consolidation (the parse helper now returns the flag value as a string, which the taint analysis follows). Tracked as 2.8.
- Deviations kept on purpose: block keeps an existing needs: clause after the note and refuses DONE rows; CollapsePhase moves prose under a phase into the archive along with the table (2.4 must account for this); new sections from upgrade are appended at the end, not in schema order.
- PATTERN: workflow - parallel tasks that each add a command duplicate repo discovery, git and test helpers; give the batch a shared repo.go and helpers_test.go up front.
- PATTERN: go - gosec taint analysis (G702/G703) follows a flag value returned from a helper but not one written through a *string; do not reshape code to dodge it.
- PATTERN: go - os.OpenRoot confines reads under a directory and is a real fix for G304/G703-style path findings.

## 2026-12-17 — 1.3 verify and secure scripts as saved files — DONE

- Files: norman/workflows/norman-verify.js (assembled from the Mode 5 fragments: one `const A`, adversarial when `A.verifyRigor === 'adversarial'`, anything else runs single), norman/workflows/norman-secure.js (byte-identical to the Mode 10 block). make test parses all three; a broken copy fails it.
- Review MINOR. For 1.4: (a) pre-existing bug in secure's edgecases lens: `ask` is single-quoted and contains `${A.states}`, so it is never interpolated -- needs backticks, fix in file and doc together; (b) document the verify rigor selection rule (unknown values fall back to single silently).

## 2026-12-17 — 2.8 gosec findings — DONE

- User decision: os.Root for state-file I/O plus exactly one `#nosec G204 G702` with a reason on gitRun.
- Files: repo.go (stateDir holding an *os.Root at prds/; resolveRepo resolves --dir through `git rev-parse --show-toplevel` and opens prds/ from git's answer), atomicfile.go (WriteFileAtomic on an *os.Root, O_EXCL random temp names, symlink resolution confined to the root), all commands threaded through it; escape_test.go.
- Orchestrator follow-up: the last finding (G703 on os.Stat of the raw --dir) was removed by dropping the redundant stat -- git's chdir already fails on a missing dir; gitRun now returns the underlying error when git never ran, and resolveRepo maps ErrNotExist/ENOTDIR to "directory X does not exist". Renamed a misnamed escape test (it exercises block).
- Tests: go test -race ok, go vet ok, gofmt clean, make test ok; gosec Issues 0, Nosec 1.
- Accepted limitation (in code comments): the Lstat checks before `git mv` are advisory; a symlink swapped in between is not prevented, since git mv acts by path.
- PATTERN: go - a value check that duplicates what the next syscall already does (stat before chdir) is just extra taint surface; let the real operation fail and map its error.

## 2026-12-17 — 1.4 workflow.md as a calling contract — DONE

- workflow.md 34404 -> 7720 bytes: per script (continue, verify, secure) the scriptPath, args contract, result shape (field names from the scripts' schemas) and after-return handling; no script bodies. continue.md, verify.md, security.md and the SKILL.md harness row now say: call Workflow with scriptPath = absolute path of workflows/norman-<name>.js, do not read the script. Codex numbered steps untouched. SKILL.md 6995 bytes.
- Fixes folded in: secure edgecases lens now interpolates ${A.states}; continue's unknown-agent log names its source (args vs classifier); verify rigor rule documented (only 'adversarial' selects it); Makefile awk+diff line removed, tools/check-workflow-docs.test.sh added to make test, help text updated.
- Review PASS. Nit: the make test help text does not mention check-workflow-docs.

## 2026-12-17 — 2.4 norman-state done — DONE

- cmd_done.go: DONE (date) + note; PRD active/ -> done/ only when no other open row links it, links rewritten in every row; collapse via CollapsePhase when the phase is all DONE (singular "1 task completed" now parses and renders); progress.md entry with patterns; JSON {id,status,prdMoved,prdPath,collapsed,phase}. Write order git mv, archive, TASKS.md, progress.md, each undone on failure.
- Orchestrator follow-up from review: a row whose active/ PRD file is missing was impossible to complete (the move failed late); done now refuses up front with "PRD ... is missing; restore it or fix the link". Test added.
- Tests: go test -race ok; gosec Issues 0, Nosec 1; make test ok.
- Open review notes (MINOR): the archive is not re-checked after the git mv (TASKS.md is); TestDoneAllowsBlockedAndPartial's final assertion is loose; TestDoneUndoesMoveWhenTasksChangeMidRun does not assert done/ is removed in that path.

## 2026-12-17 — 2.7 Makefile: build into ~/.local/bin on install and install-codex, remove on uninstall, report in status, make test runs every Go module (FR-13) — DONE

- make install/install-codex build norman-state into BIN_DIR (~/.local/bin), uninstall removes only our binary (go version -m), status reports it, make test runs every tools/ module; version subcommand; review MINOR
- PATTERN: make - identify an installed Go binary with go version -m and its module path instead of executing it
- Orchestrator follow-up: the marker check was written twice (uninstall and status); now one NS_IS_OURS variable. deslop on the diff: 0 clusters. Verified in a temp HOME: install -> [ok] with version, uninstall -> removed, second status -> [miss], a foreign executable named norman-state is kept.

## 2026-12-17 — Sweep of Phase 1 (invariants + comments)

- Invariants: 8 mutations in a throwaway worktree; 3 killed, 5 survived. Survivors: M1 check-workflows only fails on the last file (multi-file run not tested); M4 unknown agent accepted unvalidated; M5 DONE without test evidence accepted; M6 twice-rejected work reported DONE; M7 verify never selects adversarial; M8 secure stops interpolating states. M4-M8 survive because nothing executes workflow script logic -- make test only parses them. Awaiting user decision on which are worth a test (a stub-agent harness would cover M4-M8).
- Comments: norman-continue.js 16-line classification block compressed to 6 lines; stale SKILL.md step references now point at continue.md.

## 2026-12-17 — 3.1 continue.md Steps 0, 1, 2, 4, 6.3, 7 call norman-state; SKILL.md names the CLI and the missing-binary rule, under 7.4 KB (FR-14) — DONE

- continue.md Steps 0,1,2,4,6.3,7 and the FAILED/REJECTED paths call norman-state; SKILL.md names the CLI and the make install rule (7209 B); review MINOR, follow-ups fixed by orchestrator

## 2026-12-17 — 3.2 plan.md, maintenance.md, verify.md, security.md use the CLI; state.md keeps formats only (FR-15) — DONE

- plan/maintenance/verify/security use add-phase, import-prd, prune, upgrade; state.md formats only (4363 -> 3530 B); review MINOR, follow-ups fixed by orchestrator
- PATTERN: docs - tie a doc table to the code that mirrors it with a test that parses the doc, not a diff against git HEAD
- Orchestrator follow-ups for 3.1/3.2: Step 6.2 twice-REJECTED path now calls `norman-state block`; note quoting says how to embed a single quote; plan.md Mode 3 says to copy an outside PRD into prds/research/ first; the reference-wiring test moved to tools/ and runs in make test (dead assertions and a fragile diff-against-HEAD check removed); new Go test schema_doc_test.go keeps config.go's schema and the maintenance.md table in step (mutation-checked: changing a default in the doc fails it).
- Note: continue.md grew 13828 -> 14116 B (CLI calls replaced prose but added the resume/start rules and JSON field names). The saving is in what a session no longer reads (TASKS.md, state.md procedures, workflow scripts); 3.3 measures it.

## 2026-12-17 — 3.3 End-to-end check on a fixture prds/ in a scratch repo, measure bytes read before/after, update README — DONE

- e2e golden test add-phase -> start -> done (collapse) -> next; README documents norman-state, workflows/ and the 58% measurement; e2e found start failing without prds/active/ (fixed, shared ensureDir with cleanup); review MINOR
- PATTERN: testing - an end-to-end test from an empty prds/ found what unit tests on committed fixtures could not: a fresh clone has no empty active/ dir

## 2026-12-17 — Session summary

- All 16 tasks done (1.5 dropped by the spike; 2.8 added for gosec). PRD moved to prds/done/ by `norman-state done`, which also collapsed Phases 2 and 3 itself.
- Measured: fixed overhead of a Claude Code continue session ~68.6 KB (~17k tokens) -> ~29 KB (~7k tokens), 58% less. continue.md itself did not shrink; the saving is in workflow.md (34 -> 7.7 KB), the script no longer re-emitted (10.3 KB), state.md and TASKS.md no longer read.
- Open, awaiting user: tests for the Phase 1 sweep survivors (M1 two-file checker test; M4-M8 need a stub-agent harness for the workflow scripts); sweep of Phases 2 and 3 (sweep_mode offer).

## 2026-12-17 — 4.1 Stub-agent test harness for norman/workflows/*.js plus tests that kill sweep survivors M4-M8, and a two-file check-workflows test for M1; wire into make test — DONE

- tools/workflow-harness.mjs runs workflow scripts with stub agents; 13 node:test cases; M1, M4-M8 all killed (M5 re-checked by orchestrator); review MINOR, unrouted-label test tightened
- PATTERN: testing - workflow scripts become testable by compiling them as an AsyncFunction body with stubbed agent/pipeline/parallel/log and routing agent() by label

## 2026-12-17 — 4.2 Sweep Phases 2 and 3 (invariants via go test -overlay on tools/norman-state, comments on changed files) — DONE

- Sweep of Phases 2-3: 44 invariants, 28 guarded, 14 confirmed unguarded, 2 refuted (os.Root makes the symlink-escape check defence in depth; gitMv only ever gets absolute paths). Comments: no stale scaffolding; long blocks are contracts and output formats, kept
- PATTERN: sweep - an overlay driver ran 44 exact-match breaks in minutes; agents were spent only on enumeration and on refuting the 16 survivors
- PATTERN: testing - compare-before-write rechecks need a seam between read and write; a test that makes the write fail cannot tell whether the recheck ran
- Confirmed unguarded (awaiting user decision on which get tests):
  - high: done does not re-check TASKS-archive.md/progress.md (unchangedFile; archive pre-write check; progress re-check); prune overwrites an archive that appeared mid-run; start's post-move TASKS.md re-check (existing test forces the save to fail, so it cannot tell).
  - medium: upgrade --apply re-check; add-phase accepts a prd outside the four folders (e.g. config.md), a directory as prd, input over maxPhaseInput; import-prd accepts nested names (sub/n.md) and a symlinked source; next treats... only-DONE rule untested for PARTIAL; config-check accepts an empty project key.
  - low: WriteFileAtomic absolute-symlink refusal (writes inside prds/ to the wrong file instead of erroring).
- Refuted: symlink-escape (os.Root still refuses; only the message changes); gitMv absolute-path check (all callers pass absolute paths).

## 2026-12-17 — 5.1 Concurrency re-check tests: test seam between read and write in done, prune, start and upgrade; tests for the 6 confirmed re-check gaps — DONE

- testHook seam (no-op in production) at five named points; tests change a state file between read and recheck; breaks 1-6 killed (orchestrator re-ran all via overlay)
- PATTERN: testing - a named-point testHook var lets a test change files between a command's read and its compare-before-write recheck

## 2026-12-17 — 5.2 Input validation tests: add-phase prd folder, directory prd, input limit; import-prd nested name and symlink source; next with a PARTIAL dependency; config-check empty project key — DONE

- Tests only: add-phase prd folder/directory/input limit, import-prd nested and symlinked names, next PARTIAL dependency, empty project keys; breaks 7-13 killed

## 2026-12-17 — 6.1 Read old TASKS.md layouts in place: header-driven columns, folded stray pipes, short rows, Needs column, warning for task tables outside a phase — DONE

- Header-driven parser: 4/5/6-column tables, folded pipes, short rows, Needs column, non-numeric ids, non-task tables ignored, unphased rows warned; orchestrator fixed Needs non-id values and fenced # headings. status and next exit 0 on all 32 local projects, read-only
- PATTERN: norman-state - real TASKS.md files drift far from the template; parse by each table's header and warn, never assume a fixed column count

## 2026-12-17 — 6.2 norman-state migrate: dry run and --apply to bring old prds/ to the current layout; norman upgrade runs it before config — DONE

- norman-state migrate: dry run, --diff, --apply with compare-before-write (migrate.before-recheck); canonical 5-col tables, phases for unphased headings, status mapping with 'was:' in Notes, needs-a-decision list. Orchestrator re-ran on fresh copies of all 32 projects: all rc=0, no warnings, task ids unchanged, second run no-op. Deviations: unreadable config.md is skipped with a note; extra cells in a table without Notes fold into the new Notes; 'DONE <extra>' left as is (parses as DONE); plain integer ids in a Needs column go to needs-text
- PATTERN: norman-state - migrate verifies its own output (re-parse, 5 cells, same ids) before writing; keep that self-check for any rewriting command

## 2026-12-17 — 6.3 Binary check: make norman-state target; skill compares norman-state version with the repo and prints the build command when missing or stale — DONE

- make norman-state target; norman/scripts/check-norman-state.sh (missing / not on PATH / no version / stale vs last tools/norman-state commit -> prints build command, exit 1; no git checkout -> note, exit 0); SKILL.md and continue.md call it before the first norman-state call; tools/check-norman-state.test.sh (17 cases, 4 mutations guarded)
- PATTERN: tooling - compare the binary against the last commit that touched its source (merge-base --is-ancestor), not the repo HEAD, so doc-only pulls do not force a rebuild

## 2026-12-18 - fix: config.md free text (corrects a 6.2 deviation)
- 6.2 skipped the whole config step when config.md had free text, and upgrade and config-check errored; that blocked upgrades on 11 of 32 projects. ParseConfig now keeps non key: value lines (prose, indented lines, code blocks) as text and reports them as "kept as text"; "- key: value" list lines count as keys (deal-flow writes its settings that way, so they would otherwise have been added twice). Dry-run upgrade on all 30 projects with a config.md: rc=0, files unchanged, no key added that already exists in some form. 11 mutations of the new rules all GUARDED.
- PATTERN: parsing - when reading a hand-edited file, keep lines you do not understand as written and report them; never fail or skip the whole file over one line

## 2026-12-18 - fix: "|" inside a code span in an older task row
- A row with an unescaped "|" inside backticks in its Task cell had too many cells; migrate folded the overflow into Notes, shifting PRD and Status (qm 34.4 was fixed by hand; deal-flow 4.1 and conary 5.9a were pending). The table scanner now retries such a row with pipes inside code spans read as text, and takes that split when it has no fewer cells than the header; migrate writes them as "\|" and reports 'escaped "|" inside a code span'. A last-column Notes cell keeps its raw text in the reader, so start/done still leave old Notes pipes as written. Dry run on all 32 projects: only deal-flow 4.1 and conary 5.9a change, each losing a false decision; --apply on copies: second run no-op, no warnings. 8 mutations GUARDED.
- Check of the six projects upgraded 2026-12-18 (bongo, nectvia, adsysop, havencast, boathouse, qm): no task ids lost, no duplicate ids, no config.md lines removed, migrate no-op, no status warnings; hand-resolved decisions keep the original text as 'was: ...'.

## 2026-12-18 — 7.1 FR-1: promote an archive `# Phase N: Name` to `## Phase N: Name` in place when N is free or used only by the matching TASKS.md stub; no new number, no inserted heading — DONE

- Archive "# Phase N: Name" promoted in place when N is free or held only by the matching TASKS.md stub (claimed once); advisor MINOR, all 3 test issues fixed by orchestrator; 7 mutations GUARDED, level-1 restriction kept per FR-1 (level-2 near miss with matching stub still renumbered, raised with user)
- PATTERN: norman-state - numberHeadings tracks a held count and stub name per number; extend that map for new heading-number rules instead of adding parallel bookkeeping
- PATTERN: testing - gate table-test assertions on explicit boolean fields, never on substrings of the case name

## 2026-12-18 - follow-up to 7.1: level-2 near miss with a matching stub
- The user chose to fix this now. A level-2 near miss such as "## Phase 13 — A" whose number is held only by the matching TASKS.md stub keeps that number ("## Phase 13: A"), instead of becoming "## Phase 21: Phase 13 — A". Only level-1 headings use the "promoted in place" report line. 9 mutations of the 7.1 rules, all GUARDED.

## 2026-12-18 — 7.2 FR-2: leave `Phase N <words>: Name` headings unchanged and list them under needs a decision, suggesting a ### sub-section of Phase N — DONE

- "Phase N <words>: Name" headings (archive sections with rows, level 1 or 2, and level-2 TASKS.md stubs) are left as written with one needs-a-decision entry suggesting a ### sub-section of Phase N; verify allows unphased rows only under such headings; advisor MINOR: orchestrator added a full heading-line comparison, removed two redundant checks in isHeld found by mutation, added a colon-in-name case and a shared migrateTwice test helper; 7 mutations GUARDED. Not covered: a level-1 TASKS.md stub of this form (consistent with the existing level-2-only stub handling)
- PATTERN: testing - a mutation that survives because another check covers the same case points at a redundant check; remove one so each rule is guarded on its own

## 2026-12-18 — 7.3 FR-3: when an id is in TASKS.md (not DONE) and TASKS-archive.md, the decision says the archive copy is likely stale — DONE

- A duplicate id with exactly one TASKS.md copy (not DONE after status mapping) and one archive copy gets "; the archive copy at TASKS-archive.md:M is likely stale"; other duplicates keep the old text; advisor PASS; orchestrator reworded a comment and added two cases (1+2 copies, both in archive with the first not DONE) for two surviving mutations; 7 mutations GUARDED

## 2026-12-18 — 7.4 FR-4: never repair a row listed under needs a decision in the same run; after --apply a second dry run is a no-op and every stub links to an existing archive heading — DONE

- Rows with a decision (unrecognised status, duplicate id) are never repaired: kept byte-identical in canonical tables (verify exempts them by exact text), or only moved into the canonical columns in a converted table, with the decision saying so; migrate refuses with the line number only when a converted decision row has extra cells it would have to fold. Golden test checks every collapsed stub links to an archive phase and apply+dry run is a no-op. Advisor MINOR: orchestrator narrowed the refusal (one extra cell in a table without Notes moves as written), kept Notes raw when Needs moves in, added 4 cases, merged duplicated test and report code. All 31 phase 7 mutations GUARDED; dry run on all 31 projects rc=0, no project reaches the refusal
- PATTERN: tooling - when code is renamed, re-check that each saved mutation still matches the source; a break that matches nothing passes and reads as SURVIVED
- PATTERN: norman-state - a row that needs a decision is never also repaired; keep it as written, or only move its cells into the canonical columns, and say so in the decision
- Sweep of Phase 7 (done during the tasks): invariants, 31 overlay mutations across the four tasks and the level-2 follow-up, all GUARDED; comments, one FR-4 citation removed from a test comment, no other task or phase references in the changed code.
- Behaviour notes for upgrades: intent's "## Phase 48 & 53: ..." heading is now kept and listed as a decision instead of being renumbered; testdata short/want row 1.2 is no longer padded (it is a decision row).

## 2026-12-19 — 8.1 migrate adds .gitkeep to the four prds/ folders; start, done and import-prd add it when they create a folder; plan.md, maintenance.md and state.md say so — DONE

- migrate adds an empty .gitkeep to research/backlog/active/done when missing (a folder without one is a change); start, done and import-prd add it when they create a folder; rollbacks remove .gitkeep before the folder; docs in plan.md, maintenance.md, state.md
- PATTERN: norman-state - a rollback that removes a folder it created must remove that folder's .gitkeep first, or Remove fails silently and leaves the folder
