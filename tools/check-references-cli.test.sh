#!/bin/sh
# Checks that plan/maintenance/verify/security/state references drive prds/ state
# through norman-state. (config.go vs the schema table: tools/norman-state/schema_doc_test.go.)
set -u
cd "$(dirname "$0")/.." || exit 1
fail=0
r=norman/references
need() { grep -q -- "$2" "$r/$1" || { echo "FAIL: $1 lacks: $2"; fail=1; }; }
deny() { ! grep -qE -- "$2" "$r/$1" || { echo "FAIL: $1 still matches: $2"; fail=1; }; }

need plan.md 'norman-state add-phase'
need plan.md 'norman-state import-prd'
# Mode 3: import-prd precedes add-phase
a=$(grep -n 'norman-state import-prd' $r/plan.md | head -1 | cut -d: -f1)
b=$(grep -n 'norman-state add-phase' $r/plan.md | tail -1 | cut -d: -f1)
[ "$a" -lt "$b" ] || { echo "FAIL: plan.md import-prd must precede add-phase in Mode 3"; fail=1; }
need maintenance.md 'norman-state prune --json'
need maintenance.md 'norman-state prune --apply'
need maintenance.md 'norman-state upgrade'
need maintenance.md '--fix-invalid'
need maintenance.md 'tools/norman-state/config.go'
need maintenance.md '^## *Mode 7\|Mode 7'
for f in verify.md security.md; do
  need $f 'norman-state add-phase'
  need $f 'prds/backlog/'
done
deny verify.md 'update TASKS\.md notes'
need continue.md 'scripts/check-norman-state.sh'
deny continue.md 'command -v norman-state'
need state.md 'norman-state. is the only writer of TASKS.md, TASKS-archive.md and PRD folder moves'
deny state.md 'context budget'
deny state.md 'PRD Lifecycle'
# no git mv outside continue.md
if grep -rn 'git mv' $r --exclude=continue.md | grep -v 'import-prd' | grep -v 'never hand-edit or git mv'; then
  echo "FAIL: stray git mv instruction"; fail=1
fi
[ "$fail" -eq 0 ] && echo "ok: reference CLI wiring"
exit "$fail"
