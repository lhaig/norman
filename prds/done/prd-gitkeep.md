# PRD: keep the prds/ folders in git with .gitkeep

## Problem

Git does not track empty directories. `prds/research/`, `backlog/`, `active/` and `done/` are often empty, so they are missing from a fresh clone, and `norman-state migrate` reports them as folders to create on every machine and in every project (13 of 31 projects in the 2026-12-19 survey).

## Functional requirements

- FR-1: `norman-state migrate` plans an empty `.gitkeep` in each of the four folders that lacks one, creating the folder too when it is missing. A folder that exists without `.gitkeep` counts as a change, so "nothing to do" needs all four files. The dry run lists each file (`file: would create prds/<folder>/.gitkeep`), the JSON output lists them, and `--apply` writes them, undoing them like the other writes when a later step fails. An existing `.gitkeep` is never rewritten.
- FR-2: When `start`, `done` or `import-prd` create one of the four folders, they also create its `.gitkeep`.
- FR-3: `plan.md` (setup creates the four folders with an empty `.gitkeep` each), `maintenance.md` (migrate adds `.gitkeep`) and `state.md` say so.

## Acceptance criteria

- Table-driven tests: a missing folder, a folder without `.gitkeep`, a folder with `.gitkeep` (not rewritten), a second run reports nothing to do, a failed later write removes the new `.gitkeep` files.
- Golden migrate fixtures updated.
- `go test ./...`, `go vet ./...` and `gosec ./...` pass in `tools/norman-state`.
