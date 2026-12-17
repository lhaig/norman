export const meta = {
  name: 'norman-continue',
  description: 'Norman task batch: classify, advise, implement, review',
  phases: [
    { title: 'Classify', detail: 'pick specialist agent per task' },
    { title: 'Advise', detail: 'advisor plan review' },
    { title: 'Implement', detail: 'worker per task, tests first' },
    { title: 'Review', detail: 'advisor code review + one fix round' },
  ],
}

// REQUIRED: `args` arrives as a JSON-encoded STRING on some harnesses, as an
// object on others. Normalise once, then use `A` everywhere instead of `args`.
// Without this, `args.tasks` is undefined and pipeline() throws
// "expects an array as the first argument" before a single agent runs.
const A = typeof args === 'string' ? JSON.parse(args) : args

const CLASSIFY = {
  type: 'object',
  required: ['subagent', 'files', 'context', 'complexity'],
  properties: {
    subagent: { type: 'string' },
    files: { type: 'array', items: { type: 'string' } },
    context: { type: 'string' },
    complexity: { enum: ['low', 'medium', 'high'] },
  },
}

const PLAN = {
  type: 'object',
  required: ['approach', 'risks', 'verdict'],
  properties: {
    approach: { type: 'string' },
    risks: { type: 'string' },
    verdict: { enum: ['PROCEED', 'REVISE'] },
    revision: { type: 'string' },
  },
}

const WORK = {
  type: 'object',
  required: ['status', 'filesChanged', 'summary', 'workdir'],
  properties: {
    status: { enum: ['DONE', 'FAILED', 'BLOCKED'] },
    filesChanged: { type: 'array', items: { type: 'string' } },
    summary: { type: 'string' },
    workdir: { type: 'string' },
    testFiles: { type: 'array', items: { type: 'string' } },
    testOutput: { type: 'string' },
    patterns: { type: 'array', items: { type: 'string' } },
    question: { type: 'string' },
  },
}

const REVIEW = {
  type: 'object',
  required: ['quality', 'issues'],
  properties: {
    quality: { enum: ['PASS', 'MINOR', 'REJECT'] },
    issues: {
      type: 'array',
      items: {
        type: 'object',
        required: ['file', 'description'],
        properties: { file: { type: 'string' }, description: { type: 'string' } },
      },
    },
    patterns: { type: 'array', items: { type: 'string' } },
  },
}

const needsAdvisor = (complexity) =>
  A.advisorMode === 'always' || (A.advisorMode === 'auto' && complexity !== 'low')

// Classification runs on the SMALLEST model (quick_model, default haiku) and is
// the cheapest decision in the pipeline -- but everything downstream used to hang
// on it unconditionally: which specialist runs, and whether the task runs at all.
// That is an inverted risk profile, and in practice this is the only stage that
// ever fails (a returned agent name that does not exist; a subagent that finishes
// without emitting the schema). Both are now absorbed here rather than ending the
// task.
//
// Step 3 of SKILL.md asks the classifier to verify its own choice against
// `ls ~/.claude/agents/`. That instruction stays, but it is no longer TRUSTED:
// asking the weakest model to self-certify and then using the answer unchecked is
// what let a nonexistent agent type through. Validate deterministically instead --
// it costs nothing and cannot fail.
const FALLBACK_SUBAGENT = 'general-purpose'

const safeClassification = (cls, task, source = 'classifier') => {
  if (!cls || !cls.subagent) {
    log(`task ${task.id}: no usable classification, falling back to ${FALLBACK_SUBAGENT}`)
    return { subagent: FALLBACK_SUBAGENT, files: [], context: '', complexity: 'high' }
  }
  if (!A.knownSubagents || A.knownSubagents.includes(cls.subagent)) return cls
  log(source === 'args'
    ? `task ${task.id}: task agentType "${cls.subagent}" is not a known agent, falling back to ${FALLBACK_SUBAGENT}`
    : `task ${task.id}: classifier returned unknown agent "${cls.subagent}", falling back to ${FALLBACK_SUBAGENT}`)
  return { ...cls, subagent: FALLBACK_SUBAGENT }
}

const workerPrompt = (task, cls, plan, extra) => `
You are implementing one task for the norman orchestrator. Your final output is parsed as structured data, not shown to a human.

PROJECT RULES (non-negotiable):
${A.projectRules}

TASK ${task.id}: ${task.description}

ACCEPTANCE CRITERIA:
${task.acceptanceCriteria}

${plan ? `ADVISOR GUIDANCE (follow this approach):\n${plan.approach}\nRISKS: ${plan.risks}\n${plan.verdict === 'REVISE' ? 'REVISED TASK DEFINITION: ' + plan.revision : ''}` : ''}

RELEVANT FILES: ${cls.files.join(', ')}
CONTEXT: ${cls.context}

PATTERNS FROM EARLIER TASKS:
${A.patterns}

COMMANDS: build: ${A.commands.build} | test: ${A.commands.test} | lint: ${A.commands.lint}

${task.spike
  ? 'This is a (spike) task: prototype first, tests come in a follow-up task.'
  : 'TESTS FIRST: write a failing test encoding the acceptance criteria BEFORE implementation, then implement until green. A DONE report without testFiles and passing testOutput will be rejected.'}

Do NOT commit. Do NOT modify anything under prds/. Report workdir as the absolute path of the repo root you worked in (run pwd).
${extra || ''}`

