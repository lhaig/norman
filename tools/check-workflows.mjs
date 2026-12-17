// Parse check for Workflow scripts. The scripts use `export const meta`, top-level
// await and top-level return, which `node --check` rejects, so each file is
// compiled (not run) as the body of an async function. This only proves the
// script parses; it does not catch runtime or naming errors.
import { readFileSync } from 'node:fs'

const AsyncFunction = (async () => {}).constructor
const files = process.argv.slice(2)
if (files.length === 0) {
  console.error('usage: check-workflows.mjs <file.js>...')
  process.exit(2)
}

let failed = false
for (const file of files) {
  try {
    const src = readFileSync(file, 'utf8').replace(/^export\s+(?=const|let|function|async)/gm, '')
    new AsyncFunction('args', 'agent', 'pipeline', 'parallel', 'log', src)
    console.log(`ok ${file}`)
  } catch (err) {
    failed = true
    console.error(`FAIL ${file}: ${err.message}`)
  }
}
process.exit(failed ? 1 : 0)
