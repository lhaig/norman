# Norman

Custom skills and agents for [Claude Code](https://claude.ai/code) and [OpenAI Codex](https://developers.openai.com/codex) that help with planning and executing software projects. The skills follow the open [Agent Skills](https://agentskills.io) format, so one copy serves both harnesses.

## What's in this repo

```
norman/       # The norman skill: SKILL.md router + references/ (one file per mode, classifier guide, workflow reference)
              # norman/workflows/ holds the Workflow scripts, passed to the Workflow tool by scriptPath
prd/          # Thin shim skill that forwards to norman's PRD mode
sweep/        # Post-implementation cleanup skill (mutation sweep, comment cleanup)
agents/       # Specialized subagent library, markdown source of truth
tools/        # codex-agents: converts agents/*.md into Codex custom-agent TOML
              # norman-state: CLI for the prds/ bookkeeping (Go)
statusline/   # Terminal status bar script (Claude Code)
Makefile      # Installs into ~/.claude/ (Claude Code) and ~/.agents/skills + ~/.codex/agents (Codex)
```

## Installation

**Claude Code**

```bash
make install     # symlink skills, agents, and statusline into ~/.claude/
make status      # verify link state
make uninstall   # remove the symlinks (backups are left in place)
```

Existing real files/dirs at the destinations are backed up to a timestamped folder under `~/.claude/` before linking. Both installs also build `norman-state` with the Go toolchain (see below).

**Codex CLI**

```bash
make install-codex     # symlink skills into ~/.agents/skills/, generate ~/.codex/agents/*.toml
make status-codex      # verify links and generated agent count
make uninstall-codex   # remove the links and the generated TOML (hand-written agents are left alone)
```

Skills are discovered from `~/.agents/skills/` and invoked as `$norman`, `$sweep`, `$prd` (or implicitly by description). Agents are generated rather than linked because Codex reads TOML, not the markdown frontmatter format; `tools/codex-agents` does the conversion and needs a Go toolchain. Re-run `make install-codex` after editing anything in `agents/`. `~/.codex/AGENTS.md` is linked to `~/.claude/CLAUDE.md` so both harnesses read the same global rules; every generated agent is told to read `AGENTS.md` before starting, since Codex subagents do not inherit it.

Both installs can coexist. `SKILL.md` files stay under Codex's 8 KB skill-body limit; everything longer lives in `references/` and is read on demand.

## The norman skill

Executes projects with crash recovery and session persistence. The main agent orchestrates; every task runs in an isolated subagent with fresh context. An advisor-tier model reviews plans before execution and code after it; a worker-tier model implements; a fast model classifies and compresses.

**Modes:**

| Command | Action |
|---------|--------|
| `norman prd` | Generate a requirements document in `prds/research/` |
| `norman plan` | Interactive planning session, no PRD needed |
| `norman import [path]` | Review a PRD, move it to backlog, extract tasks |
| `norman` / `continue norman` | Execute tasks via subagents until done or stopped |
| `norman verify` | Validate the implementation against the PRD |
| `norman secure` | In-depth security review of the whole project: security requirements verified with three lenses and mutation testing, plus a threat-led review whose findings are each checked by three skeptics |
| `norman prune` | Collapse fully-done phases into the task archive |
| `norman reset` | Clear execution state and start fresh |

**Recommended workflow:**

```
norman prd        # create requirements (full lifecycle)
norman import     # extract tasks
continue norman   # execute
norman verify     # validate
norman secure     # in-depth security review before a launch or after a big phase

norman plan       # or skip the PRD for smaller features
continue norman
```

**State lives in `prds/` at the project root:**

```
prds/
  TASKS.md           # Master task list — single source of truth
  TASKS-archive.md   # Completed phases, collapsed out of TASKS.md
  config.md          # Session limits, project commands, model strategy
  progress.md        # Append-only execution log (crash recovery)
  verification.md    # Verification results
  research/          # PRDs being drafted
  backlog/           # PRDs ready for implementation
  active/            # PRDs being worked on
  done/              # Completed PRDs
```

Because all state is in files and every task ends in a git commit, you can kill the session at any point and say `continue norman` later — including from a brand-new session.

**Key behaviors:**

- Tests-first: workers must write a failing test for the acceptance criteria before implementing, and DONE reports without test evidence are rejected
- Advisor gates: plan review before each task, code review after, failure diagnosis on errors (configurable via `advisor_mode`: always / auto / never)
- Execution runs as a schema-validated Workflow pipeline (classify -> advise -> implement -> review) on Claude Code, with plain subagent calls as the path on Codex
- Harness differences (how to spawn, continue, or ask; where agents and instruction files live) are resolved by one table in `norman/SKILL.md`; the mode references are written harness-neutral
- Parallel execution of independent tasks, with git worktree isolation when they might touch the same files
- Patterns discovered during execution are logged to `progress.md`, fed to later subagents, and can be promoted to `CLAUDE.md`

## norman-state

`tools/norman-state` is a Go CLI (standard library only) that performs all `prds/` bookkeeping for the norman skill: task status changes, PRD moves, phase collapse and the progress log. Writes are atomic, PRD moves go through `git mv`, and a phase collapses into `TASKS-archive.md` once all its tasks are done. The skill calls it instead of reading and editing markdown by hand, so a session reads the result of one command (`norman-state next --json`) rather than the whole of `TASKS.md`.

`make install` and `make install-codex` build it into `~/.local/bin` (override with `BIN_DIR`); `make norman-state` rebuilds only the binary, for example after a `git pull`. No prebuilt binary is shipped, so building it needs Go. Before its first `norman-state` call of a session the skill runs `norman/scripts/check-norman-state.sh`: when the binary is not on `PATH`, or was built before the last change to `tools/norman-state`, it prints the build command and the skill stops. A rebuild is not needed when a pull changed only the skill's markdown.

| Command | Purpose |
|---------|---------|
| `add-phase` | Append a phase and its task rows (JSON on stdin) to `prds/TASKS.md` |
| `block` | `block N --note TEXT`: set a task BLOCKED with a note |
| `config-check` | Report missing, invalid and unknown keys in `prds/config.md` (advisory) |
| `done` | `done N --note TEXT [--pattern TEXT]...`: set a task DONE, move its PRD, collapse the phase, log progress |
| `import-prd` | `git mv` a PRD from `prds/research/` to `prds/backlog/` |
| `migrate` | Bring an older `prds/` to the current layout: task tables, phase headings, status words, folders and `config.md` keys (dry run unless `--apply`; `--diff` shows the TASKS.md changes) |
| `next` | List ready, resumable, blocked and waiting tasks (`--json` available) |
| `prune` | Collapse fully-DONE phases into `TASKS-archive.md` (dry run unless `--apply`) |
| `start` | `start N`: set a task ACTIVE and move its PRD from `backlog/` to `active/` |
| `status` | Print a per-phase summary of `prds/TASKS.md` (`--json` available) |
| `upgrade` | Add missing keys to `prds/config.md` (dry run unless `--apply`) |
| `version` | Print the norman-state build version |

The Workflow scripts for `continue`, `verify` and `secure` live in `norman/workflows/` and are passed to the Workflow tool by path, so their source is not written back out as tool input on every batch.

Bytes a `continue norman` session reads or writes before its first subagent spawn:

| Item | Before | After |
|------|--------|-------|
| `SKILL.md` | 6,911 | 7,209 |
| `references/continue.md` | 13,656 | 14,116 |
| `references/workflow.md` | 33,571 | 7,716 |
| `references/state.md` | 4,148 | not read (formats only) |
| Continue script, written as Workflow tool input | 10,295 | 0 (passed by path) |
| `prds/TASKS.md` | read whole, grows with the project | not read; `next --json` returned 455 bytes |
| Total | about 68.6 KB (about 17k tokens) | about 29 KB (about 7k tokens) |

The total drops by 58%. The "before" total excludes `TASKS.md`, whose size varies by project.

## The agents library

`agents/` is a development-focused library of specialist agents, all set to `model: inherit`. Norman's classifier picks the most specific agent for each task; `norman/references/subagents.md` is the curated guide it reads. All agents use `model: inherit`, so the agent type determines the specialist prompt while the caller (norman's worker model, or the session model outside norman) determines what it runs on.

