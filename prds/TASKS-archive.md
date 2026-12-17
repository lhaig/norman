# Tasks Archive

## Phase 1: Saved workflows

| # | Task | PRD | Status | Notes |
|---|------|-----|--------|-------|
| 1.1 | (spike) Check how the Workflow tool loads saved scripts: run-by-name from ~/.claude/workflows/, scriptPath outside the project, args as object vs string; record in progress.md | [prd-lean-context.md](active/prd-lean-context.md) | DONE (2026-12-17) | Run-by-name ignores ~/.claude/workflows; scriptPath outside the project works; object args arrive as object |
| 1.2 | Move the continue pipeline script into norman/workflows/norman-continue.js; add a no-edits rule to the classify prompt and skip classify when a task names its agent type; add a parse check to make test (FR-1, FR-2) | [prd-lean-context.md](active/prd-lean-context.md) | DONE (2026-12-17) | norman/workflows/norman-continue.js + check-workflows parse check in make test; classifier no-edits rule and per-task agentType skip; review MINOR |
| 1.3 | Move the verify (both rigor modes) and secure scripts into norman-verify.js and norman-secure.js (FR-1) | [prd-lean-context.md](active/prd-lean-context.md) | DONE (2026-12-17) | norman-verify.js (rigor via args.verifyRigor, default single) and norman-secure.js (byte-identical to workflow.md); review MINOR |
| 1.4 | Cut workflow.md to the args contract, result shapes and after-return steps; point continue.md, verify.md, security.md and the SKILL.md harness table at scriptPath (FR-3, FR-4) | [prd-lean-context.md](active/prd-lean-context.md) | DONE (2026-12-17) | workflow.md 34404 -> 7720 B, calling contract only; references call scriptPath; secure ${A.states} fixed; review PASS |
| 1.5 | If the 1.1 spike shows run-by-name works, link the scripts into ~/.claude/workflows/ in make install/uninstall/status; otherwise drop this task | [prd-lean-context.md](active/prd-lean-context.md) | DONE (2026-12-17) | Dropped per 1.1: run-by-name does not load user-level scripts |
