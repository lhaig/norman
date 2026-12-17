# Modes 6-8: Prune, Reset, Upgrade

## Mode 6: Prune

Start with: "norman prune"

Manual trigger for the same phase-collapse logic that runs automatically on task completion. Use when:
- Auto-collapse was skipped because of a stale `BLOCKED` or `PARTIAL` row that should now be re-classified
- TASKS.md was edited by hand and accumulated fully-DONE phases
- Migrating an existing project to the archive format

### Process

1. Run `norman-state prune --json` (dry run) to list fully-DONE phases.
2. List them and ask the user to confirm which to collapse (default: all).
3. Run `norman-state prune --apply [--phase N,...]`.
4. Trigger the sweep per `sweep_mode` (Mode 9), scoped to the collapsed phases — this is the same phase-collapse event as Step 6.3, so it gets the same treatment. Offer once for the whole batch, not per phase.
5. Commit with `chore: prune completed phases from TASKS.md`.

If TASKS.md has no fully-DONE phases, report that and exit.

---

## Mode 7: Reset

Start with: "norman reset"

Check current state (incomplete tasks, uncommitted changes), then offer:
- **Archive** — Move `prds/config.md`, `prds/progress.md`, `prds/verification.md` to `prds/.archive/[date]/`. TASKS.md and PRD folders are NOT touched.
- **Delete** — Remove config.md, progress.md, verification.md. TASKS.md and PRD folders are NOT touched.
- **Cancel**

---

## Mode 8: Upgrade

Start with: "norman upgrade"

Reconcile an existing project's `prds/config.md` with the config schema of the current skill version. Projects set up by an older norman keep working (missing keys fall back to hardcoded defaults at read-time), but their `config.md` never gains the newer settings unless added by hand. This mode surfaces exactly what's missing, stale, or invalid and applies operator-approved changes.

**Non-destructive by contract:** existing keys with valid values are NEVER overwritten — an operator's chosen values (custom models, session limits, project commands) are preserved. The mode only ever *adds* missing keys and *flags* problems for the operator to decide on.

### Process

1. **Locate config** — Read `prds/config.md`.
   - If it doesn't exist: there's nothing to upgrade. Tell the user to run `norman plan` or `norman import` to create one, and exit.
   - If `prds/config.md` is absent but `.norman/config.md` exists: run the Mode 4 Step 0 migration (`.norman/` → `prds/`) first, then continue.

2. **Dry run** — Run `norman-state upgrade` and show its output: missing keys (with default), invalid values, and unknown keys (flagged, never auto-removed; they may be removed settings or operator customisations). Valid keys are left untouched. If there are no differences, report "config.md is already current" and exit. Otherwise ask the user:
   - **A. Apply all** — `norman-state upgrade --apply`, adding `--fix-invalid` if the value corrections are accepted; unknowns stay in place
   - **B. Choose per change** — walk each item; if every addition is accepted, run `--apply` (with `--fix-invalid` if every correction is accepted); otherwise edit `prds/config.md` by hand for the chosen subset. Unknown keys are removed only by hand, and only when the operator explicitly chooses to
   - **C. Cancel** — make no changes

3. **Commit** — `chore: upgrade norman config.md to current schema`. Summarise what changed (added N keys, corrected M values).

### Canonical config schema

This table is the source of truth for the diff. **Keep it in sync with the `config.md` template in `state.md` and with `tools/norman-state/config.go`** whenever a new setting is introduced — the upgrade mode is only as complete as this list.

Project-specific keys (`name`, `repo`, `created` under Project; `build`, `test`, `lint` under Commands) are NOT defaulted — they're auto-detected or user-supplied. The upgrade mode reports them as missing if absent but does not invent values; it prompts the operator or re-runs auto-detection.

| Section | Key | Default | Allowed values |
|---------|-----|---------|----------------|
| Session Limits | `max_tasks_per_session` | `15` | positive integer |
| Session Limits | `warn_at_tasks` | `12` | positive integer `< max_tasks_per_session` |
| Subagent Defaults | `default_subagent` | `general-purpose` | any installed agent type |
| Model Strategy | `advisor_mode` | `always` | `always` \| `auto` \| `never` |
| Model Strategy | `advisor_model` | `opus` | `opus` \| any valid model |
| Model Strategy | `default_model` | `sonnet` | any valid model |
| Model Strategy | `quick_model` | `haiku` | any valid model |
| Model Strategy | `progress_compress_after` | `10` | positive integer |
| Model Strategy | `verify_rigor` | `single` | `single` \| `adversarial` |
| Model Strategy | `security_max_reqs_per_prd` | `8` | positive integer |
| Cleanup | `sweep_mode` | `offer` | `off` \| `offer` \| `auto` |

