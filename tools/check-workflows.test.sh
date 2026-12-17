#!/bin/sh
# Exercises tools/check-workflows.mjs against a valid and a broken fixture.
set -eu
here=$(cd "$(dirname "$0")" && pwd)
tmp=$(mktemp -d)
trap 'rm -rf "$tmp"' EXIT
cat > "$tmp/good.js" <<'EOF'
export const meta = { name: 'x' }
const A = typeof args === 'string' ? JSON.parse(args) : args
const r = await agent('hi')
return r
EOF
cat > "$tmp/bad.js" <<'EOF'
export const meta = { name: 'x' }
const r = await agent('hi'
return r
EOF
node "$here/check-workflows.mjs" "$tmp/good.js" >/dev/null || { echo "FAIL: valid fixture rejected"; exit 1; }
if node "$here/check-workflows.mjs" "$tmp/bad.js" >/dev/null 2>&1; then echo "FAIL: broken fixture accepted"; exit 1; fi
if node "$here/check-workflows.mjs" "$tmp/bad.js" "$tmp/good.js" >/dev/null 2>&1; then echo "FAIL: broken file followed by a valid one accepted"; exit 1; fi
if node "$here/check-workflows.mjs" >/dev/null 2>&1; then echo "FAIL: no args accepted"; exit 1; fi
if node "$here/check-workflows.mjs" "$tmp/missing.js" >/dev/null 2>&1; then echo "FAIL: missing file accepted"; exit 1; fi
echo "check-workflows: ok"
