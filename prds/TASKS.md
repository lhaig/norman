# Tasks

## Phase 1: Saved workflows — 5 tasks completed 2026-12-17 (see [TASKS-archive.md](TASKS-archive.md))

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
| 2.7 | Makefile: build into ~/.local/bin on install and install-codex, remove on uninstall, report in status, make test runs every Go module (FR-13) | [prd-lean-context.md](active/prd-lean-context.md) | TODO | needs: 2.2, 2.3, 2.4, 2.5, 2.6 |

## Phase 3: Use the CLI in the references

| # | Task | PRD | Status | Notes |
|---|------|-----|--------|-------|
| 3.1 | continue.md Steps 0, 1, 2, 4, 6.3, 7 call norman-state; SKILL.md names the CLI and the missing-binary rule, under 7.4 KB (FR-14) | [prd-lean-context.md](active/prd-lean-context.md) | TODO | needs: 1.4, 2.7 |
| 3.2 | plan.md, maintenance.md, verify.md, security.md use the CLI; state.md keeps formats only (FR-15) | [prd-lean-context.md](active/prd-lean-context.md) | TODO | needs: 3.1 |
| 3.3 | End-to-end check on a fixture prds/ in a scratch repo, measure bytes read before/after, update README | [prd-lean-context.md](active/prd-lean-context.md) | TODO | needs: 3.2 |
