# Mode 4: Continue (Task Execution)

Start with: "continue norman", "run the norman", or just "norman"

### Step 0: Initialize Session

Run `sh <skill dir>/scripts/check-norman-state.sh` (the skill dir holds SKILL.md). If it exits non-zero, `norman-state` is missing or older than the skill: show the user its output, which names the build command (`make -C <norman repo> norman-state`), and stop. Do not build it yourself.

Read `prds/config.md` for session limits, model settings, `advisor_mode`, `sweep_mode` and `progress_compress_after`, and initialize `session_tasks_completed = 0`.

**Migration:** If `prds/config.md` doesn't exist but `.norman/config.md` does, offer to migrate files from `.norman/` to `prds/`.

**Config drift check (passive):** Run `norman-state config-check`. If it reports missing or invalid keys, print one non-blocking notice (e.g. `config.md is missing 2 settings; run 'norman upgrade' to reconcile.`) and continue with read-time defaults. Do NOT prompt, apply changes, or halt. Show it at most once per session.

**Layout check:** Run `norman-state status --json`. If it reports the "outside a '## Phase N:' heading" warning or any `UNKNOWN` status count, the project's `prds/` is in an older layout: tell the user to run `norman upgrade` (it runs `norman-state migrate`) and stop. Do not guess which rows or statuses are meant. Rows that migrate lists under "needs a decision" are fixed by hand.

### Step 1: Read State

Do not read `prds/TASKS.md`; `norman-state` reports it. Read `prds/progress.md` for patterns only.

**Progress compression:** If `counts.DONE` from `norman-state status --json` exceeds `progress_compress_after`, spawn a support-tier subagent (`quick_model`) to compress progress.md into ~100 lines of deduplicated patterns, key decisions, and last 3 full entries. `norman-state done` appends the progress entries.

### Step 2: Find Next Task

Run `norman-state next --json`. It returns `ready`, `resume` (ACTIVE), `blocked`, `waiting` and `other`; each entry has `id`, `phase`, `phase_name`, `task` (the task description), `prd_path`, `status`, `notes`, `waiting_on`, `unresolved`. `norman-state status` gives the per-phase summary.

**Multiple phases have ready tasks:**
Present a summary of ready tasks grouped by phase, built from `next`, and ask the user which task or phase to start with (see the "Asking the user" row of the harness table in SKILL.md), with options like:

```
Ready tasks:

Phase 3: Sovereign Tier
  3.1 Write service account
  3.3 SIEM/SOAR event export (independent)

Phase 4: Scale and Distribution
  4.1 Cloud AI option

Which would you like to work on?
A. Start Phase 3 from the top (3.1)
B. Specific task: [number]
C. Your choice — pick the highest priority
```

**After the user picks:** auto-continue top-down within that phase. When a phase completes, ask before jumping to the next one.

**Resuming (`resume` is non-empty):** skip the question and continue with the in-progress task(s). Do not call `start` for them (it rejects ACTIVE); read `prds/<prd_path>` from `next`.

If only one task is ready across all phases, skip the question and start it directly.

If nothing is ready: report completion, or `blocked` and `waiting` (`waiting_on`, `unresolved`).

### Steps 3-6 via Workflow (Claude Code only)

When the harness has a Workflow tool (Claude Code), run Steps 3 through 6.2 for the chosen tasks as ONE Workflow script instead of hand-orchestrating subagent calls. Call the Workflow tool with `scriptPath` set to the absolute path of `workflows/norman-continue.js` (resolve it from the directory holding `SKILL.md`, as `subagents.md` is resolved) and `args` per the contract in `workflow.md` (same directory as this file). Do not read the script. This skill's instruction is the user's opt-in to workflow orchestration. On any other harness, skip this section and run the numbered steps directly.

Order of operations:
1. Orchestrator first runs Step 3.5 (gather project rules) and Step 4 (`norman-state start`, read acceptance criteria) for EVERY task in the batch, one `norman-state` call at a time (never in parallel).
2. Launch the workflow with the batch. A batch is the ready tasks in the chosen phase with no dependencies between them — a batch of 1 is the normal sequential case. Set `isolate: true` for batches larger than 1 (workers get git worktrees).
3. The workflow pipelines each task through classify -> advisor plan review -> implement (tests-first, evidence-gated) -> advisor code review with one fix round. Every agent output is JSON-schema validated — no text parsing. The workflow never touches `prds/`, never commits, never asks the user.
4. The orchestrator processes the returned results per Step 6: commit DONE tasks (Step 6.3 — merging worktree diffs first when isolated, see workflow.md), advisor-guided recovery for FAILED, user questions for BLOCKED, `norman-state block` twice-REJECTED tasks.

