// Test harness for the Workflow scripts in norman/workflows. compileWorkflow turns
// a script into an async function; runWorkflow runs it with stub globals whose
// agent() is scripted per test. Importing this module has no side effects.
import { readFileSync } from 'node:fs'
import { dirname, join, isAbsolute } from 'node:path'
import { fileURLToPath } from 'node:url'

const AsyncFunction = (async () => {}).constructor

/** Scripts are run from the real tree unless WORKFLOW_DIR points at a scratch copy. */
export const workflowDir = () =>
  process.env.WORKFLOW_DIR || join(dirname(fileURLToPath(import.meta.url)), '..', 'norman', 'workflows')

/**
 * Compile a Workflow script body (`export` stripped, top-level await/return allowed).
 * @param {string} src
 * @returns {Function} async function (args, agent, pipeline, parallel, log)
 */
export function compileWorkflow(src) {
  const body = src.replace(/^export\s+(?=const|let|function|async)/gm, '')
  return new AsyncFunction('args', 'agent', 'pipeline', 'parallel', 'log', body)
}

/**
 * Build an agent script from a label-prefix table. The longest matching prefix wins;
 * a value may be a function (prompt, opts, callIndex) or a constant. An unmatched
 * label throws, so a renamed or new agent call fails the test loudly.
 * @param {Record<string, unknown>} table
 */
export function route(table) {
  const seen = {}
  return (prompt, opts) => {
    const label = (opts && opts.label) || ''
    const key = Object.keys(table).filter((k) => label.startsWith(k)).sort((a, b) => b.length - a.length)[0]
    if (key === undefined) throw new Error(`harness: no route for agent label "${label}"`)
    const n = (seen[key] = (seen[key] || 0) + 1)
    const v = table[key]
    return typeof v === 'function' ? v(prompt, opts, n) : v
  }
}

/**
 * Run a workflow script with stub globals.
 * @param {string} file script name inside the workflow dir, or an absolute path
 * @param {object|string} args
 * @param {(prompt: string, opts: object) => unknown} script returns the agent result
 * @returns {Promise<{result: unknown, calls: {prompt: string, opts: object}[], logs: string[]}>}
 */
export async function runWorkflow(file, args, script) {
  const path = isAbsolute(file) ? file : join(workflowDir(), file)
  const fn = compileWorkflow(readFileSync(path, 'utf8'))
  const calls = []
  const logs = []
  const agent = async (prompt, opts = {}) => {
    calls.push({ prompt, opts })
    return script(prompt, opts)
  }
  // Same contract as the Workflow tool: stage 1 gets (item), later stages get
  // (prev, item); a throwing stage turns that item into null and ends it.
  const pipeline = (items, ...stages) => {
    if (!Array.isArray(items)) throw new Error('pipeline expects an array as the first argument')
    return Promise.all(items.map(async (item) => {
      let prev
      try {
        for (let i = 0; i < stages.length; i++) prev = i === 0 ? await stages[i](item) : await stages[i](prev, item)
        return prev
      } catch {
        return null
      }
    }))
  }
  const parallel = (thunks) => Promise.all(thunks.map(async (t) => { try { return await t() } catch { return null } }))
  const log = (msg) => { logs.push(String(msg)) }
  const result = await fn(args, agent, pipeline, parallel, log)
  return { result, calls, logs }
}
