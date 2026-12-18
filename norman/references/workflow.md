# Norman Workflow Calling Reference

**Claude Code only.** How the orchestrator calls the saved workflow scripts and handles what they return. On a harness without a Workflow tool (Codex), run the numbered steps in `continue.md`, `verify.md` and `security.md` directly.

Call the Workflow tool with `scriptPath` set to the absolute path of the script and `args` set to the object described below. Resolve the path from the directory that holds `SKILL.md`, the same way `subagents.md` is resolved: `<skill dir>/workflows/norman-continue.js`, `norman-verify.js` or `norman-secure.js`. Never use a path relative to the project directory. Do not read or adapt the script; this file is the contract. Pass `args` as an object (the scripts also accept a JSON string).

The orchestrator prepares everything before the call and does all `prds/` updates and commits after it returns. The scripts never touch `prds/`, never commit and never ask the user anything; blocked work comes back as results.

## continue (`norman-continue.js`)

```json
{
  "subagentsGuidePath": "/abs/path/to/subagents.md",
  "advisorMode": "always",
  "advisorModel": "opus",
  "workerModel": "sonnet",
  "quickModel": "haiku",
  "isolate": false,
  "knownSubagents": ["golang-pro", "general-purpose", "..."],
  "projectRules": "extracted CLAUDE.md rules (Step 3.5)",
  "patterns": "relevant PATTERN lines from progress.md",
  "commands": { "build": "...", "test": "...", "lint": "..." },
  "tasks": [
    { "id": "3.1", "description": "...", "acceptanceCriteria": "from the PRD", "spike": false,
      "agentType": "golang-pro", "files": ["..."], "context": "...", "complexity": "medium" }
  ]
}
```

- Set `isolate: true` whenever `tasks.length > 1`. Workers then run in git worktrees so parallel edits cannot collide. A batch of 1 runs in the working tree.
- Always pass `knownSubagents`, the agent types available in this session. The chosen agent is checked against it and a miss falls back to `general-purpose`. Omitting it skips the check.
- `agentType`, `files`, `context` and `complexity` are optional per task. When `agentType` is set, the classify agent is skipped, the value is still checked against `knownSubagents`, and `complexity` defaults to `medium`. Use it when the right specialist is obvious for the repo.

**Result:** an array with one entry per task, in task order:

```
{ task, cls, plan, report, review, final }   // or null
```

- `final`: `DONE`, `REJECTED`, `FAILED` or `BLOCKED`.
- `report`: `status` (`DONE`, `FAILED`, `BLOCKED`), `filesChanged`, `summary`, `workdir`, and optionally `question`, `testFiles`, `testOutput`, `patterns`.
- `review`: `quality` (`PASS`, `MINOR`, `REJECT`), `issues` (`[{file, description}]`), optionally `patterns`.
- `cls`: `subagent`, `files`, `context`, `complexity`. `plan`: `approach`, `risks`, `verdict`.

### After the workflow returns

Process results in task order, applying continue.md Step 6:

- **`final: DONE`** (quality PASS or MINOR): run the Step 6.3 commit flow. Log MINOR issues in progress.md as improvement notes. Log `patterns` from worker and reviewer.
- **Isolated batches:** each DONE worker's changes live in its worktree (`report.workdir`), not the working tree. Bring them over before committing:

  ```bash
  git -C "$WORKDIR" add -A
  git -C "$WORKDIR" diff --cached --binary > /tmp/norman-task-N.patch
  git apply --index /tmp/norman-task-N.patch
  ```

  Apply patches one task at a time and run the project test command after each apply, before its commit. If a patch conflicts, commit the tasks that applied cleanly and re-run the conflicting task as a fresh batch of 1.
- **`final: REJECTED`** (failed review twice): do not commit. Run `norman-state block N --note '...'`, log both reviews in progress.md, ask the user.
- **`final: FAILED`**: run the advisor-guided recovery from Mode 4 in the main loop (advisor diagnostician, then retry).
- **`final: BLOCKED`**: present `report.question` to the user, then re-run that task with the answer included (a fresh batch of 1, or a plain worker spawn).
- **`null` result** (user skipped the agent, or it died): leave the task ACTIVE in TASKS.md and report it.

