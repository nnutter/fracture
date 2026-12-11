---
name: fracture
description: Address refactorings that `fracture check` reports mixed with other edits by replaying each one on the parent commit with gopls MCP tools (or `gofmt -r` rules) and committing it separately, then reapplying the remaining edits so the final tree matches the original. Use when `fracture check` or `fracture fix` reports a mixed change, when asked to split refactorings out of a Go commit, or when a finding kind such as a rename, extract, inline, move, or analyzer rewrite must be reproduced commit-by-commit.
---

# Fracture: Replay Refactors from the Parent Commit

## Goal

Fracture reports refactorings that are mixed with other edits in one change.
Address each finding by reproducing that refactoring, and only that refactoring, on the parent commit.
Commit refactors one at a time, before the remaining edits.
The final tree must be identical to the original target tree.

## First, Look for the gopls MCP Tools

Before hand-editing any Go code, search the available tools for a gopls MCP server.
Tool names vary by harness and may be namespaced, so search rather than assuming one exact name.
Known gopls MCP tools include `go_workspace`, `go_search`, `go_symbol_references`, `go_diagnostics`, `go_file_context`, `go_package_api`, and `go_rename_symbol`.
Prefer these tools for symbol lookup, reference finding, rename, diagnostics, and suggested fixes.
`go_diagnostics` may return suggested quick fixes as diffs.
Apply a suggested fix only when it is the targeted refactoring.
If no gopls MCP server is available, use the gopls CLI equivalents such as `gopls codeaction`, `gopls rename`, or `gopls check`.
Use `gofmt -r` rewrite rules only as a fallback for purely syntactic kinds (see "Fallback: `gofmt -r` Rules" below).
Hand-edit only when neither tool can reproduce the finding.

## Recommended Workflow: Parent Commit, One Refactor per Commit

1. Record the target and its parent, and save the original tree hash with `git rev-parse <target>^{tree}`.
1. Save a backup ref to the original target before rewriting history, using the repository's ref rules (for example `refs/agents/<session-id>/...` where branches under `refs/heads/` are agent-owned).
1. Require a clean working tree before starting.
1. Run `fracture check --format json <target>` (or on the range, for example `A...B`) and save the findings.
1. Note that each finding's line number refers to the after (target) source, not the parent source.
1. Check out the parent commit in detached HEAD state.
1. Work through the findings one at a time, in an order that respects dependencies.
1. Prefer structural findings first (moves, extracts, inlines, signature changes), then renames, then local syntax and analyzer rewrites.
1. Re-locate each following finding by symbol or content after every edit, because earlier edits shift line numbers.
1. For each finding, reproduce exactly that refactoring at the parent state using a gopls MCP tool, the gopls CLI, or a `gofmt -r` rule.
1. Inspect the resulting diff before committing.
1. Reject any extra edits the tool bundled in, such as unrelated formatting, import organizing, or other analyzer fixes.
1. Run the project's formatting check, tests for the touched packages, and relevant linters.
1. Commit that single refactoring on its own.
1. Name the commit after the refactoring, following the repository's commit conventions (for example a `Refactor: ...` subject where that convention applies).
1. Repeat until every finding has its own commit.
1. Apply the remaining non-refactor edits on top of the refactor stack, for example by cherry-picking the original target and resolving conflicts in favor of the refactor stack for refactor hunks and the target for behavior hunks.
1. Verify that the final tree hash equals the original target tree hash.
1. Run `fracture check` on the resulting range and confirm that no mixed findings remain.
1. Run the full test suite required by the repository.

Applying a refactoring at the parent state is the key step.
The before code is intact there, so gopls code actions, analyzer quick fixes, and rename tools apply cleanly.
Applying at the target state risks acting on code that the behavior edit already changed, reused, or deleted.

When one line contains both a refactoring and a behavior edit, apply only the refactoring subexpression at the parent state.
Do not carry the behavior operand, argument, or value into the refactor commit.

When a tool cannot reproduce a finding exactly, compare its diff with the corresponding fragment in the target.
Adjust the selection, symbol, or new name until the refactor commit matches the target fragment.
If exact reproduction is not possible without including a behavior edit, stop and report the blocker instead of approximating.

## Fallback: `gofmt -r` Rules

