# intent

Static analysis to find Go refactorings in uncommitted or committed changes, so refactorings can later be split out from functional changes.

MVP detects five local refactorings with `go-git` (no `git` CLI):

- rename variable (including params)
- extract variable / inline variable
- extract function / inline function

## CLI

```sh
go run .                      # auto scope, text output
go run . --scope staged      # HEAD versus the index only
go run . --scope worktree    # HEAD versus the worktree even if staged
go run . --commit HEAD       # that commit versus its first parent
go run . --commit abc123
go run . --format json       # machine-readable report
go run . --repo /path/to/repo
```

Scope rule: when staged changes are present only the staged set is observed; otherwise the worktree set is observed.
Pass `--commit <rev>` to observe a commit versus its parent instead.
The observed scope is always printed so reports cannot be mistaken for each other.
Each finding is `file:line: description` using a 1-based line in the after source.

Safety: the CLI only reads the repository (status, HEAD, index blobs, worktree files, commit trees).
It never stages, commits, resets, or edits anything, so a failed run leaves the repo untouched.
Repositories with conflict markers are refused instead of half-reported.
Linked worktrees are opened with git `commondir` support so HEAD and objects resolve from the shared repository.

## Layout

- `internal/refactor`: pure detection on `FileChange{Path, Before, After}`.
  `Detect` handles one file, `DetectChanges` runs many files concurrently.
- `internal/gitchange`: `WorktreeChanges` (HEAD vs worktree),
  `StagedChanges` (HEAD vs index), `ObserveChanges` (staged when any are staged, else worktree), and `CommitChanges` (commit vs parent).
- `internal/cli`: cobra/fang command; `Run` takes an opened repo plus writers so tests stay hermetic. `main.go` only wires signals and exit codes.

Only `go-billy` (via `go-git`) is used for filesystems.
Tests use `memfs.New()` + `memory.NewStorage()` for hermetic in-memory repos.

## Example

```go
changes, _ := gitchange.WorktreeChanges(repo)
findings, _ := refactor.DetectChanges(changes)
for _, r := range findings {
    fmt.Printf("%s:%d: %s\n", r.Path(), r.Line(), r.Describe())
}
```

## Limits (MVP)

- Same-file, locals only; no cross-file moves.
- Expression/function matching is syntactic, not `go/types` precise.
- Trivial `x` / `42` variable extracts are ignored to reduce noise.
- Param-renamed function extracts may miss.

## Releases

Push a `v*` tag to cut a release.
The Release workflow builds `intent` for Linux and macOS on `amd64` and `arm64`, attaches the archives and `checksums.txt` to a draft GitHub release, and publishes it; publishing then updates the `intent` formula in `nnutter/homebrew-tap` via the Update Tap workflow.
Tag `master`, never a feature branch.

## Checks

```sh
mise install
mise run setup                # install hk hooks through mise
mise run fix                  # fix all files (or pass file paths)
mise run check                # run the shared checks without fixes
mise run test                 # tests with coverage
mise run ci-tests             # race detector and shuffled tests
```

`hk.pkl` selects the Go, TOML, and YAML hooks from `nnutter/hk-config` v2.12.0-0, matched to hk 2.12.0 in `mise.toml`.
Development tools are installed by mise, not kept in the application's Go module.
CI runs the same checks as local development.
The commit-message hook uses Timber to add a Change-Id.
