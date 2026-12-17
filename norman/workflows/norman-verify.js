export const meta = {
  name: 'norman-verify',
  description: 'Norman verify: per-requirement verifiers, single or adversarial (3 lenses, majority vote, completeness critic)',
  phases: [
    { title: 'Verify', detail: 'one verifier per requirement, or 3 lens verifiers plus a completeness critic when verifyRigor is adversarial' },
  ],
}

const A = typeof args === 'string' ? JSON.parse(args) : args

const VERDICT = {
  type: 'object',
  required: ['requirement', 'verdict', 'evidence'],
  properties: {
    requirement: { type: 'string' },
    verdict: { enum: ['PASS', 'FAIL', 'PARTIAL'] },
    evidence: { type: 'string' },
  },
}

const verifyPrompt = (req, lens) => `You are a norman verifier. ${lens || 'Check whether this requirement is met: find the implementation, read it, confirm a test exercises the acceptance criteria, run it.'}

REQUIREMENT ${req.id}: ${req.text}
ACCEPTANCE CRITERIA:
${req.criteria}

Return PASS, FAIL, or PARTIAL with the specific evidence (files, test names, output) you found.`

const LENSES = [
  { key: 'exists',    ask: 'Does the implementation for this requirement actually exist in the codebase? Read the code — do not assume.' },
  { key: 'tested',    ask: 'Is there a test that actually exercises THIS requirement (not just adjacent code)? Read the test and confirm it asserts the criteria.' },
  { key: 'edgecases', ask: 'Do the stated edge cases and constraints hold? Try to find an input the implementation mishandles.' },
]

const CRITIQUE = {
  type: 'object',
  required: ['gaps'],
  properties: {
    gaps: {
      type: 'array',
      items: {
        type: 'object',
        required: ['requirement', 'downgradeTo', 'reason'],
        properties: {
          requirement: { type: 'string' },
          downgradeTo: { enum: ['PARTIAL', 'FAIL'] },
          reason: { type: 'string' },
        },
      },
    },
  },
}

const combine = (votes) => {
  const v = votes.filter(Boolean)
  const pass = v.filter((x) => x.verdict === 'PASS').length
  const fail = v.filter((x) => x.verdict === 'FAIL').length
  if (fail > pass) return 'FAIL'
  if (pass > v.length / 2) return 'PASS'
  return 'PARTIAL'
}

// verifyRigor: 'adversarial' runs the lens pipeline; anything else (including unset) runs single.
if (A.verifyRigor === 'adversarial') {
  // Barrier: every requirement fully judged before the critic runs.
  const judged = await parallel(A.requirements.map((req) => async () => {
    const votes = await parallel(LENSES.map((lens) => () =>
      agent(verifyPrompt(req, lens.ask),
        { model: A.advisorModel, phase: 'Verify', label: `verify:${req.id}:${lens.key}`, schema: VERDICT })))
    return {
      requirement: req.text,
      id: req.id,
      verdict: combine(votes),
      evidence: votes.filter(Boolean).map((x) => `[${x.verdict}] ${x.evidence}`).join('\n'),
    }
  }))

  const critique = await agent(
    `You are the norman completeness critic. Per-requirement verdicts so far:\n${JSON.stringify(judged, null, 2)}\n\nDONE TASKS:\n${A.doneTasks}\n\nFind what the per-requirement sweep structurally cannot: acceptance criteria that no test actually exercises, requirements with no implementation, anything claimed DONE without evidence. Return only genuine gaps, each as the requirement to downgrade to PARTIAL or FAIL with the reason.`,
    { model: A.advisorModel, phase: 'Verify', label: 'completeness-critic', schema: CRITIQUE })

  return { judged, critique }
}

const results = await parallel(A.requirements.map((req) => () =>
  agent(verifyPrompt(req), { model: A.advisorModel, phase: 'Verify', label: `verify:${req.id}`, schema: VERDICT })
))
return { judged: results.filter(Boolean), critique: null }
