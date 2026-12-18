// Runs the real norman/workflows/*.js logic against stubbed agents (see
// workflow-harness.mjs). Set WORKFLOW_DIR to point at a scratch copy.
import { test } from 'node:test'
import assert from 'node:assert/strict'
import { runWorkflow, route } from './workflow-harness.mjs'

const labels = (calls, prefix) => calls.map((c) => c.opts.label).filter((l) => l && l.startsWith(prefix))
const callOf = (calls, prefix) => calls.find((c) => c.opts.label && c.opts.label.startsWith(prefix))

// ---------------- continue ----------------
const task = (over = {}) => ({ id: '1.1', description: 'do the thing', acceptanceCriteria: 'it works', ...over })
const continueArgs = (over = {}) => ({
  tasks: [task()],
  commands: { build: 'b', test: 't', lint: 'l' },
  projectRules: 'rules', patterns: 'pats', subagentsGuidePath: '/guide.md',
  quickModel: 'q', advisorModel: 'a', workerModel: 'w',
  isolate: false, advisorMode: 'always',
  knownSubagents: ['golang-pro', 'general-purpose'],
  ...over,
})
const cls = (subagent = 'golang-pro') => ({ subagent, files: ['f.go'], context: 'ctx', complexity: 'high' })
const done = (extra = {}) => ({ status: 'DONE', filesChanged: ['f.go'], summary: 'did it', workdir: '/w', testFiles: ['f_test.go'], testOutput: 'ok', ...extra })
const plan = { approach: 'APPROACH-MARKER', risks: 'none', verdict: 'PROCEED' }
const review = (quality) => ({ quality, issues: quality === 'REJECT' ? [{ file: 'f.go', description: 'bad' }] : [] })
const runContinue = (argsOver, table) => runWorkflow('norman-continue.js', continueArgs(argsOver), route(table))

test('continue: unknown classifier agent falls back to general-purpose (M4)', async () => {
  const { result, calls, logs } = await runContinue({}, {
    'classify:': cls('no-such-agent'), 'advise:': plan, 'work:': done(), 'review:': review('PASS'),
  })
  assert.equal(callOf(calls, 'work:').opts.agentType, 'general-purpose')
  assert.ok(logs.some((l) => l.includes('unknown agent "no-such-agent"') && l.includes('general-purpose')))
  assert.equal(result[0].final, 'DONE')
})

test('continue: per-task agentType skips classify and is validated', async () => {
  const table = { 'advise:': plan, 'work:': done(), 'review:': review('PASS') }
  const ok = await runContinue({ tasks: [task({ agentType: 'golang-pro' })] }, table)
  assert.deepEqual(labels(ok.calls, 'classify:'), [])
  assert.equal(callOf(ok.calls, 'work:').opts.agentType, 'golang-pro')

  const bad = await runContinue({ tasks: [task({ agentType: 'bogus' })] }, table)
  assert.deepEqual(labels(bad.calls, 'classify:'), [])
  assert.equal(callOf(bad.calls, 'work:').opts.agentType, 'general-purpose')
  assert.ok(bad.logs.some((l) => l.includes('task agentType "bogus"')))
})

test('continue: DONE without testFiles retries once then FAILED (M5)', async () => {
  const { result, calls } = await runContinue({}, {
    'classify:': cls(), 'advise:': plan,
    'work:': done({ testFiles: undefined }), 'work-retry:': done({ testFiles: [] }),
  })
  assert.equal(labels(calls, 'work:').length, 1)
  assert.equal(labels(calls, 'work-retry:').length, 1)
  assert.equal(labels(calls, 'review:').length, 0)
  assert.equal(result[0].final, 'FAILED')
})

test('continue: DONE without testFiles then retry with tests proceeds to review', async () => {
  const { result, calls } = await runContinue({}, {
    'classify:': cls(), 'advise:': plan,
    'work:': done({ testFiles: undefined }), 'work-retry:': done(), 'review:': review('PASS'),
  })
  assert.equal(labels(calls, 'work-retry:').length, 1)
  assert.equal(result[0].final, 'DONE')
})

test('continue: REJECT then REJECT on re-review ends REJECTED (M6)', async () => {
  const { result, calls } = await runContinue({}, {
    'classify:': cls(), 'advise:': plan, 'work:': done(), 'review:': review('REJECT'),
    'fix:': done(), 're-review:': review('REJECT'),
  })
  assert.equal(result[0].final, 'REJECTED')
  const seq = calls.map((c) => c.opts.label.split(':')[0])
  assert.deepEqual(seq, ['classify', 'advise', 'work', 'review', 'fix', 're-review'])
})

test('continue: REJECT then PASS on re-review ends DONE', async () => {
  const { result } = await runContinue({}, {
    'classify:': cls(), 'advise:': plan, 'work:': done(), 'review:': review('REJECT'),
    'fix:': done(), 're-review:': review('PASS'),
  })
  assert.equal(result[0].final, 'DONE')
})

