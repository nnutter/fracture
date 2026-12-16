# fracture

Use fracture to find and split out Go refactors mixed with other edits before sending a change for review.

Fracture recognizes unambiguous local variable renames and selected syntax rewrites, including quote conversions, removal of self-assignments and blank bindings, and omission of redundant composite literal types.
It uses go-git to inspect Git repositories, including linked worktrees.

## Quick start

```sh
go run . check HEAD~1...HEAD
go run . fix --dry-run
go run . fix
```

Run `fracture check` to inspect unstaged changes, or pass `--staged` (alias `--cached`) to inspect the index against `HEAD`.
Pass a commit such as `HEAD` to compare it with the working directory, or combine the commit with `--staged` to compare it with the index.
Local checks exclude untracked files.
Pass `A...B` to inspect the commits reachable from `B` after the merge base with `A`.
Fracture compares each commit with its first parent and prints a report per commit in parent-before-child order.
With `--format json`, a range produces an array of reports.
Use `--format json` for a machine-readable report and `--repo` to select a repository.
The check exits with status 0 when it finds no supported mixed refactors, 1 when it reports a mixed change, and 2 when the check fails.

Run `fracture fix` from a clean branch to split a mixed `HEAD` into a refactor commit followed by the original message and remaining edits.
Fix requires an unsigned commit with exactly one parent and uses Git to update the branch and record the previous tip in the reflog.
The final commit has the same tree as the original `HEAD`.

## Analysis metrics

`fracture check` and `fracture fix` append one JSON object per run to `$XDG_STATE_HOME/analysis-metrics/events.jsonl`, or to `~/.local/state/analysis-metrics/events.jsonl` when `XDG_STATE_HOME` is unset.
The shared analysis-metrics schema records the mode, exit status, timing, analyzed files, and per-refactor diagnostic or fixed counts.
Pass `--no-metrics` or set `ANALYSIS_METRICS_DISABLE=1` to skip recording, and set `ANALYSIS_METRICS_PATH` to write to another file.
Set `ANALYSIS_CONTEXT` to label the invocation context; otherwise fracture records `ci`, `hook`, or `manual`.

## Releases

Push a `v*` tag to cut a release.
The Release workflow builds `fracture` for Linux and macOS on `amd64` and `arm64`, attaches the archives and `checksums.txt` to a draft GitHub release, and publishes it; publishing then updates the `fracture` formula in `nnutter/homebrew-tap` via the Update Tap workflow.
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