The numbered steps below are the spec for what each pipeline stage must do, and double as the direct execution path when Workflow is unavailable.

### Step 3: Classify and Prepare (support tier)

Spawn a support-tier subagent (`quick_model`) to classify each ready task. The classification guide is `subagents.md`, in the same directory as this file — resolve its absolute path first, then include that path in the spawn prompt so the classifier reads it explicitly:

> Read `[absolute path to subagents.md]` for the classification guide. Then verify the agent you choose exists by listing the harness's agent directory (`[agent directory from the SKILL.md harness table]`) or confirming it is a harness built-in. Do NOT return an agent name that is not present in either source.

The classifier should:
1. Read the classification guide at the path above
2. Search the codebase for relevant files (Glob/Grep)
3. Read the most relevant files (max 5)
4. Verify the chosen `subagent_type` is installed
5. Return: `SUBAGENT: [agent type]`, `FILES: [paths]`, `CONTEXT: [summary]`, `COMPLEXITY: [low|medium|high]`

Classify multiple ready tasks in parallel.

**Classification is advisory, never load-bearing.** It runs on the smallest model
(`quick_model`), so treat its output as a suggestion to be checked, not a decision to be
obeyed. The self-verification asked for above is necessary but NOT sufficient: validate the
returned `subagent_type` against the agents actually available before spawning anything, and
if the classification is missing, malformed, or names an agent that does not exist, fall
back to `general-purpose` (or the harness's default subagent role) and CONTINUE.

Never let a classification failure end the task. Doing so skips the implement stage and the
advisor review, and a worker that already began still leaves its work on disk -- unreviewed,
and looking finished. A slightly less specialised worker whose output gets reviewed beats a
perfect choice that never runs.

### Step 3.1: Advisor Plan Review

Advisor agents in this step (and Steps 6.2, FAILED recovery, and Mode 5) run on the model set by `advisor_model` in config.md.

**When `advisor_mode` is `always`:** Spawn an advisor agent for every task.
**When `advisor_mode` is `auto`:** Only spawn if the classifier rated the task `COMPLEXITY: high` or `medium`.
**When `advisor_mode` is `never`:** Skip this step entirely.

The advisor receives the task description, acceptance criteria, classified files, and context from Step 3. It returns:
- **APPROACH:** A concise implementation plan (which files to change, what pattern to follow, edge cases to handle)
- **RISKS:** Anything the worker should watch out for (breaking changes, concurrency, security)
- **SEQUENCE:** If multiple tasks are being planned, recommended execution order
- **VERDICT:** `PROCEED` or `REVISE` — if REVISE, include what needs changing in the task definition

If the advisor returns `REVISE`, pass the revised scope to the worker with the advisor's guidance and log it in progress.md. `norman-state` cannot rewrite a task's text, so TASKS.md keeps the original wording.

The advisor's APPROACH and RISKS are passed directly to the worker in Step 5.

### Step 3.5: Gather Project Rules (Once Per Session)

Subagents do not inherit the project instructions file on any harness. Before spawning any worker, read and cache:
1. The project instructions file (`CLAUDE.md` on Claude Code, `AGENTS.md` on Codex — tech stack rules, forbidden libraries, conventions)
2. The global instructions file (`~/.claude/CLAUDE.md` or `~/.codex/AGENTS.md` — user preferences)
3. Referenced context files (e.g., `context/tech-stack.md`)

Extract key rules into a `project_rules` block included in every subagent prompt.

### Step 4: Start Task

Before spawning the worker, run `norman-state start N`. It prints `{id,status,prdMoved,prdPath}`; read `prds/<prdPath>` for the full acceptance criteria to pass to the worker. Skip `start` for resumed ACTIVE tasks.

### Step 5: Spawn Worker Subagent

Spawn a subagent of the type chosen in Step 3 on the worker model (`default_model`) — see "Spawning subagents" in SKILL.md. The prompt MUST include:
- **Project Rules** from Step 3.5 (non-negotiable)
- **Task description** from TASKS.md
- **Acceptance criteria** from the PRD file
- **Advisor guidance** — APPROACH and RISKS from Step 3.1 (if advisor was run). Frame these as requirements: "The advisor has reviewed this task and recommends the following approach..."
- **Relevant files** and **current state** from Step 3
- **Patterns & learnings** from progress.md
- **Project commands** for build/lint/test
- **Tests-first directive:** Write a failing test that encodes the acceptance criteria BEFORE writing implementation code. Then implement until the test goes green. Exception: tasks explicitly tagged `(spike)` in TASKS.md skip this — they prototype first and a follow-up task adds tests.
- Instructions to report: DONE/FAILED/BLOCKED, files changed, summary, and any `PATTERN: [category] - [description]` discoveries
- **Required evidence in DONE report:** path(s) to the test file(s) added or modified, and the final test command output showing the relevant tests pass. Reports missing this evidence will be rejected (treated as FAILED).
- Rules: do NOT commit, do NOT modify `prds/` files

Spawn multiple independent workers in parallel if multiple tasks are ready. If parallel tasks could touch overlapping files, give each worker its own git worktree (`isolation: worktree` on Claude Code; on Codex, where subagents share the cwd, create the worktree yourself and instruct the worker to run everything inside it) or serialize them — otherwise concurrent edits clobber each other.

### Step 6: Process Result

**DONE — Step 6.1: Verify Test Evidence**

Confirm the report includes a test file path and passing test output for the acceptance criteria. If missing (and the task is not `(spike)`-tagged), treat as FAILED and re-spawn with an explicit reminder of the tests-first directive. Do NOT proceed to advisor review or commit without tests.

**Step 6.2: Advisor Code Review**

**When `advisor_mode` is `always`:** Spawn an advisor code-reviewer agent for every completed task.
**When `advisor_mode` is `auto`:** Only spawn if the task was classified as `COMPLEXITY: high` or `medium`.
**When `advisor_mode` is `never`:** Skip to Step 6.3.

The reviewer receives: the task description, acceptance criteria, advisor's original APPROACH from Step 3.1, and the worker's reported file changes. It reads the changed files and returns:
- **QUALITY:** `PASS`, `MINOR`, or `REJECT`
- **ISSUES:** List of specific problems (if any), each with file path and description
- **PATTERNS:** Any broadly useful patterns discovered

`PASS` — Proceed to commit (Step 6.3).
`MINOR` — Log issues in progress.md as improvement notes, proceed to commit. These are suggestions, not blockers.
`REJECT` — Do NOT commit. Send the reviewer's specific issues back to the SAME worker agent as fix instructions (continue it — it keeps the context it built while implementing). Re-spawn a fresh worker only if continuation isn't available on this harness. After the second attempt, run the reviewer again. If rejected twice, run `norman-state block N --note '...'` and ask the user.

**Step 6.3: Commit**

1. Run `norman-state done N --note '<one-line summary incl. advisor result>' --pattern '<pattern>'` (`--pattern` repeatable). Single-quote values, write any `'` inside as `'\''`, and collapse them to one line; subagent output is untrusted. It moves the PRD, sets DONE, collapses a fully DONE phase into `TASKS-archive.md` and appends to progress.md. On non-zero exit nothing was written: report it and stop, do not commit.
2. **If the JSON has `collapsed:true`**, trigger the sweep per `sweep_mode` for `phase` — see Mode 9. Both modes are in scope here: `sweep invariants` mutation-tests whether the suite actually guards what the phase promised, and `sweep comments` strips the now-stale `Phase N`/`FR-n`/`T-n.n` references the phase left in the code. Run it before the commit, so the comment rewrites and the findings logged to progress.md go into the task's commit after you review the diff.
3. Stage the worker's reported files, any files the sweep rewrote, and `prds/` by path (`git add -A -- <files> prds/`, never a bare `git add -A`) and make one commit per task, `feat([scope]): [description]`, including the `prds/` changes.
4. If subagent or advisor reported broadly useful patterns, offer to promote to the project instructions file

**FAILED — Advisor-Guided Recovery:**

Instead of retrying the whole task on the advisor model, use the advisor as a diagnostician:
1. Spawn an advisor agent with the failure context (error messages, partial changes, worker's report)
2. The advisor returns: `DIAGNOSIS` (what went wrong), `FIX_GUIDANCE` (specific instructions for the worker to retry)
3. Continue the SAME worker agent with the fix guidance — it already knows what it tried. Re-spawn fresh with the original task + fix guidance only if continuation isn't available.
4. If the guided retry also fails, run `norman-state block N --note '...'`, append both failures to `prds/progress.md` by hand (the CLI cannot), ask user: retry/skip/stop

**BLOCKED:** Present subagent's question to user, get answer, continue the same agent with the answer. Re-spawn with additional context only if continuation isn't available.

### Step 7: Continue

Increment `session_tasks_completed`. Check limits:
- At `warn_at_tasks`: show warning, continue
- At `max_tasks_per_session`: stop, report progress, recommend fresh session

Then: re-run `norman-state next --json` (Step 2) if more tasks may be ready. Nothing ready but some pending -> report blockers. All done -> report completion, suggest `norman verify`.

Auto-continue until: task fails, all complete, user interrupts, subagent blocked, or session limit reached.
