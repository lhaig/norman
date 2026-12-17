// Parse check for Workflow scripts. The scripts use `export const meta`, top-level
// await and top-level return, which `node --check` rejects, so each file is
// compiled (not run) as the body of an async function. This only proves the
// script parses; it does not catch runtime or naming errors.
import { readFileSync } from 'node:fs'
import { compileWorkflow } from './workflow-harness.mjs'

const files = process.argv.slice(2)
if (files.length === 0) {
  console.error('usage: check-workflows.mjs <file.js>...')
  process.exit(2)
}

let failed = false
for (const file of files) {
  try {
    compileWorkflow(readFileSync(file, 'utf8'))
    console.log(`ok ${file}`)
  } catch (err) {
    failed = true
    console.error(`FAIL ${file}: ${err.message}`)
  }
}
process.exit(failed ? 1 : 0)