Use `gofmt -r '<pattern> -> <replacement>'` only for the purely syntactic kinds in the catalog below marked "gofmt -r".
Always preview with `gofmt -d -r '<rule>' <file>` before writing with `-w`.
Scope the rule to the files named in the finding.
Inspect every match in the preview diff and reject matches the finding did not intend to change.
`gofmt -r` is purely syntactic and has no type information, so shadowed names and same-shaped code in other scopes can be rewritten by mistake.
Examples of safe fallback rules are `s[:len(s)] -> s[:]` for `simplifyslice` and `interface{} -> any` for `any`.
Prefer gopls for anything that needs types, references, signatures, or evaluation order.

## Catalog of Detected Refactor Kinds

The `kind` values below are the exact strings in `fracture check --format json` findings.
Grouped kinds share one addressing strategy.
In every group, prefer a gopls MCP code action, analyzer fix, or rename tool at the parent state.

### Renames

Use `go_rename_symbol` or the gopls rename operation on the declaration at the parent state.
Do not hand-rename occurrences one by one, because rename must also update references, interface implementations, importers, and documentation references.

| Kind | What it is | How to address it |
| --- | --- | --- |
| `rename-variable` | A local variable renamed within one function. | Rename the declaration with gopls rename, scoped to that function. |
| `rename-function` | A function or method renamed, possibly across files. | Rename the declaration with gopls rename so callers update too. |
| `rename-type` | A named type renamed. | Rename the declaration with gopls rename so all uses update. |
| `rename-field` | A struct field renamed. | Rename the field with gopls rename so literals and selectors update. |
| `rename-label` | A `goto`/`break`/`continue` label renamed. | Rename the label with gopls rename so its statements update. |
| `rename-package` | A package renamed, possibly moving its directory and updating importers. | Rename the package clause with gopls rename and let it move files and update import paths. |
| `rename-import` | An import path corrected to the right package. | Fix the import with gopls rename/repair at the parent state rather than by text substitution. |
| `rename-import-alias` | An import alias renamed. | Rename the alias with gopls rename so qualified uses update. |
| `rename-interface-method` | An interface method renamed, including implementations and callers across files. | Rename the interface method with gopls rename so implementations and callers update together. |

### Extract, Inline, Move, and Signature Changes

Use the gopls code actions for these kinds (`refactor.extract.*`, `refactor.inline.*`, `refactor.move.*`, and signature editing via rename on the `func` keyword).
Select the same code at the parent state that the target selected.
Supply the same new name the target used.

| Kind | What it is | How to address it |
| --- | --- | --- |
| `extract-variable` | An expression extracted into a new local variable. | Use the extract-variable code action on the expression at the parent state. |
| `extract-variable-all` | Repeated occurrences extracted into one shared variable. | Use extract-variable-all, after confirming shared evaluation cannot change behavior. |
| `extract-constant` | A constant expression extracted into a named constant. | Use the extract-constant code action on the expression. |
| `extract-constant-all` | Repeated constant expressions replaced by one named constant. | Use extract-constant-all on the repeated expression. |
| `extract-function` | Statements extracted into a new helper function. | Use the extract-function code action and give the helper the target's name. |
| `extract-method` | Statements extracted into a new method on an available receiver. | Use the extract-method code action and give the method the target's name. |
| `extract-to-file` | Declarations moved into a new file in the same package. | Use the extract-to-new-file action, or move the declarations and verify build tags and initialization order are unchanged. |
| `inline` | An analyzer-marked call, constant, or alias inlined via a `//go:fix inline` recipe. | Apply the gopls inline analyzer fix at the parent state. |
| `inline-call` | A call inlined into its caller, possibly across files. | Use the inline-call code action on the statically resolved call. |
| `inline-function` | A function body inlined back into its caller. | Use the inline-call action on the call sites at the parent state. |
| `inline-variable` | A local variable replaced by its initializer at its uses. | Use the inline-variable code action on the variable. |
| `move-declaration` | Top-level declarations moved to another file, with references and imports updated. | Use the gopls move-declaration action (experimental) and check the destination file and importers. |
| `move-type` | A type declaration moved to another file or package. | Use the gopls move-type action (experimental) and check importers and initialization behavior. |
| `move-parameter-left` | An adjacent parameter swap, reported for either direction. | Use the move-parameter-left/right signature action so call sites rewrite with the signature. |
| `move-parameter-right` | The rightward adjacent parameter swap, reported as `move-parameter-left`. | Use the move-parameter action in the matching direction so call sites rewrite with the signature. |
| `reorder-parameters` | A non-adjacent parameter reordering with call arguments reordered to match. | Use signature editing (rename on the `func` keyword) so every supported caller rewrites. |
| `unusedparams` | An unused parameter renamed to `_` or removed, with callers updated. | Apply the gopls `unusedparams` fix, or use remove-unused-parameter signature editing when the target removed it. |
| `fill-struct` | Missing struct fields added to a literal with zero-value expressions. | Use the fill-struct code action, then confirm every added field expression is the implicit zero value. |
| `analyzer-composites` | Field names added to an unkeyed struct literal. | Apply the gopls `composites` analyzer fix (`T{1, 2}` to `T{x: 1, y: 2}`). |
| `inlay-composite-keys` | The same field-key addition, produced through composite literal inlay hints. | Add the field names to that literal, matching the target keys exactly. |