const results = await pipeline(
  A.tasks,

  // Stage 1: classify (Step 3). NON-FATAL: a classification failure must not cost
  // the task its implement stage and -- more importantly -- its advisor review.
  // Dropping the item here is the worst outcome available, because a worker that
  // already did the work still leaves it on disk, unreviewed and looking finished.
  //
  // The acceptance criteria are deliberately NOT sent: picking an agent needs the
  // shape of the task, not its test plan, and a long implementer brief invites the
  // classifier to start implementing instead of classifying.
  async (task) => {
    // Per-task agentType skips classification entirely (still validated below).
    if (task.agentType) {
      return safeClassification(
        {
          subagent: task.agentType,
          files: Array.isArray(task.files) ? task.files : [],
          context: task.context || '',
          complexity: task.complexity || 'medium',
        },
        task,
        'args',
      )
    }
    let cls = null
    try {
      cls = await agent(
        `RULE: you only classify. Do NOT create, edit, move or delete any file, and do not run any command that writes files (no builds that emit artifacts, no formatters, no git). Read and search only.\n\nRead ${A.subagentsGuidePath} for the classification guide. Search the codebase for files relevant to this task (read at most 5), verify the chosen subagent exists per the guide, and return the classification.\n\nTASK ${task.id}: ${task.description}`,
        { model: A.quickModel, phase: 'Classify', label: `classify:${task.id}`, schema: CLASSIFY }
      )
    } catch (e) {
      log(`task ${task.id}: classify stage errored (${e && e.message ? e.message : e})`)
    }
    return safeClassification(cls, task)
  },

  // Stage 2: advisor plan review (Step 3.1)
  async (cls, task) => {
    if (!cls) return null
    let plan = null
    if (needsAdvisor(cls.complexity)) {
      plan = await agent(
        `You are the norman advisor reviewing a task plan before a worker implements it.\n\nTASK ${task.id}: ${task.description}\n\nACCEPTANCE CRITERIA:\n${task.acceptanceCriteria}\n\nCLASSIFIED FILES: ${cls.files.join(', ')}\nCONTEXT: ${cls.context}\n\nRead the relevant files. Return your recommended approach, risks the worker must watch (breaking changes, concurrency, security), and verdict PROCEED — or REVISE plus the revision the task definition needs.`,
        { model: A.advisorModel, phase: 'Advise', label: `advise:${task.id}`, schema: PLAN }
      )
    }
    return { cls, plan }
  },

  // Stage 3: implement + test-evidence gate (Steps 5, 6.1)
  async (prev, task) => {
    if (!prev) return null
    const { cls, plan } = prev
    const opts = { agentType: cls.subagent, model: A.workerModel, phase: 'Implement', label: `work:${task.id}`, schema: WORK }
    if (A.isolate) opts.isolation = 'worktree'
    let report = await agent(workerPrompt(task, cls, plan), opts)
    const noEvidence = (r) => r && r.status === 'DONE' && !task.spike && !(r.testFiles && r.testFiles.length)
    if (noEvidence(report)) {
      log(`task ${task.id}: DONE without test evidence — one retry with tests-first reminder`)
      report = await agent(workerPrompt(task, cls, plan,
        `A previous attempt${A.isolate ? ` (in ${report.workdir} — cd there and continue on that copy)` : ''} reported DONE without test evidence and was rejected. Tests are mandatory: add the missing tests for the acceptance criteria, make them pass, include testFiles and testOutput.`),
        { ...opts, isolation: undefined, label: `work-retry:${task.id}` })
      if (noEvidence(report)) {
        report = { ...report, status: 'FAILED', summary: 'Rejected twice: no test evidence. ' + report.summary }
      }
    }
    return { cls, plan, report }
  },

  // Stage 4: advisor code review + one fix round (Step 6.2)
  async (prev, task) => {
    if (!prev) return null
    let { cls, plan, report } = prev
    if (!report || report.status !== 'DONE') {
      return { task, cls, plan, report, review: null, final: report ? report.status : 'FAILED' }
    }
    if (!needsAdvisor(cls.complexity)) return { task, cls, plan, report, review: null, final: 'DONE' }

    const reviewPrompt = (rep) =>
      `You are the norman advisor reviewing completed work.\n\nTASK ${task.id}: ${task.description}\n\nACCEPTANCE CRITERIA:\n${task.acceptanceCriteria}\n\n${plan ? 'ORIGINAL APPROVED APPROACH:\n' + plan.approach + '\n\n' : ''}WORKER REPORT: ${rep.summary}\nFILES CHANGED: ${rep.filesChanged.join(', ')}\nWORKING DIRECTORY: ${rep.workdir}\n\nRead the changed files in that directory and judge the work: PASS, MINOR (log-worthy issues, not blockers), or REJECT (must be fixed before commit), with specific issues.`
    let review = await agent(reviewPrompt(report),
      { model: A.advisorModel, phase: 'Review', label: `review:${task.id}`, schema: REVIEW })

    if (review && review.quality === 'REJECT') {
      log(`task ${task.id}: review REJECT — running fix round`)
      report = await agent(workerPrompt(task, cls, plan,
        `A previous worker already implemented this task${A.isolate ? ` in ${report.workdir} — cd there and work on that copy` : ''}. Their summary: ${report.summary}\nThe advisor REJECTED the work with these issues — fix exactly these:\n${review.issues.map(i => `- ${i.file}: ${i.description}`).join('\n')}`),
        { agentType: cls.subagent, model: A.workerModel, phase: 'Review', label: `fix:${task.id}`, schema: WORK })
      review = report && report.status === 'DONE'
        ? await agent(reviewPrompt(report), { model: A.advisorModel, phase: 'Review', label: `re-review:${task.id}`, schema: REVIEW })
        : review
      if (!report || report.status !== 'DONE' || (review && review.quality === 'REJECT')) {
        return { task, cls, plan, report, review, final: 'REJECTED' }
      }
    }
    return { task, cls, plan, report, review, final: 'DONE' }
  }
)

return results
