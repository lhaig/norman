#!/bin/sh
# Checks that norman/references/workflow.md stays a calling contract: no script
# bodies, under 8 KB, and no pointer to a "reference script".
set -u
cd "$(dirname "$0")/.." || exit 1
fail=0
doc=norman/references/workflow.md
size=$(wc -c < "$doc")
[ "$size" -lt 8192 ] || { echo "FAIL: $doc is $size bytes (limit 8192)"; fail=1; }
if grep -q '^```js$' "$doc"; then echo "FAIL: $doc contains a js block"; fail=1; fi
if grep -rniq 'reference script' norman/; then echo "FAIL: 'reference script' still referenced in norman/"; fail=1; fi
size=$(wc -c < norman/SKILL.md)
[ "$size" -lt 7400 ] || { echo "FAIL: SKILL.md is $size bytes (limit 7400)"; fail=1; }
for f in references/continue.md references/verify.md references/security.md; do
  grep -q 'scriptPath' "norman/$f" || { echo "FAIL: $f does not mention scriptPath"; fail=1; }
done
grep -q 'scriptPath' norman/SKILL.md || { echo "FAIL: SKILL.md does not mention scriptPath"; fail=1; }
cont=norman/references/continue.md
for c in 'norman-state config-check' 'norman-state next --json' 'norman-state start' 'norman-state done' 'norman-state block'; do
  grep -qF "$c" "$cont" || { echo "FAIL: continue.md does not call '$c'"; fail=1; }
done
for c in 'git mv' 'Update the task row in `prds/TASKS.md`' 'Append to `prds/progress.md`'; do
  if grep -qF "$c" "$cont"; then echo "FAIL: continue.md still instructs '$c'"; fail=1; fi
done
for c in 'norman-state' 'make install' 'scripts/check-norman-state.sh'; do
  grep -qF "$c" norman/SKILL.md || { echo "FAIL: SKILL.md does not mention '$c'"; fail=1; }
done
[ "$fail" -eq 0 ] && echo "ok: workflow docs"
exit "$fail"
