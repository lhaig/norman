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

Bring an existing project's `prds/` (task tables, phase headings, status words, folders) to the current layout with `norman-state migrate`, then reconcile `prds/config.md` with the config schema of the current skill version. Projects set up by an older norman keep working (missing keys fall back to hardcoded defaults at read-time), but their `config.md` never gains the newer settings unless added by hand. This mode surfaces exactly what's missing, stale, or invalid and applies operator-approved changes.

**Non-destructive by contract:** existing keys with valid values are NEVER overwritten — an operator's chosen values (custom models, session limits, project commands) are preserved. The mode only ever *adds* missing keys and *flags* problems for the operator to decide on.

### Process

1. **Migrate the layout** — Run `norman-state migrate` (a dry run; add `--diff` to see the TASKS.md and TASKS-archive.md changes). It brings an older project's `prds/` to the current layout: task tables converted to `| # | Task | PRD | Status | Notes |`, `Needs` columns moved into Notes as `needs: ...`, unescaped pipes escaped, task rows outside a `## Phase N:` heading put under a numbered phase heading, older status words mapped (`SUPERSEDED` to `DONE`, `PARKED` to `BLOCKED`, `CODE DONE...` to `PARTIAL`, and so on, with the original text kept in Notes as `was: ...`), and the missing `research/`, `backlog/`, `active/` and `done/` folders created. It also adds an empty `.gitkeep` to any of those four folders that lacks one, so git keeps the folder; a project whose folders exist without `.gitkeep` files therefore has work to do on its first run. Lines it does not need to change stay as they are. Show the user its output, including the rows listed under "needs a decision" (an unrecognised status; a duplicate id, with a note when the archive copy is likely stale; a collapsed stub with no archive heading; a `Phase N <words>: Name` heading such as `Phase 15 follow-up:`, best made a `###` sub-section of Phase N), which migrate leaves as they are for the user to fix by hand. A row that needs a decision is never repaired in the same run: at most its cells are moved into the five columns when its table is converted. If it reports "nothing to do", go on to step 2. Otherwise ask the user whether to apply it. On yes, run `norman-state migrate --apply`, which also adds the missing `config.md` keys (the same change as `norman-state upgrade --apply`, without `--fix-invalid`), so step 2 then reports little or nothing. Migrate never commits.

2. **Locate config** — Read `prds/config.md`.
   - If it doesn't exist: there's nothing more to upgrade. Tell the user to run `norman plan` or `norman import` to create one, and go to step 5.
   - If `prds/config.md` is absent but `.norman/config.md` exists: run the Mode 4 Step 0 migration (`.norman/` → `prds/`) first, then continue.

3. **Dry run** — Run `norman-state upgrade` and show its output: missing keys (with default), invalid values, unknown keys (flagged, never auto-removed; they may be removed settings or operator customisations), and the line numbers of free text it keeps as written (check them for a setting missing its colon). Valid keys are left untouched. If there are no differences, report "config.md is already current" and go to step 5. Otherwise ask the user:
   - **A. Apply all** — `norman-state upgrade --apply`, adding `--fix-invalid` if the value corrections are accepted; unknowns stay in place
   - **B. Choose per change** — walk each item; if every addition is accepted, run `--apply` (with `--fix-invalid` if every correction is accepted); otherwise edit `prds/config.md` by hand for the chosen subset. Unknown keys are removed only by hand, and only when the operator explicitly chooses to
   - **C. Cancel** — make no changes

4. **Re-check** — Run `norman-state migrate` again: it must report "nothing to do". Run `norman-state status`: it must show no warning about task rows outside a phase and no UNKNOWN tasks other than the ones listed under "needs a decision".

5. **Commit** — If `norman-state migrate --apply` changed the layout, commit that first as `chore: migrate norman prds/ to the current layout`. Then commit any config change as `chore: upgrade norman config.md to current schema`, summarising what changed (added N keys, corrected M values).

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

