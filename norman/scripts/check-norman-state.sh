#!/bin/sh
# Checks that the norman-state on PATH is new enough for this norman checkout.
# Exit 0: usable (or the version cannot be checked, with a note). Exit 1: missing
# or built before the last change to tools/norman-state; the message gives the
# build command. It never builds anything itself.
set -u

dir=$(cd "$(dirname "$0")" && pwd -P) || exit 1 # resolves the skill symlink
repo=$(dirname "$(dirname "$dir")")
build="make -C '$repo' norman-state"

rebuild() {
  echo "$1"
  if command -v go >/dev/null 2>&1; then
    echo "Build it with: $build"
  else
    echo "Building it needs Go (https://go.dev/dl/). Then run: $build"
  fi
  exit 1
}

if ! command -v norman-state >/dev/null 2>&1; then
  if [ -x "$HOME/.local/bin/norman-state" ]; then
    echo "norman-state is in $HOME/.local/bin, which is not on PATH. Add that folder to PATH."
    exit 1
  fi
  rebuild "norman-state is not installed."
fi

out=$(norman-state version 2>/dev/null) || rebuild "norman-state is too old to report its version."
ver=${out#norman-state }
ver=${ver%-dirty}

last=$(git -C "$repo" log -1 --format=%H -- tools/norman-state 2>/dev/null)
if [ -z "$last" ]; then
  echo "norman-state $ver (cannot check it: $repo is not a git checkout of norman)"
  exit 0
fi

# Version is git describe output: <hash>, <tag> or <tag>-<n>-g<hash>.
case $ver in
  dev | "" | -*) rebuild "norman-state $ver has no build version." ;;
  *-g[0-9a-f]*) rev=${ver##*-g} ;;
  *) rev=$ver ;;
esac
built=$(git -C "$repo" rev-parse --verify --quiet "$rev^{commit}" 2>/dev/null) ||
  rebuild "norman-state $ver was not built from this norman checkout."
git -C "$repo" merge-base --is-ancestor "$last" "$built" 2>/dev/null ||
  rebuild "norman-state $ver is older than this norman checkout (tools/norman-state changed in $(git -C "$repo" log -1 --format=%h "$last"))."
echo "norman-state $ver ok"
