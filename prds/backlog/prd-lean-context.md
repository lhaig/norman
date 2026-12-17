# PRD: Lean-context norman (saved workflows and a state CLI)

## Problem

A `continue norman` session on Claude Code spends about 15k tokens on instructions before any work starts: `SKILL.md` (7 KB), `continue.md` (14 KB), `workflow.md` (34 KB) and `state.md` (4 KB). It then reads `TASKS.md`, `progress.md` and the project instructions file on top of that. Two things make it worse:

1. The orchestrator reads the ~220-line reference script in `workflow.md`, then writes the whole script back out as the Workflow tool's `script` argument for every batch. That one file costs its size twice.
2. All `prds/` bookkeeping is described in prose and done by the model: marking rows, `git mv` of PRDs, collapsing phases, appending to `progress.md`, checking config drift. Every one of those edits reads and rewrites markdown in the orchestrator's context, and it adds up with each task in a session.

An MCP server was considered and rejected. It would add tool schemas to every session, need a running process, and not port cleanly to Codex. A CLI run through Bash works the same on both harnesses.

## Goals

- Stop the orchestrator from reading or writing out workflow scripts. It passes a path and args.
- Move deterministic `prds/` bookkeeping into a tested Go CLI, `norman-state`, and replace the prose with one-line calls.
- Cut a continue session's fixed instruction overhead from about 15k tokens to about 4–5k, measured in bytes read.
- Keep Codex support: the numbered steps in `continue.md` stay as the direct execution path there.

## Non-goals

- Homebrew or other packaged distribution (deferred; see Future work).
- An MCP server.
- Changing the pipeline's stages, prompts, schemas or review rules. The scripts move unchanged.
- Changing the `prds/` file formats.

## Decisions

- **Workflows are invoked by `scriptPath`.** The scripts live in `norman/workflows/` in the repo. The skill resolves their absolute path from its own directory, so they need no install step. A spike checks whether run-by-name from `~/.claude/workflows/` also works; if it does, `make install` links them there as well.
- **`make install` builds the CLI** into `~/.local/bin` (Claude Code and Codex targets alike). If `norman-state` is not on PATH, the skill tells the user to run `make install` and stops. The references keep no prose fallback for bookkeeping, because a fallback would keep the context cost.
- **CLI scope for v1:** the core loop (`next`, `start`, `done`, `block`, `config-check`), `status`, the import helpers (`add-phase`, `import-prd`) and maintenance (`upgrade`, `prune`).

## Functional requirements

### Saved workflows

- **FR-1** `norman/workflows/norman-continue.js`, `norman-verify.js` and `norman-secure.js` hold the scripts that are in `workflow.md` today, with the same stages, schemas and `args` normalisation (`typeof args === 'string' ? JSON.parse(args) : args`).
- **FR-2** `make test` checks that every script parses.
- **FR-3** `workflow.md` keeps only the args contract, the result shapes and the after-return processing. It has no script bodies.
- **FR-4** `continue.md`, `verify.md`, `security.md` and the SKILL.md harness table tell the orchestrator to call the Workflow tool with `scriptPath` set to the absolute path of the script and `args` set as the contract describes.

### norman-state CLI (`tools/norman-state`, Go)

- **FR-5** Parse and write `TASKS.md`, `TASKS-archive.md` and `config.md` in the formats in `state.md`. Reading and writing an unchanged file leaves it byte for byte the same. Missing config keys take the canonical defaults from `maintenance.md`.
- **FR-6** `status` prints a per-phase summary. `next` prints the ready tasks: TODO tasks whose `needs:` dependencies are DONE, resolved through the archive for collapsed phases, plus ACTIVE tasks for resuming. Both support `--json`.
- **FR-7** `start N` sets the row to `ACTIVE` with the date, runs `git mv` on the PRD from `backlog/` to `active/` when it is there, and fixes the link. If other rows link to the same PRD, the move happens once and every link is updated.
- **FR-8** `block N --note TEXT` sets the row to `BLOCKED` with the note.
- **FR-9** `done N --note TEXT [--pattern TEXT]...` does the following:
  - sets the row to `DONE (date)` with the note;
  - moves the PRD to `done/` once no row linking to it is still open;
  - collapses the phase into `TASKS-archive.md` when every task in it is DONE;
  - appends an entry to `progress.md` with the date, task, note and patterns;
  - prints JSON reporting `collapsed: true|false`, which tells the orchestrator to sweep.
- **FR-10** `add-phase` reads a phase name and task rows as JSON on stdin and appends them to `TASKS.md`, numbering the phase after the highest existing one, the archive included. `import-prd PATH` runs `git mv` on a PRD from `research/` to `backlog/`.
- **FR-11** `config-check` prints the missing, invalid and unknown keys against the canonical schema; it exits 0 and is advisory only. `upgrade [--apply]` adds missing keys with their defaults and comments, corrects invalid values only when asked, and never removes unknown keys. `prune` follows Mode 6 in `maintenance.md`.
- **FR-12** Every command that writes refuses to run outside a git work tree or without a `prds/` directory, and leaves the files untouched on any error (write to a temp file, then rename). The CLI never commits; committing stays with the orchestrator.
- **FR-13** `make install` / `install-codex` build the binary into `~/.local/bin`, `make uninstall` removes it, `make status` reports it, and `make test` runs the tests of every Go module under `tools/`.

### Use the CLI in the references

- **FR-14** `continue.md` Steps 0, 1, 2, 4, 6.3 and 7 call `norman-state` instead of describing the edits. SKILL.md names the CLI and the rule for a missing binary, and stays under 7.4 KB (Codex truncates a SKILL.md at 8000 bytes).
- **FR-15** `plan.md`, `maintenance.md`, `verify.md` and `security.md` use the CLI wherever they change `prds/`. `state.md` keeps the file formats and drops the procedures the CLI now owns.

## Acceptance criteria

- A fixture `prds/` in a scratch git repo goes through `add-phase` -> `start` -> `done` (up to a collapse) -> `next`. The result matches golden files, and the PRDs are in the right folders.
- Each CLI command has table-driven tests, including the byte-for-byte round trip, dependency resolution through the archive, a shared PRD across rows, and a failed write that leaves the files unchanged.
- One `continue norman` run on Claude Code uses `scriptPath` and finishes a task end to end.
- The bytes a continue session reads before its first spawn are measured before and after, and the numbers are recorded in `progress.md` and the README.
- `go vet ./...`, `go test ./...` and `gosec ./...` pass for `tools/norman-state`.

## Future work

- Homebrew distribution for macOS and Linux: a formula in `lhaig/homebrew-tap` (not a GoReleaser cask, whose Linux support is undocumented; GoReleaser's own formula generator is deprecated), shipping the binary together with the skill files and a `norman install` command that links them. Deferred on 2026-12-17.
