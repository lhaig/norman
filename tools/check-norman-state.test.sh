#!/bin/sh
# Tests norman/scripts/check-norman-state.sh against a throwaway git repo and
# fake norman-state binaries.
set -u
src=$(cd "$(dirname "$0")/.." && pwd -P)/norman/scripts/check-norman-state.sh
tmp=$(mktemp -d) || exit 1
tmp=$(cd "$tmp" && pwd -P) # macOS: /var is a link to /private/var
trap 'rm -rf "$tmp"' EXIT
fail=0

repo=$tmp/repo
mkdir -p "$repo/norman/scripts" "$repo/tools/norman-state" "$tmp/bin" "$tmp/home"
cp "$src" "$repo/norman/scripts/"
g() { git -C "$repo" -c user.name=t -c user.email=t@example.invalid -c commit.gpgsign=false "$@" >/dev/null; }
g init -q
echo a >"$repo/tools/norman-state/main.go"; g add -A; g commit -qm one
old=$(git -C "$repo" rev-parse --short HEAD)
echo b >"$repo/tools/norman-state/main.go"; g commit -qam two
tools=$(git -C "$repo" rev-parse --short HEAD)
echo c >"$repo/README.md"; g add -A; g commit -qm docs
docs=$(git -C "$repo" rev-parse --short HEAD)
g tag v1.0 "$tools"

# fake VERSION: a norman-state that prints VERSION (or fails when VERSION is "fail")
fake() {
  rm -f "$tmp/bin/norman-state"
  [ "$1" = none ] && return
  if [ "$1" = fail ]; then printf '#!/bin/sh\nexit 2\n' >"$tmp/bin/norman-state"
  else printf '#!/bin/sh\necho "norman-state %s"\n' "$1" >"$tmp/bin/norman-state"; fi
  chmod +x "$tmp/bin/norman-state"
}
# check NAME WANT_RC PATTERN [SCRIPT]
check() {
  out=$(HOME="$tmp/home" PATH="$tmp/bin:/usr/bin:/bin:$(dirname "$(command -v git)")" sh "${4:-$repo/norman/scripts/check-norman-state.sh}" 2>&1)
  rc=$?
  if [ "$rc" -ne "$2" ] || ! printf '%s' "$out" | grep -q -- "$3"; then
    echo "FAIL: $1: rc=$rc (want $2), output: $out"; fail=1
  fi
}

fake none;            check missing-no-go 1 "needs Go.*make -C '$repo' norman-state"
printf '#!/bin/sh\n' >"$tmp/bin/go"; chmod +x "$tmp/bin/go"
                      check missing 1 "^Build it with: make -C '$repo' norman-state"
mkdir -p "$tmp/home/.local/bin"; printf '#!/bin/sh\n' >"$tmp/home/.local/bin/norman-state"; chmod +x "$tmp/home/.local/bin/norman-state"
                      check not-on-path 1 'not on PATH'
rm -rf "$tmp/home/.local"
fake fail;            check no-version-cmd 1 'too old'
fake dev;             check dev 1 'no build version'
fake "$old";          check stale 1 "older than this norman checkout"
fake "$old-dirty";    check stale-dirty 1 "make -C '$repo' norman-state"
fake "$tools";        check current 0 ' ok$'
fake "$docs";         check newer-docs-only 0 ' ok$'
fake "$tools-dirty";  check current-dirty 0 ' ok$'
fake v1.0;            check tag 0 ' ok$'
fake "v1.0-1-g$docs"; check describe 0 ' ok$'
fake "v0.9-3-g$old";  check describe-stale 1 'older'
fake deadbeef;        check unknown-commit 1 'not built from this norman checkout'
fake --all;           check option-like 1 'no build version'

# A copy outside any git checkout cannot check, and says so without failing.
mkdir -p "$tmp/plain/norman/scripts"; cp "$src" "$tmp/plain/norman/scripts/"
fake "$tools";        check no-git 0 'cannot check' "$tmp/plain/norman/scripts/check-norman-state.sh"

# Reached through a symlinked skill folder, it still finds the repo.
ln -s "$repo/norman" "$tmp/skill"
fake "$old";          check via-symlink 1 "make -C '$repo' norman-state" "$tmp/skill/scripts/check-norman-state.sh"

[ "$fail" -eq 0 ] && echo "ok: check-norman-state"
exit "$fail"