test('continue: clean PASS path ends DONE and passes the advisor approach to the worker', async () => {
  const { result, calls } = await runContinue({}, {
    'classify:': cls(), 'advise:': plan, 'work:': done(), 'review:': review('PASS'),
  })
  assert.equal(result[0].final, 'DONE')
  assert.equal(labels(calls, 'fix:').length + labels(calls, 're-review:').length, 0)
  assert.ok(callOf(calls, 'work:').prompt.includes('APPROACH-MARKER'))
})

test('continue: args may arrive as a JSON string', async () => {
  const { result } = await runContinue({}, {
    'classify:': cls(), 'advise:': plan, 'work:': done(), 'review:': review('PASS'),
  })
  const str = await runWorkflow('norman-continue.js', JSON.stringify(continueArgs()), route({
    'classify:': cls(), 'advise:': plan, 'work:': done(), 'review:': review('PASS'),
  }))
  assert.equal(str.result[0].final, result[0].final)
})

// ---------------- verify ----------------
const reqs = [{ id: 'R1', text: 'one', criteria: 'c1' }, { id: 'R2', text: 'two', criteria: 'c2' }]
const verdict = { requirement: 'x', verdict: 'PASS', evidence: 'e' }

test('verify: adversarial runs 3 lenses per requirement plus the critic (M7)', async () => {
  const { calls, result } = await runWorkflow('norman-verify.js',
    { requirements: reqs, verifyRigor: 'adversarial', advisorModel: 'a', doneTasks: 'x' },
    route({ 'verify:': verdict, 'completeness-critic': { gaps: [] } }))
  assert.deepEqual(labels(calls, 'verify:').sort(), [
    'verify:R1:edgecases', 'verify:R1:exists', 'verify:R1:tested',
    'verify:R2:edgecases', 'verify:R2:exists', 'verify:R2:tested'])
  assert.equal(labels(calls, 'completeness-critic').length, 1)
  assert.ok(result.critique)
})

for (const rigor of [undefined, 'single']) {
  test(`verify: verifyRigor ${rigor} runs one verifier per requirement and no critic (M7)`, async () => {
    const { calls, result } = await runWorkflow('norman-verify.js',
      { requirements: reqs, verifyRigor: rigor, advisorModel: 'a' }, route({ 'verify:': verdict }))
    assert.deepEqual(labels(calls, 'verify:').sort(), ['verify:R1', 'verify:R2'])
    assert.equal(labels(calls, 'completeness-critic').length, 0)
    assert.equal(result.critique, null)
  })
}

// ---------------- secure ----------------
test('secure: edgecases lens prompt carries args.states (M8)', async () => {
  const { calls } = await runWorkflow('norman-secure.js', {
    prds: ['prds/prd-thing.md'], areas: [], states: 'STATE-SENTINEL-42', repo: 'r', context: 'c',
    product: 'p', routeFiles: 'routes.go', maxPerPrd: 5,
  }, route({
    'extract:': { requirements: [{ id: 'thing:US-1', text: 't', criteria: 'c' }], omitted: 0 },
    'verify:': { verdict: 'FAIL', evidence: 'e' },
    'critic:': { gaps: [] },
  }))
  assert.deepEqual(labels(calls, 'verify:').sort(),
    ['verify:thing:US-1:edgecases', 'verify:thing:US-1:exists', 'verify:thing:US-1:tested'])
  assert.ok(callOf(calls, 'verify:thing:US-1:edgecases').prompt.includes('STATE-SENTINEL-42'))
})

test('secure: extract runs on quickModel, every other stage on advisorModel', async () => {
  const { calls } = await runWorkflow('norman-secure.js', {
    prds: ['prds/prd-thing.md'], areas: [{ key: 'authz', name: 'Authz', brief: 'b' }],
    states: 's', repo: 'r', context: 'c', product: 'p', routeFiles: 'routes.go', maxPerPrd: 5,
    advisorModel: 'ADV', quickModel: 'QUICK',
  }, route({
    'extract:': { requirements: [{ id: 'thing:US-1', text: 't', criteria: 'c' }], omitted: 0 },
    'verify:': { verdict: 'PASS', evidence: 'e', tests: ['t_test.go'] },
    'mutate:': { results: [] },
    'audit:': { coverage: 'all', findings: [{ title: 'x', severity: 'HIGH', file: 'f.go', scenario: 's', evidence: 'e' }] },
    'confirm:': { confirmed: true, reason: 'r', severity: 'HIGH' },
    'critic:': { gaps: [] },
  }))
  for (const p of ['extract:', 'verify:', 'mutate:', 'audit:', 'confirm:', 'critic:']) {
    assert.ok(labels(calls, p).length > 0, `no ${p} call`)
  }
  for (const c of calls) {
    const want = c.opts.label.startsWith('extract:') ? 'QUICK' : 'ADV'
    assert.equal(c.opts.model, want, `${c.opts.label} ran on ${c.opts.model}`)
  }
})

test('harness: an unrouted agent label fails loudly', async () => {
  const { result } = await runWorkflow('norman-verify.js',
    { requirements: reqs, advisorModel: 'a' }, route({ nothing: null }))
  // parallel() maps the throw to null, so the unrouted call must not produce a verdict
  assert.deepEqual(result.judged, [])
  // and the route itself must throw, not quietly return undefined
  await assert.rejects(async () => route({ nothing: null })('p', { label: 'verify:x' }), /no route/)
})