### Local Syntax Simplifications

These kinds are local and type-light.
Prefer the matching gopls analyzer or code action.
The `gofmt -r` fallback is acceptable for the kinds marked below after previewing the diff.

| Kind | What it is | How to address it |
| --- | --- | --- |
| `change-quote` | A string literal converted between raw and interpreted spelling with the same value. | Use the change-quote code action, or rewrite the one literal keeping its exact value. |
| `delete-self-assignment` | A no-op `x = x` assignment removed. | Delete the self-assignment statement. |
| `simplifyrange` | An unnecessary blank range binding removed (`for k, _ := range m` to `for k := range m`). | Apply the `simplifyrange` fix, or drop the blank binding by hand. |
| `analyzer-s1005` | A blank binding removed from an assignment, receive, or range. | Apply the Staticcheck S1005 fix at the parent state. |
| `simplifyslice` | The redundant high index dropped (`s[:len(s)]` to `s[:]`). | Apply the `simplifyslice` fix, or use `gofmt -r 'a[b:len(a)] -> a[b:]'` with a previewed diff. |
| `simplifycompositelit` | A redundant nested composite literal type elided (`[]T{T{...}}` to `[]T{{...}}`). | Apply the `simplifycompositelit` fix; `gofmt -r` cannot do this safely without types. |
| `any` | `interface{}` replaced by `any`. | Apply the `any` analyzer fix, or use `gofmt -r 'interface{} -> any'` with a previewed diff. |
| `plusbuild` | An obsolete `// +build` line removed. | Apply the `plusbuild` fix and keep the `//go:build` line. |
| `importcomment` | A canonical import comment deleted. | Delete the import comment line only. |
| `unreachable` | Unreachable code after a terminating statement deleted. | Apply the `unreachable` fix and confirm no reachable statement was removed. |
| `forvar` | A redundant loop-variable copy removed under per-iteration loop variables. | Apply the `forvar` fix only when the module's Go version has per-iteration semantics. |
| `infertypeargs` | Unnecessary explicit type arguments on a generic call removed. | Apply the `infertypeargs` fix. |
| `eliminate-dot-import` | A dot import replaced by a named import with qualified selectors. | Use the eliminate-dot-import action so shadowed references are skipped correctly. |
| `integer-to-rune-string` | `string(i)` made explicit as `string(rune(i))` to preserve character conversion. | Apply this fix only when the target preserved rune semantics, never as a decimal formatting change. |

### Boolean and Control-Flow Rewrites

Use the matching gopls or Staticcheck quick fix at the parent state.
Confirm the rewrite preserves short-circuit evaluation and branch behavior before committing.