To install only part of the library, list the agents to leave out in `~/.claude/norman-agents-exclude` (one name per line, `#` comments allowed; override the path with `AGENTS_EXCLUDE_FILE`) and re-run `make install` or `make install-codex`. `~/.claude/agents` then holds one symlink per installed agent instead of a link to the whole directory, and the Codex install skips the same names. Remove the file and re-run to go back to the full set. Norman's classifier falls back to the default agent when the one it picked is not installed.

## Statusline

A status bar showing model, context usage, cost, project, and git branch:

```
[Opus] [####------] 42% | $0.35 | myproject | main
```

Installed by `make install`, or manually:

```bash
cp statusline/statusline.sh ~/.claude/statusline.sh
chmod +x ~/.claude/statusline.sh
```

Then add to `~/.claude/settings.json`:

```json
{
  "statusLine": {
    "type": "command",
    "command": "~/.claude/statusline.sh"
  }
}
```

See [statusline/README.md](statusline/README.md) for details.

## Requirements

- [Claude Code](https://claude.ai/code) CLI and/or [Codex CLI](https://developers.openai.com/codex)
- Go 1.26+ (`make install` and `make install-codex` build `norman-state`; `make test` runs the Go tests)
- `node` (for `make test`, which parse-checks `norman/workflows/*.js`)
- `git` (`norman-state` moves PRDs with `git mv`)
- `jq` (for the statusline)

## License

MIT License - see [LICENSE](LICENSE) for details.
