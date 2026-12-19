# Verification

## 2026-12-19: prd-lean-context.md (Phases 1-6) and prd-migrate-headings.md (Phase 7)

Rigor: single (one opus verifier per requirement). Result: 23 PASS, 0 PARTIAL, 0 FAIL.

| Requirement | Verdict |
|-------------|---------|
| LC-FR-1 workflow scripts in norman/workflows/, args normalised | PASS |
| LC-FR-2 make test parses every workflow script | PASS |
| LC-FR-3 workflow.md holds only the contract | PASS |
| LC-FR-4 references call the Workflow tool by scriptPath | PASS |
| LC-FR-5 byte-for-byte round trip, canonical config defaults | PASS |
| LC-FR-6 status and next, --json, needs: through the archive | PASS |
| LC-FR-7 start: ACTIVE, git mv, shared PRD moved once | PASS |
| LC-FR-8 block | PASS |
| LC-FR-9 done: PRD move, collapse, progress entry, collapsed flag | PASS |
| LC-FR-10 add-phase and import-prd | PASS |
| LC-FR-11 config-check, upgrade, prune | PASS |
| LC-FR-12 refuses outside git or without prds/, atomic writes, never commits | PASS |
| LC-FR-13 Makefile install, uninstall, status, test | PASS |
| LC-FR-14 continue.md uses the CLI; SKILL.md 7305 bytes (limit 7577) | PASS |
| LC-FR-15 plan, maintenance, verify, security use the CLI | PASS |
| LC-AC-1 end-to-end fixture with golden files | PASS |
| LC-AC-2 bytes measured, in progress.md and README | PASS |
| LC-AC-3 Phase 6: old layouts, migrate, binary check | PASS |
| MH-FR-1 level-1 phase headings promoted in place | PASS |
| MH-FR-2 "Phase N <words>:" headings left unchanged as decisions | PASS |
| MH-FR-3 stale archive copy hint | PASS |
| MH-FR-4 decision rows never repaired | PASS |
| MH-AC-1 second run is a no-op, stubs link to archive headings | PASS |

Minor notes from the verifiers (not gaps against the criteria):
- The JSON-string args test covers norman-continue.js only; verify and secure share the line by inspection.
- check-workflow-docs.test.sh catches a ```js fence and the word scriptPath only, not other fence tags or the exact wording.
- No test runs migrate outside git or without prds/ (the shared resolveRepo path is tested for other commands).
- The Makefile install, uninstall and status targets have no automated test.
- Nothing tests the SKILL.md byte limit.

Sweep invariants: not rerun. Phases 2-3 were swept in 4.2, the gaps closed in Phase 5, and Phase 7 had 31 of 31 mutations guarded.