| Kind | What it is | How to address it |
| --- | --- | --- |
| `analyzer-qf1001` | De Morgan's law applied to a negated conjunction or disjunction. | Apply the QF1001 quick fix, then verify operands keep their evaluation order. |
| `analyzer-s1002` | A comparison against a boolean constant simplified (`x == true` to `x`). | Apply the S1002 fix, or simplify the one comparison by hand. |
| `analyzer-sa4013` | A double negation removed or collapsed to a single negation. | Apply the SA4013 fix at the parent state. |
| `analyzer-st1017` | Comparison operands swapped to put the constant second ("un-Yoda"). | Apply the ST1017 fix (`true == x` to `x == true` and similar). |
| `invert-if` | An `if` condition negated with branches exchanged. | Use the invert-if code action on the `if` statement. |
| `analyzer-qf1002` | Repeated comparisons against one value replaced by a tagged `switch`. | Apply the QF1002 quick fix. |
| `analyzer-qf1003` | An if/else-if equality chain converted to a tagged `switch`. | Apply the QF1003 quick fix. |
| `analyzer-qf1006` | A terminating condition lifted into the loop condition. | Apply the QF1006 quick fix and confirm the loop still terminates the same way. |
| `analyzer-qf1007` | A conditional assignment merged into the variable declaration. | Apply the QF1007 quick fix. |
| `analyzer-s1021` | A declaration merged with its following assignment. | Apply the S1021 fix (`var x T; x = v` to `var x = v` form). |
| `analyzer-qf1008` | An embedded field name dropped from a selector (`x.point.x` to `x.x`). | Apply the QF1008 quick fix. |
| `analyzer-s1034` | A type switch simplified to use the value already bound by a case. | Apply the S1034 quick fix. |
| `analyzer-minmax` | An if/else assignment replaced by built-in `min` or `max`. | Apply the `minmax` fix and delete any helper it makes redundant. |

### Standard-Library and Modernize Analyzer Rewrites

Apply the named analyzer's suggested fix from gopls diagnostics at the parent state.
The analyzer key is the finding kind without the `analyzer-` prefix where one is present.
Several of these need a minimum Go version, so confirm the parent module version supports the rewrite before applying it.

