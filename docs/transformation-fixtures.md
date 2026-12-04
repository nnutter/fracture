# Synthetic transformation fixtures

`TestCheckTransformations` drives the real `fracture check` command against small Git worktrees composed from a synthetic Go module.

```text
internal/cli/testdata/transformations/
  go.mod.txt
  <edit>/
    case.json
    before/
      sample.go.txt
    after/
      sample.go.txt
      ...
```

The test embeds both source trees and removes the final `.txt` suffix when it materializes each tree.
Omitting a path from one tree represents a file addition or deletion.
The harness stages added files so `fracture check HEAD` includes them in the comparison.
Each pair mounts its edits in separate package paths so the examples can use the same filenames and identifiers.
The harness adjusts imports under the shared module path to follow those paths.
Use a standalone fixture for changes that interact within a single file or package.

## Adding an example

1. Write the smallest before tree that triggers the edit, and copy it and the shared `go.mod` into a temporary module.
1. Apply the edit with gopls v0.24.0, then save the resulting file tree.
1. Record the command or LSP action, selection, and relevant settings in `origin`.
1. Write the expected findings and residual files from the operation that produced the edit.
1. Set `difficulty` on unimplemented cases, and remove it when the case can pass through the public command.

`findings` specifies each refactor's kind, after-file path, one-based after-line, and description.
`remaining` specifies the paths that should still differ after replaying the expected refactors.
An edit that belongs entirely in the other changes lists its changed paths under `remaining`.
A pure refactor lists its findings so the same fixture can assert them when it is combined with an unrelated edit.
The exercise uses the actual JSON contract of `fracture check`, which emits findings and remaining paths only for mixed changes and exits with status 1 for those cases.

The suite runs each matrix entry once, twice in distinct packages, and alongside every other entry.
It repeats those combinations with an independent behavior change.
`"role": "standalone"` preserves the snapshot's repository paths for workspace edits or changes captured together in one tree.
Omit `role` or set it to `"matrix"` to include the fixture in the automatic combinations.
The fixture with `"role": "other-change"` supplies the independent behavior edit.
Standalone examples also run with the independent behavior change.
One standalone case changes the initializer on the same line as a rename, so the suite also covers edits that a Git hunk cannot separate by line.

## Detection difficulty

| Class | Main requirement |
| --- | --- |
| 1 | Match local syntax or trivia in one file. |
| 2 | Track references, evaluation, or data flow within a function or package. |
| 3 | Match signatures, declarations, or paths across files or packages. |
| 4 | Account for behavior that depends on type, runtime, workspace, or module information. |

Each unsupported fixture records the class and the specific work it requires in a string such as `"2 (track bindings across a scope)"`.
The subtest prints that information with `t.Skip`.
The tests read only the embedded fixture data and use the existing in-process CLI and Git helpers.
Workspace and module commands run during fixture capture, so replay needs neither gopls nor a network connection.
For future `fracture fix` cases, the before and after snapshots can be reused with explicit expected intermediate and final trees when the test needs to distinguish generated or handwritten test edits.