## verify (`norman-verify.js`)

The orchestrator extracts the requirement checklist first and passes it in `args`:

```json
{
  "advisorModel": "opus",
  "verifyRigor": "single",
  "doneTasks": "one-line summary per DONE task, for the completeness critic",
  "requirements": [
    { "id": "US-001", "text": "...", "criteria": "acceptance criteria from the PRD" }
  ]
}
```

`verifyRigor` maps from `verify_rigor` in config.md. `verifyRigor === 'adversarial'` runs three lens verifiers per requirement plus a completeness critic. Any other value, or unset, runs one verifier per requirement.

**Result:**

```
{ judged: [{ id?, requirement, verdict, evidence }], critique: { gaps: [{ requirement, downgradeTo, reason }] } | null }
```

`verdict` is `PASS`, `FAIL` or `PARTIAL`. `requirement` is the requirement text. `id` is present only in adversarial mode; in single mode match entries to the checklist by `requirement`. `critique` is `null` in single mode.

**After the workflow returns:** if `critique` is non-null, apply each gap by downgrading the matching `judged` entry to `downgradeTo` (never upgrade). A lens vote that is `null` (agent skipped or died) is dropped, and a requirement whose votes all dropped stays `PARTIAL`. Write `prds/verification.md` from the reconciled array and follow `verify.md` steps 5-7 (present, sweep invariants, handle gaps).

## secure (`norman-secure.js`)

The orchestrator does steps 1-4 of `security.md` inline (context, PRD selection, area briefs, scope confirmation), then calls the script.

```json
{
  "repo": "/abs/path/to/repo",
  "advisorModel": "opus",
  "quickModel": "haiku",
  "product": "one sentence: what the app is and what sensitive data it holds",
  "context": "- stack, deployment topology (proxy, client-IP handling), anything an auditor must know",
  "priorReport": "prds/verification.md",
  "routeFiles": "the files that hold the route tables",
  "states": "account and object states that change access, e.g. suspended, hidden, blocked, deleted, unverified",
  "maxPerPrd": 8,
  "prds": ["prds/done/prd-auth.md", "..."],
  "areas": [{ "key": "authz", "name": "Authorisation on owner-scoped routes", "brief": "tailored brief" }]
}
```

`advisorModel` and `quickModel` map from `advisor_model` and `quick_model` in config.md: extraction runs on `quickModel`, every other stage on `advisorModel`. `repo`, `product`, `context`, `routeFiles`, `states`, `maxPerPrd`, `prds` and `areas` are required; every one is interpolated into agent prompts, so an unset value reaches the agents as the text "undefined". `priorReport` is optional.

**Result:**

```
{
  trackA: {
    requirements: [{ prd, id, text, verdict, tests, evidence, mutation? }],
    omitted: [{ prd, omitted }],
    critique: { gaps: [{ target, kind, reason }] } | null
  },
  trackB: {
    areas: [{ area, coverage, findings: [{ title, severity, file, line?, scenario, evidence, confirmed, votes, severityAfter }] }],
    critique: { gaps: [{ target, kind, reason }] } | null
  }
}
```

Track A `verdict` is `PASS`, `FAIL` or `PARTIAL`, with the critic's downgrades and surviving mutations already folded in (never upgraded). `omitted` is the number of security requirements left out by the `maxPerPrd` cap per PRD. Track B `confirmed` is true when at least two of three skeptics confirmed; `votes` is their reasons; `severityAfter` is the severity after confirmation. Gap `kind` is `PARTIAL`, `FAIL` or `UNCOVERED`.

Agent count: about `prds x maxPerPrd x 3` verifiers, plus one extractor and one mutation agent per PRD, one auditor per area, three skeptics per finding and two critics. 26 PRDs and 8 areas came to roughly 600-700 agents.

**After the workflow returns:** follow `security.md` steps 5-6, including the `git status` and `git worktree list` check before anything else.