| Kind | What it is | How to address it |
| --- | --- | --- |
| `analyzer-s1012` | `time.Now().Sub(t)` replaced by `time.Since(t)`. | Apply the S1012 fix. |
| `analyzer-s1024` | `t.Sub(time.Now())` replaced by `time.Until(t)`. | Apply the S1024 fix. |
| `analyzer-s1037` | A single `select` on `time.After` replaced by `time.Sleep`. | Apply the S1037 fix. |
| `analyzer-sa1004-nanoseconds` | A bare duration value made explicitly nanoseconds. | Apply this fix only when the target kept the same numeric duration. |
| `analyzer-st1013` | A numeric HTTP status code replaced by its `http.Status*` constant. | Apply the ST1013 fix. |
| `analyzer-s1035` | A redundant `http.CanonicalHeaderKey` call removed. | Apply the S1035 fix. |
| `analyzer-s1039` | An unnecessary `fmt.Sprint` replaced by a string literal. | Apply the S1039 fix. |
| `analyzer-s1025` | An unnecessary `fmt.Sprintf` call removed. | Apply the S1025 fix. |
| `analyzer-s1028` | `errors.New(fmt.Sprintf(...))` replaced by `fmt.Errorf`. | Apply the S1028 fix. |
| `analyzer-qf1012` | `Write([]byte(fmt.Sprintf(...)))` replaced by `fmt.Fprintf`. | Apply the QF1012 quick fix. |
| `fmtappendf` | `append(b, []byte(fmt.Sprintf(...))...)` replaced by `fmt.Appendf`. | Apply the `fmtappendf` fix. |
| `writestring` | A concatenated `Write` argument split into `WriteString` calls. | Apply the `writestring` fix. |
| `stringsbuilder` | Looped string concatenation replaced by `strings.Builder`. | Apply the `stringsbuilder` fix. |
| `analyzer-s1003` | A `strings.Index(...) >= 0` test replaced by `strings.Contains`. | Apply the S1003 fix. |
| `analyzer-s1004` | A `bytes.Compare(...) == 0` test replaced by `bytes.Equal`. | Apply the S1004 fix. |
| `analyzer-qf1004` | `strings.Replace(s, old, new, -1)` replaced by `strings.ReplaceAll`. | Apply the QF1004 quick fix. |
| `stringscut` | Index-and-slice splitting replaced by `strings.Cut` or `bytes.Cut`. | Apply the `stringscut` fix. |
| `stringscutprefix` | A prefix/suffix test plus trim replaced by `CutPrefix` or `CutSuffix`. | Apply the `stringscutprefix` fix. |
| `stringsseq` | `strings.Split`/`Fields` in a range replaced by the `Seq` variants. | Apply the `stringsseq` fix when the parent Go version supports sequence iterators. |
| `analyzer-stditerators` | A manual Len/At loop replaced by an iterator API. | Apply the `stditerators` fix. |
| `slicescontains` | A membership-search loop replaced by `slices.Contains` or `slices.ContainsFunc`. | Apply the `slicescontains` fix. |
| `slicesbackward` | A reverse slice loop replaced by `slices.Backward`. | Apply the `slicesbackward` fix. |
| `slicesclip` | A three-index slice `s[:len(s):len(s)]` replaced by `slices.Clip`. | Apply the `slicesclip` fix, or use a previewed `gofmt -r` rule for the three-index form. |
| `analyzer-appendclipped` | Append-based clipping or cloning replaced by `slices.Clone` or `slices.Clip`. | Apply the `appendclipped` fix. |
| `slicessort` | An eligible `sort.Slice` call replaced by `slices.Sort` or a typed variant. | Apply the `slicessort` fix. |
| `analyzer-s1011` | An append loop replaced by one variadic `append`. | Apply the S1011 fix. |
| `analyzer-s1001` | A copying loop replaced by assignment or `copy`. | Apply the S1001 fix. |
| `mapsloop` | A manual map loop replaced by `maps.Copy`, `maps.Clone`, `maps.Insert`, or `maps.Collect`. | Apply the `mapsloop` fix. |
| `analyzer-maprange` | `range maps.Keys(m)` or `maps.Values(m)` with the call removed. | Apply the `maprange` fix. |
| `rangeint` | A counted `for` loop replaced by ranging over an integer. | Apply the `rangeint` fix when the parent Go version supports it. |
| `embedlit` | Embedded field initialization simplified into the literal. | Apply the `embedlit` fix. |
| `atomictypes` | Raw atomic calls replaced by typed atomics such as `atomic.Int64`. | Apply the `atomictypes` fix and update every use of the variable. |
| `waitgroupgo` | `wg.Add(1)`, a goroutine, and `wg.Done()` replaced by `wg.Go`. | Apply the `waitgroupgo` fix. |
| `bloop` | A benchmark loop over `b.N` replaced by `b.Loop()`. | Apply the `bloop` fix in test files. |
| `testingcontext` | Manual test context setup replaced by `t.Context()`. | Apply the `testingcontext` fix when the parent Go version supports it. |
| `newexpr` | A pointer helper call replaced by `new(expr)`. | Apply the `newexpr` fix. |
| `errorsastype` | An `errors.As` pattern replaced by `errors.AsType[T]`. | Apply the `errorsastype` fix when the parent Go version supports it. |
| `reflecttypefor` | `reflect.TypeOf((*T)(nil)).Elem()` replaced by `reflect.TypeFor[T]()`. | Apply the `reflecttypefor` fix. |
| `reflecttypeassert` | `v.Interface().(T)` replaced by `reflect.TypeAssert[T](v)`. | Apply the `reflecttypeassert` fix when the parent Go version supports it. |
| `unsafefuncs` | Pointer arithmetic rewritten with `unsafe.Add`. | Apply the `unsafefuncs` fix. |
| `analyzer-s1030` | `buf.String()`/`buf.Bytes()` through a conversion simplified to the direct call. | Apply the S1030 fix. |
| `analyzer-s1033` | A redundant existence guard around `delete` removed. | Apply the S1033 fix. |
| `analyzer-s1036` | A guarded map access simplified to a zero-value access. | Apply the S1036 fix. |
| `analyzer-s1016` | Field-by-field struct copying replaced by a type conversion. | Apply the S1016 fix only when the target used the conversion form. |
| `unusedfunc` | An unused function, method, or eligible declaration deleted. | Apply the `unusedfunc` fix after confirming no references remain at the parent state. |

## Kinds Fracture Does Not Report

Some gopls transformations are not detected findings, including plain formatting, import organizing, and repair-style quick fixes.
Treat those edits as part of the remaining changes unless a finding names them.
Do not invent a refactor commit for an unreported transformation.
If `fracture fix` cleanly splits a single-parent mixed `HEAD`, it may be used as a shortcut.
The parent-by-parent replay above remains the recommended strategy for ranges, multiple findings, and any case where tool output must be audited finding by finding.

## Verification Checklist

- Each refactor commit contains only its one refactoring.
- Each refactor commit passes the repository's tests and checks.
- The final tree hash equals the original target tree hash.
- `fracture check` on the final range reports no mixed refactorings.
- The remaining-edits commit message and diff match the original non-refactor changes.
