# Gopls v0.24.0 transformations

This catalog covers the file edits and generators shipped in gopls v0.24.0, including its bundled analyzer fixes and the commands that edit module and workspace files.
It uses the release's implementation and pinned dependencies, `golang.org/x/tools` at `24a65270771e` and `honnef.co/go/tools` v0.8.1. [Release manifest](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/go.mod) [Release notes](https://go.dev/gopls/release/v0.24.0)

A refactoring changes code structure while preserving behavior in the supported scope.
Layout, repair, scaffolding, authoring, and dependency changes count as other edits.
Context-dependent actions can fall into either category according to the specific before and after code.
A context-dependent edit needs a precondition outside the action's label, such as preserving side effects, JSON encoding, initialization order or external callers.
The LSP kind and this behavioral description answer different questions.
For example, `refactor.rewrite.fillSwitch` generates code, and a diagnostic `quickfix` can perform a behavior-preserving simplification.

## Explicit code actions

Request the full LSP kind in `CodeActionContext.Only` to select an action family.
Titles with `T`, `X`, `N`, `EXPR`, `ITEMS` or `TYPE` vary with the selection.
Action rows that give a bare fixer key use `gopls.apply_fix` with that key.
A direct edit may arrive as a workspace edit on the action, and command edits may be applied by the server or resolved lazily depending on client capabilities.
The action registry and kind declarations supply these selectors. [Action registry and implementations](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/golang/codeaction.go#L238-L397) [LSP kinds](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/settings/codeactionkind.go) [Fixer keys](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/golang/fix.go) [Tradeoffs and examples](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/doc/features/transformation.md)

| LSP kind | Menu title or title pattern | Command or fixer key | Effect |
| --- | --- | --- | --- |
| `refactor.extract.function` | Extract function | `extract_function` | Refactoring. Move selected statements or expression into a function and replace the selection with a call. |
| `refactor.extract.method` | Extract method | `extract_method` | Refactoring. Extract into a method when a receiver is available. |
| `refactor.extract.constant` | Extract constant | `extract_variable` | Refactoring. Introduce a named constant for the selected constant expression. |
| `refactor.extract.constant-all` | Extract N occurrences of const expression | `extract_variable_all` | Refactoring. Replace the eligible repeated constant expressions with one named constant. |
| `refactor.extract.variable` | Extract variable | `extract_variable` | Context-dependent. Introduce a local binding for a selected expression. Moving its evaluation out of a guard or ahead of other expressions can be observable. |
| `refactor.extract.variable-all` | Extract N occurrences of EXPR | `extract_variable_all` | Context-dependent. Sharing an evaluation can matter for expressions that have effects or depend on mutable state. |
| `refactor.extract.toNewFile` | Extract declarations to new file | `gopls.extract_to_new_file` | Refactoring for declarations that retain the same build and initialization behavior. Creates a file in the same package. |
| `refactor.inline.call` | Inline call to FUNC | `inline_call` | Refactoring. Substitute the body of a statically resolved call, with adjustments such as preserving argument evaluation. |
| `refactor.inline.variable` | Inline variable "X" | `inline_variable` | Refactoring. Inline one use of a local variable under the action's safety checks. |
| `refactor.move.moveType` | Move type T | `gopls.move_type` | Context-dependent and experimental. Move a type declaration to an existing file, with legality depending on the destination. Requires `moveType`. |
| `refactor.move.moveDeclaration` | Move declaration X | `gopls.move_declaration` | Context-dependent and experimental. Move selected top-level declarations and dependencies to an existing or new file and update references and imports. Requires `moveDeclaration` and file-picker support. |
| `refactor.rewrite.changeQuote` | Convert to raw or interpreted string literal | Direct edit | Refactoring. Preserve the string value while changing its spelling. |
| `refactor.rewrite.eliminateDotImport` | Eliminate dot import | Direct edit | Context-dependent. Replace the dot import and qualify its symbols. The implementation skips references where the package name would be shadowed. |
| `refactor.rewrite.fillStruct` | Fill TYPE | `fillstruct` | Context-dependent. Add missing fields with synthesized expressions that can differ from a field's implicit zero value. |
| `refactor.rewrite.fillSwitch` | Add cases for TYPE | Direct edit | Behavior-changing scaffolding. Insert missing enum or type cases and may add a default panic. |
| `refactor.rewrite.implementInterface` | Add methods to T to implement an interface... | `gopls.implement_interface` | Behavior-changing scaffolding. Generate missing methods for a selected interface on a concrete package-level type. The client must support an input dialog. |
| `refactor.rewrite.invertIf` | Invert 'if' condition | `invert_if_condition` | Refactoring. Negate the condition and exchange branches or introduce the needed alternate branch. |
| `refactor.rewrite.joinLines` | Join ITEMS into one line | `join_lines` | Layout. Join eligible parameters, results, arguments or composite literal elements. |
| `refactor.rewrite.splitLines` | Split ITEMS into separate lines | `split_lines` | Layout. Split the same list families onto separate lines. |
| `refactor.rewrite.moveParamLeft` | Move parameter left | `gopls.change_signature` | Context-dependent. Swap adjacent parameters and rewrite supported callers. At an exported boundary, other callers can observe the signature change. |
| `refactor.rewrite.moveParamRight` | Move parameter right | `gopls.change_signature` | Context-dependent. Swap adjacent parameters in the other direction and rewrite supported callers. |
| `refactor.rewrite.removeUnusedParam` | Remove unused parameter | `gopls.change_signature` | Context-dependent. Drop the parameter and rewrite supported callers. Signature and external callers can matter. |
| `refactor.rewrite.addTags` | Add struct tags | `gopls.modify_tags` | Context-dependent. Tags can change reflection and encoding. Clients without dialogs add snake-case JSON tags. |
| `refactor.rewrite.removeTags` | Remove struct tags | `gopls.modify_tags` | Context-dependent. Clients without dialogs clear the selected tags. |
| `source.organizeImports` | Organize Imports | Direct edit | Context-dependent. Add missing imports, remove unused ones, and sort and group the import block. The selected package matters when there are multiple candidates. |
| `source.addTest` | Add test for FUNC | `gopls.add_test` | Scaffolding. Generate a table-driven test for a function or method in an existing or new test file. |

The two move actions have different implementations and both settings default to off.
New-file extraction does not require either setting.
Signature editing also appears through rename on the `func` keyword.
The signature engine supports parameter permutation and removal and attempts to preserve argument evaluation. [Move settings](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/settings/default.go#L69-L74) [Move handlers and commands](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/server/command.go#L2062-L2105) [Move type implementation](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/golang/movetype.go) [Signature implementation](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/golang/change_signature.go) [Rename at func](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/golang/rename.go#L226-L357)

## Go quick fixes outside the analyzer registry

These actions use kind `quickfix` and require a diagnostic and a suitable source location.
The import titles, missing-name titles and inlining engine parameters can be checked against the same action producer and its called implementations. [Quick-fix producer and import titles](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/golang/codeaction.go#L297-L464) [Undeclared symbol fixes](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/golang/undeclared.go) [Method stubs](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/golang/stub.go) [Conversion fixes](https://github.com/golang/tools/blob/24a65270771e7a9b6b3385b45eefaf454a2439d2/internal/analysis/intconv/intconv.go)

| Fix selector | Edit | Effect |
| --- | --- | --- |
| `Add import:`, `Delete import:`, `Rename import:` | Add or remove one import or repair its alias | Context-dependent repair |
| `stub_missing_interface_method` | Declare missing methods of INTERFACE | Repair and scaffolding |
| `stub_missing_called_function` | Declare missing method T.F | Repair and scaffolding |
| `create_undeclared` | Create variable or function X | Repair and scaffolding |
| Integer-to-string compiler diagnostic | Convert through `rune` to preserve character conversion, or choose numeric formatting to print digits | Context-dependent repair |

## Analyzer SuggestedFixes

The analyzer name is the configuration key under `analyses` and normally the diagnostic source.
Each row describes edits emitted for at least one input.
An analyzer can still emit other diagnostics without edits, and Go version, type information, and environment can restrict availability.
Gopls usually converts an analyzer's edit to `quickfix`.
It also exposes `simplifycompositelit`, `simplifyrange` and `simplifyslice` under `source.fixAll`.
The `inline` analyzer uses both direct edits and a lazy `inline_call` fixer.
Per-analyzer settings override the defaults, and an explicit `staticcheck` setting controls the registered Staticcheck analyzers that lack an individual override. [Analyzer settings and suites](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/settings/analysis.go) [SuggestedFix conversion](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/cache/errors.go#L260-L331) [Analyzer reference](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/doc/analyzers.md) [Staticcheck registration](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/settings/staticcheck.go)

### Go and golang.org/x/tools analyzers

| Analyzer key | Offered edit | Effect | Default | Source |
| --- | --- | --- | --- | --- |
| `any` | Replace `interface{}` with `any` | Refactoring | Yes | [Implementation](https://github.com/golang/tools/blob/24a65270771e7a9b6b3385b45eefaf454a2439d2/go/analysis/passes/modernize/any.go) |
| `appendclipped` | Simplify append-based clipping, cloning or concatenation, including redundant cloning of `os.Environ()` | Context-dependent | No | [Implementation](https://github.com/golang/tools/blob/24a65270771e7a9b6b3385b45eefaf454a2439d2/go/analysis/passes/modernize/slices.go) |
| `assign` | Remove self-assignment | Refactoring | Yes | [Implementation](https://github.com/golang/tools/blob/24a65270771e7a9b6b3385b45eefaf454a2439d2/go/analysis/passes/assign/assign.go) |
| `atomictypes` | Replace raw atomic functions and basic-type storage with typed atomics | Context-dependent | Yes | [Implementation](https://github.com/golang/tools/blob/24a65270771e7a9b6b3385b45eefaf454a2439d2/go/analysis/passes/modernize/atomictypes.go) |
| `bloop` | Replace benchmark loops over `b.N` with `b.Loop()` | Context-dependent | Yes | [Implementation](https://github.com/golang/tools/blob/24a65270771e7a9b6b3385b45eefaf454a2439d2/go/analysis/passes/modernize/bloop.go) |
| `composites` | Add field names to an unkeyed struct literal | Refactoring | Yes | [Implementation](https://github.com/golang/tools/blob/24a65270771e7a9b6b3385b45eefaf454a2439d2/go/analysis/passes/composite/composite.go) |
| `embed` | Add the required `embed` import for a `go:embed` directive | Repair | Yes | [Implementation](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/analysis/embeddirective/embeddirective.go) |
| `embedlit` | Simplify initialization of embedded fields and move suitable assignments to a literal | Refactoring | Yes | [Implementation](https://github.com/golang/tools/blob/24a65270771e7a9b6b3385b45eefaf454a2439d2/go/analysis/passes/modernize/embedlit.go) |
| `errorsastype` | Replace an eligible `errors.As` pattern with `errors.AsType[T]` | Refactoring | Yes | [Implementation](https://github.com/golang/tools/blob/24a65270771e7a9b6b3385b45eefaf454a2439d2/go/analysis/passes/modernize/errorsastype.go) |
| `fieldalignment` | Reorder struct fields for smaller size or less pointer data | Context-dependent | No | [Implementation](https://github.com/golang/tools/blob/24a65270771e7a9b6b3385b45eefaf454a2439d2/go/analysis/passes/fieldalignment/fieldalignment.go) |
| `fillreturns` | Fill in missing return values or adjust a return with the wrong count | Repair | Yes | [Implementation](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/analysis/fillreturns/fillreturns.go) |
| `fmtappendf` | Replace byte conversions of `fmt.Sprint`, `fmt.Sprintf` or `fmt.Sprintln` with the corresponding append function | Refactoring | Yes | [Implementation](https://github.com/golang/tools/blob/24a65270771e7a9b6b3385b45eefaf454a2439d2/go/analysis/passes/modernize/fmtappendf.go) |
| `forvar` | Remove redundant loop-variable copies under Go's per-iteration semantics | Refactoring | Yes | [Implementation](https://github.com/golang/tools/blob/24a65270771e7a9b6b3385b45eefaf454a2439d2/go/analysis/passes/modernize/forvar.go) |
| `hostport` | Use `net.JoinHostPort` to form an address that handles IPv6 | Repair | Yes | [Implementation](https://github.com/golang/tools/blob/24a65270771e7a9b6b3385b45eefaf454a2439d2/go/analysis/passes/hostport/hostport.go) |
| `importcomment` | Delete the canonical import comment that module mode ignores | Context-dependent | Yes | [Implementation](https://github.com/golang/tools/blob/24a65270771e7a9b6b3385b45eefaf454a2439d2/go/analysis/passes/modernize/importcomment.go) |
| `infertypeargs` | Remove unnecessary generic call type arguments | Refactoring | Yes | [Implementation](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/analysis/infertypeargs/infertypeargs.go) |
| `inline` | Inline marked calls, constants or type aliases using `//go:fix inline` recipes | Context-dependent | Yes | [Implementation](https://github.com/golang/tools/blob/24a65270771e7a9b6b3385b45eefaf454a2439d2/go/analysis/passes/inline/inline.go) |
| `maprange` | Remove an unnecessary `maps.Keys` or `maps.Values` call from a range | Refactoring | Yes | [Implementation](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/analysis/maprange/maprange.go) |
| `mapsloop` | Replace suitable loops with `maps.Copy`, `maps.Clone`, `maps.Insert` or `maps.Collect` | Refactoring | Yes | [Implementation](https://github.com/golang/tools/blob/24a65270771e7a9b6b3385b45eefaf454a2439d2/go/analysis/passes/modernize/maps.go) |
| `minmax` | Replace comparisons and assignments with built-in `min` or `max`, and remove equivalent helper declarations | Refactoring | Yes | [Implementation](https://github.com/golang/tools/blob/24a65270771e7a9b6b3385b45eefaf454a2439d2/go/analysis/passes/modernize/minmax.go) |
| `newexpr` | Replace pointer helpers or calls with `new(expr)` and make certain wrappers inlinable | Refactoring | Yes | [Implementation](https://github.com/golang/tools/blob/24a65270771e7a9b6b3385b45eefaf454a2439d2/go/analysis/passes/modernize/newexpr.go) |
| `nonewvars` | Change `:=` to `=` when there are no new variables | Repair | Yes | [Implementation](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/analysis/nonewvars/nonewvars.go) |
| `noresultvalues` | Remove return values from a function with no results | Repair | Yes | [Implementation](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/analysis/noresultvalues/noresultvalues.go) |
| `omitzero` | Remove ineffective `omitempty` on nested struct fields, or replace it with `omitzero` | Context-dependent | Yes | [Implementation](https://github.com/golang/tools/blob/24a65270771e7a9b6b3385b45eefaf454a2439d2/go/analysis/passes/modernize/omitzero.go) |
| `plusbuild` | Remove obsolete `// +build` directives | Context-dependent | Yes | [Implementation](https://github.com/golang/tools/blob/24a65270771e7a9b6b3385b45eefaf454a2439d2/go/analysis/passes/modernize/plusbuild.go) |
| `printf` | Insert a literal `"%s"` when a non-constant format string is passed without additional arguments | Repair | Yes | [Implementation](https://github.com/golang/tools/blob/24a65270771e7a9b6b3385b45eefaf454a2439d2/go/analysis/passes/printf/printf.go) |
| `ptrtoerror` | Declare intent that either the value or pointer implements `error` via a compile-time assertion | Context-dependent | Yes | [Implementation](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/analysis/ptrtoerror/ptrtoerror.go) |
| `rangeint` | Replace an eligible counted loop with range over an integer | Refactoring | Yes | [Implementation](https://github.com/golang/tools/blob/24a65270771e7a9b6b3385b45eefaf454a2439d2/go/analysis/passes/modernize/rangeint.go) |
| `reflecttypeassert` | Replace `v.Interface().(T)` with `reflect.TypeAssert[T](v)` | Refactoring | Yes | [Implementation](https://github.com/golang/tools/blob/24a65270771e7a9b6b3385b45eefaf454a2439d2/go/analysis/passes/modernize/reflecttypeassert.go) |
| `reflecttypefor` | Replace eligible `reflect.TypeOf` idioms with `reflect.TypeFor[T]()` | Refactoring | Yes | [Implementation](https://github.com/golang/tools/blob/24a65270771e7a9b6b3385b45eefaf454a2439d2/go/analysis/passes/modernize/reflect.go) |
| `sigchanyzer` | Give the signal channel a buffer | Repair | Yes | [Implementation](https://github.com/golang/tools/blob/24a65270771e7a9b6b3385b45eefaf454a2439d2/go/analysis/passes/sigchanyzer/sigchanyzer.go) |
| `simplifycompositelit` | Elide redundant nested composite literal type or pointer syntax | Refactoring | Yes | [Implementation](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/analysis/simplifycompositelit/simplifycompositelit.go) |
| `simplifyrange` | Remove unnecessary blank range bindings | Refactoring | Yes | [Implementation](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/analysis/simplifyrange/simplifyrange.go) |
| `simplifyslice` | Remove the redundant high index from a slice expression | Refactoring | Yes | [Implementation](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/analysis/simplifyslice/simplifyslice.go) |
| `slicesbackward` | Replace a reverse slice loop with `slices.Backward` | Refactoring | Yes | [Implementation](https://github.com/golang/tools/blob/24a65270771e7a9b6b3385b45eefaf454a2439d2/go/analysis/passes/modernize/slicesbackward.go) |
| `slicesclip` | Replace a three-index slice with `slices.Clip` | Refactoring | Yes | [Implementation](https://github.com/golang/tools/blob/24a65270771e7a9b6b3385b45eefaf454a2439d2/go/analysis/passes/modernize/slicesclip.go) |
| `slicescontains` | Replace a membership-search loop with `slices.Contains` or `slices.ContainsFunc` | Refactoring | Yes | [Implementation](https://github.com/golang/tools/blob/24a65270771e7a9b6b3385b45eefaf454a2439d2/go/analysis/passes/modernize/slicescontains.go) |
| `slicesdelete` | Replace append-based deletion with `slices.Delete` | Context-dependent | No | [Implementation](https://github.com/golang/tools/blob/24a65270771e7a9b6b3385b45eefaf454a2439d2/go/analysis/passes/modernize/slicesdelete.go) |
| `slicessort` | Replace an eligible `sort.Slice` call with `slices.Sort` | Refactoring | Yes | [Implementation](https://github.com/golang/tools/blob/24a65270771e7a9b6b3385b45eefaf454a2439d2/go/analysis/passes/modernize/sortslice.go) |
| `sortslice` | Slice a full array, dereference a slice pointer or call a slice-returning function | Repair | Yes | [Implementation](https://github.com/golang/tools/blob/24a65270771e7a9b6b3385b45eefaf454a2439d2/go/analysis/passes/sortslice/analyzer.go) |
| `stditerators` | Replace supported standard-library Len/At-style loops with iterator APIs | Refactoring | Yes | [Implementation](https://github.com/golang/tools/blob/24a65270771e7a9b6b3385b45eefaf454a2439d2/go/analysis/passes/modernize/stditerators.go) |
| `stringintconv` | Preserve rune conversion explicitly or format the integer as decimal digits | Context-dependent | Yes | [Implementation](https://github.com/golang/tools/blob/24a65270771e7a9b6b3385b45eefaf454a2439d2/go/analysis/passes/stringintconv/string.go) |
| `stringsbuilder` | Replace looped string concatenation with `strings.Builder` | Refactoring | Yes | [Implementation](https://github.com/golang/tools/blob/24a65270771e7a9b6b3385b45eefaf454a2439d2/go/analysis/passes/modernize/stringsbuilder.go) |
| `stringscut` | Replace eligible string or byte index-and-slice patterns with `Cut` | Refactoring | Yes | [Implementation](https://github.com/golang/tools/blob/24a65270771e7a9b6b3385b45eefaf454a2439d2/go/analysis/passes/modernize/stringscut.go) |
| `stringscutprefix` | Replace paired prefix or suffix tests and trims with `CutPrefix` or `CutSuffix` | Refactoring | Yes | [Implementation](https://github.com/golang/tools/blob/24a65270771e7a9b6b3385b45eefaf454a2439d2/go/analysis/passes/modernize/stringscutprefix.go) |
| `stringsseq` | Use sequence-returning variants of split and fields functions in ranges | Refactoring | Yes | [Implementation](https://github.com/golang/tools/blob/24a65270771e7a9b6b3385b45eefaf454a2439d2/go/analysis/passes/modernize/stringsseq.go) |
| `testingcontext` | Replace an eligible test cancellation setup with `t.Context()` | Context-dependent | Yes | [Implementation](https://github.com/golang/tools/blob/24a65270771e7a9b6b3385b45eefaf454a2439d2/go/analysis/passes/modernize/testingcontext.go) |
| `timeformat` | Replace the mistaken reference layout `2006-02-01` with `2006-01-02` | Repair | Yes | [Implementation](https://github.com/golang/tools/blob/24a65270771e7a9b6b3385b45eefaf454a2439d2/go/analysis/passes/timeformat/timeformat.go) |
| `unreachable` | Delete unreachable code | Refactoring | Yes | [Implementation](https://github.com/golang/tools/blob/24a65270771e7a9b6b3385b45eefaf454a2439d2/go/analysis/passes/unreachable/unreachable.go) |
| `unsafefuncs` | Rewrite pointer arithmetic using `unsafe.Add` | Refactoring | Yes | [Implementation](https://github.com/golang/tools/blob/24a65270771e7a9b6b3385b45eefaf454a2439d2/go/analysis/passes/modernize/unsafefuncs.go) |
| `unusedfunc` | Delete unused declarations including functions, methods and eligible types, variables or constants | Context-dependent | Yes | [Implementation](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/analysis/unusedfunc/unusedfunc.go) |
| `unusedparams` | Rename the parameter to `_` or remove an eligible parameter | Context-dependent | Yes | [Implementation](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/analysis/unusedparams/unusedparams.go) |
| `unusedvariable` | Delete an unused variable that causes a type error | Repair | Yes | [Implementation](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/analysis/unusedvariable/unusedvariable.go) |
| `waitgroupgo` | Replace `wg.Add(1)`, a goroutine and `wg.Done()` with `wg.Go` | Refactoring | Yes | [Implementation](https://github.com/golang/tools/blob/24a65270771e7a9b6b3385b45eefaf454a2439d2/go/analysis/passes/modernize/waitgroupgo.go) |
| `writestring` | Turn a concatenated argument into separate `WriteString` calls | Context-dependent | Yes | [Implementation](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/analysis/writestring/writestring.go) |

### Staticcheck analyzers

The following registered checks attach edits at the pinned Staticcheck version.
The default column reflects both gopls and upstream analyzer settings.
For example, `SA1006` supplies a fix in upstream Staticcheck, while gopls excludes it and uses its `printf` analyzer for the overlapping diagnostic. [Gopls Staticcheck defaults](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/settings/staticcheck.go)

| Analyzer key | Offered edit | Effect | Default | Source |
| --- | --- | --- | --- | --- |
| `QF1001` | Apply De Morgan's law with optional recursion and simplification | Refactoring | No | [Implementation](https://github.com/dominikh/go-tools/blob/1285a6a5ec1e0ebb658f49e82b6c566a878cc3cb/quickfix/qf1001/qf1001.go) |
| `QF1002` | Convert an untagged switch to a tagged switch | Refactoring | Yes | [Implementation](https://github.com/dominikh/go-tools/blob/1285a6a5ec1e0ebb658f49e82b6c566a878cc3cb/quickfix/qf1002/qf1002.go) |
| `QF1003` | Convert an if/else-if chain to a tagged switch | Refactoring | Yes | [Implementation](https://github.com/dominikh/go-tools/blob/1285a6a5ec1e0ebb658f49e82b6c566a878cc3cb/quickfix/qf1003/qf1003.go) |
| `QF1004` | Use `strings.ReplaceAll` or `bytes.ReplaceAll` in place of replacement with count `-1` | Refactoring | Yes | [Implementation](https://github.com/dominikh/go-tools/blob/1285a6a5ec1e0ebb658f49e82b6c566a878cc3cb/quickfix/qf1004/qf1004.go) |
| `QF1005` | Expand small constant exponents in `math.Pow` into multiplication | Context-dependent | No | [Implementation](https://github.com/dominikh/go-tools/blob/1285a6a5ec1e0ebb658f49e82b6c566a878cc3cb/quickfix/qf1005/qf1005.go) |
| `QF1006` | Lift a terminating condition into the loop condition | Refactoring | No | [Implementation](https://github.com/dominikh/go-tools/blob/1285a6a5ec1e0ebb658f49e82b6c566a878cc3cb/quickfix/qf1006/qf1006.go) |
| `QF1007` | Merge a conditional assignment into a variable declaration | Refactoring | No | [Implementation](https://github.com/dominikh/go-tools/blob/1285a6a5ec1e0ebb658f49e82b6c566a878cc3cb/quickfix/qf1007/qf1007.go) |
| `QF1008` | Omit an embedded field from an eligible selector | Refactoring | No | [Implementation](https://github.com/dominikh/go-tools/blob/1285a6a5ec1e0ebb658f49e82b6c566a878cc3cb/quickfix/qf1008/qf1008.go) |
| `QF1009` | Use `time.Time.Equal` in place of `==` | Context-dependent | Yes | [Implementation](https://github.com/dominikh/go-tools/blob/1285a6a5ec1e0ebb658f49e82b6c566a878cc3cb/quickfix/qf1009/qf1009.go) |
| `QF1010` | Convert a byte slice to string so unformatted printing displays text | Context-dependent | Yes | [Implementation](https://github.com/dominikh/go-tools/blob/1285a6a5ec1e0ebb658f49e82b6c566a878cc3cb/quickfix/qf1010/qf1010.go) |
| `QF1012` | Write formatted output using `fmt.Fprintf` | Context-dependent | Yes | [Implementation](https://github.com/dominikh/go-tools/blob/1285a6a5ec1e0ebb658f49e82b6c566a878cc3cb/quickfix/qf1012/qf1012.go) |
| `S1001` | Replace a copying loop with assignment or `copy` | Refactoring | Yes | [Implementation](https://github.com/dominikh/go-tools/blob/1285a6a5ec1e0ebb658f49e82b6c566a878cc3cb/simple/s1001/s1001.go) |
| `S1002` | Simplify comparison against a boolean constant | Refactoring | No | [Implementation](https://github.com/dominikh/go-tools/blob/1285a6a5ec1e0ebb658f49e82b6c566a878cc3cb/simple/s1002/s1002.go) |
| `S1003` | Replace eligible index comparisons with `Contains` calls | Refactoring | Yes | [Implementation](https://github.com/dominikh/go-tools/blob/1285a6a5ec1e0ebb658f49e82b6c566a878cc3cb/simple/s1003/s1003.go) |
| `S1004` | Use `bytes.Equal` in place of comparison with `bytes.Compare` | Refactoring | Yes | [Implementation](https://github.com/dominikh/go-tools/blob/1285a6a5ec1e0ebb658f49e82b6c566a878cc3cb/simple/s1004/s1004.go) |
| `S1005` | Remove blank bindings from assignments, receives or ranges | Refactoring | No | [Implementation](https://github.com/dominikh/go-tools/blob/1285a6a5ec1e0ebb658f49e82b6c566a878cc3cb/simple/s1005/s1005.go) |
| `S1010` | Omit the default high index from a slice expression | Refactoring | Yes | [Implementation](https://github.com/dominikh/go-tools/blob/1285a6a5ec1e0ebb658f49e82b6c566a878cc3cb/simple/s1010/s1010.go) |
| `S1011` | Replace a concatenation loop with one variadic `append` | Refactoring | No | [Implementation](https://github.com/dominikh/go-tools/blob/1285a6a5ec1e0ebb658f49e82b6c566a878cc3cb/simple/s1011/s1011.go) |
| `S1012` | Use `time.Since` | Refactoring | Yes | [Implementation](https://github.com/dominikh/go-tools/blob/1285a6a5ec1e0ebb658f49e82b6c566a878cc3cb/simple/s1012/s1012.go) |
| `S1016` | Convert a struct value by type conversion in place of copying its fields | Context-dependent | No | [Implementation](https://github.com/dominikh/go-tools/blob/1285a6a5ec1e0ebb658f49e82b6c566a878cc3cb/simple/s1016/s1016.go) |
| `S1018` | Use `copy` to slide elements in a slice | Refactoring | Yes | [Implementation](https://github.com/dominikh/go-tools/blob/1285a6a5ec1e0ebb658f49e82b6c566a878cc3cb/simple/s1018/s1018.go) |
| `S1021` | Merge declaration with assignment | Refactoring | No | [Implementation](https://github.com/dominikh/go-tools/blob/1285a6a5ec1e0ebb658f49e82b6c566a878cc3cb/simple/s1021/s1021.go) |
| `S1024` | Use `time.Until` | Refactoring | Yes | [Implementation](https://github.com/dominikh/go-tools/blob/1285a6a5ec1e0ebb658f49e82b6c566a878cc3cb/simple/s1024/s1024.go) |
| `S1025` | Remove a redundant `fmt.Sprintf`, use a string conversion, or call the `String` method | Context-dependent | No | [Implementation](https://github.com/dominikh/go-tools/blob/1285a6a5ec1e0ebb658f49e82b6c566a878cc3cb/simple/s1025/s1025.go) |
| `S1028` | Use `fmt.Errorf` to construct the formatted error | Refactoring | Yes | [Implementation](https://github.com/dominikh/go-tools/blob/1285a6a5ec1e0ebb658f49e82b6c566a878cc3cb/simple/s1028/s1028.go) |
| `S1030` | Use `bytes.Buffer.String` or `bytes.Buffer.Bytes` directly | Refactoring | Yes | [Implementation](https://github.com/dominikh/go-tools/blob/1285a6a5ec1e0ebb658f49e82b6c566a878cc3cb/simple/s1030/s1030.go) |
| `S1033` | Remove a guard around `delete` | Refactoring | Yes | [Implementation](https://github.com/dominikh/go-tools/blob/1285a6a5ec1e0ebb658f49e82b6c566a878cc3cb/simple/s1033/s1033.go) |
| `S1034` | Use the value already bound by a type switch | Refactoring | Yes | [Implementation](https://github.com/dominikh/go-tools/blob/1285a6a5ec1e0ebb658f49e82b6c566a878cc3cb/simple/s1034/s1034.go) |
| `S1035` | Remove a redundant call to `http.CanonicalHeaderKey` | Refactoring | Yes | [Implementation](https://github.com/dominikh/go-tools/blob/1285a6a5ec1e0ebb658f49e82b6c566a878cc3cb/simple/s1035/s1035.go) |
| `S1036` | Use zero-value map access to eliminate an unnecessary guard | Refactoring | Yes | [Implementation](https://github.com/dominikh/go-tools/blob/1285a6a5ec1e0ebb658f49e82b6c566a878cc3cb/simple/s1036/s1036.go) |
| `S1037` | Replace a single select on `time.After` with `time.Sleep` | Context-dependent | Yes | [Implementation](https://github.com/dominikh/go-tools/blob/1285a6a5ec1e0ebb658f49e82b6c566a878cc3cb/simple/s1037/s1037.go) |
| `S1039` | Replace unnecessary `fmt.Sprint` with a string literal | Refactoring | Yes | [Implementation](https://github.com/dominikh/go-tools/blob/1285a6a5ec1e0ebb658f49e82b6c566a878cc3cb/simple/s1039/s1039.go) |
| `SA1004` | Make nanoseconds explicit or change the sleep duration to seconds | Context-dependent repair | Yes | [Implementation](https://github.com/dominikh/go-tools/blob/1285a6a5ec1e0ebb658f49e82b6c566a878cc3cb/staticcheck/sa1004/sa1004.go) |
| `SA1008` | Fix a header key literal or apply `http.CanonicalHeaderKey` | Repair | Yes | [Implementation](https://github.com/dominikh/go-tools/blob/1285a6a5ec1e0ebb658f49e82b6c566a878cc3cb/staticcheck/sa1008/sa1008.go) |
| `SA1012` | Replace a nil context with `context.TODO()` or `context.Background()` | Repair | Yes | [Implementation](https://github.com/dominikh/go-tools/blob/1285a6a5ec1e0ebb658f49e82b6c566a878cc3cb/staticcheck/sa1012/sa1012.go) |
| `SA1013` | Swap the offset and whence arguments to `Seek` | Repair | Yes | [Implementation](https://github.com/dominikh/go-tools/blob/1285a6a5ec1e0ebb658f49e82b6c566a878cc3cb/staticcheck/sa1013/sa1013.go) |
| `SA1016` | Remove an untrappable signal or switch to `SIGTERM` in the supported case | Repair | Yes | [Implementation](https://github.com/dominikh/go-tools/blob/1285a6a5ec1e0ebb658f49e82b6c566a878cc3cb/staticcheck/sa1016/sa1016.go) |
| `SA4013` | Remove double negation or replace it with single negation | Context-dependent repair | Yes | [Implementation](https://github.com/dominikh/go-tools/blob/1285a6a5ec1e0ebb658f49e82b6c566a878cc3cb/staticcheck/sa4013/sa4013.go) |
| `SA4026` | Use `math.Copysign` to create actual negative zero | Repair | Yes | [Implementation](https://github.com/dominikh/go-tools/blob/1285a6a5ec1e0ebb658f49e82b6c566a878cc3cb/staticcheck/sa4026/sa4026.go) |
| `SA4029` | Replace ineffective slice sorting with the appropriate sort call | Repair | Yes | [Implementation](https://github.com/dominikh/go-tools/blob/1285a6a5ec1e0ebb658f49e82b6c566a878cc3cb/staticcheck/sa4029/sa4029.go) |
| `SA5004` | Remove the empty default branch that makes a select loop spin | Repair | Yes | [Implementation](https://github.com/dominikh/go-tools/blob/1285a6a5ec1e0ebb658f49e82b6c566a878cc3cb/staticcheck/sa5004/sa5004.go) |
| `SA6005` | Replace case-normalized string comparison with `strings.EqualFold` | Context-dependent | Yes | [Implementation](https://github.com/dominikh/go-tools/blob/1285a6a5ec1e0ebb658f49e82b6c566a878cc3cb/staticcheck/sa6005/sa6005.go) |
| `SA9002` | Correct a file permission literal that was probably intended to be octal | Repair | Yes | [Implementation](https://github.com/dominikh/go-tools/blob/1285a6a5ec1e0ebb658f49e82b6c566a878cc3cb/staticcheck/sa9002/sa9002.go) |
| `SA9004` | Explicitly type all constants in the affected group | Repair | Yes | [Implementation](https://github.com/dominikh/go-tools/blob/1285a6a5ec1e0ebb658f49e82b6c566a878cc3cb/staticcheck/sa9004/sa9004.go) |
| `ST1013` | Use named HTTP status code constants | Refactoring | No | [Implementation](https://github.com/dominikh/go-tools/blob/1285a6a5ec1e0ebb658f49e82b6c566a878cc3cb/stylecheck/st1013/st1013.go) |
| `ST1017` | Move the nonconstant operand to the conventional side of an equality comparison | Refactoring | No | [Implementation](https://github.com/dominikh/go-tools/blob/1285a6a5ec1e0ebb658f49e82b6c566a878cc3cb/stylecheck/st1017/st1017.go) |
| `ST1018` | Escape or delete zero-width and control characters in string literals | Context-dependent | No | [Implementation](https://github.com/dominikh/go-tools/blob/1285a6a5ec1e0ebb658f49e82b6c566a878cc3cb/stylecheck/st1018/st1018.go) |

## Rename, formatting, completion and inlay hints

| Entry point or setting | Edit | Effect and source |
| --- | --- | --- |
| `textDocument/rename` on an identifier | Rename supported objects, usages, associated interface method families, and recognized documentation references. | Refactoring within the known workspace. [Rename implementation](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/golang/rename.go) |
| `go_rename_symbol` MCP tool | Generate a unified diff for an object rename using the same rename engine. | Refactoring within the known workspace. [MCP rename implementation](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/mcp/rename_symbol.go) |
| `textDocument/rename` on a package clause | Rename package declarations, imports and affected `replace` paths. Move the package directory or its files according to `renameMovesSubpackages`. | Context-dependent at package boundaries. [Package rename](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/golang/rename.go#L413-L561) |
| `textDocument/rename` on a declaration's `func` keyword | Change the parameter list and adjust supported call sites. | Context-dependent. [Signature rename](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/golang/rename.go#L226-L357) |
| `textDocument/formatting` for `.go` | Apply standard Go formatting, or stricter formatting with `gofumpt` enabled. | Layout. [Go formatter](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/golang/format.go) |
| `textDocument/formatting` for `go.mod` or `go.work` | Format the module or workspace manifest. | Layout. [Formatting dispatch](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/server/format.go) |
| `gopls.add_import` | Insert an import requested directly by a client. | Context-dependent editing. [Command implementation](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/server/command.go#L1171-L1182) |
| `textDocument/completion` | Insert the chosen expression, declaration fragment, keyword or snippet. Applicable items can add imports, insert call arguments, or arrange an expression conversion. | Authoring. [Completion formatting](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/golang/completion/format.go) [Literal completions](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/golang/completion/literal.go) |
| `textDocument/completion` with `experimentalPostfixCompletions` | Replace a partial selector and its operand with a postfix template, with imports as needed. | Authoring and context-dependent rewrites. [Postfix templates and edits](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/golang/completion/postfix_snippets.go) |
| `compositeLiteralFields` inlay hint | Add keys to every field of an eligible unkeyed struct literal. | Refactoring. [Inlay hint implementation](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/golang/inlay_hint.go#L371-L445) |
| `go.mod` selected-version inlay hint | Replace a requirement or replacement version with the version selected by the build. | Dependency change. [Module hint](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/mod/inlay_hint.go) |

The postfix completion labels are `append!`, `clear!`, `copy!`, `for!`, `forr!`, `iferr!`, `ifnotnil!`, `join!`, `keys!`, `last!`, `len!`, `print!`, `range!`, `reverse!`, `sort!`, `split!`, `tobytes!`, `tostring!`, `var!` and `variferr!`.
Some labels have distinct rules for different types or expression and statement positions. [Postfix rules](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/golang/completion/postfix_snippets.go#L86-L361)

For manual checks, enable `hints.compositeLiteralFields` and request inlay hints over an unkeyed literal such as `point{1, 2}` for `type point struct{ x, y int }`.
With a client that supports snippets, enable `experimentalPostfixCompletions` and request completions after `items.` in a function where `items` is a slice and a statement can start there, then select `for!`.
For representative analyzer checks, declare `var value interface{}` in a Go 1.18 or newer module for `any`, or use a loop that ranges over `strings.Fields(text)` with only the value binding in a Go 1.24 or newer module for `stringsseq`. [Inlay hint rules](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/golang/inlay_hint.go#L371-L445) [Postfix rules](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/golang/completion/postfix_snippets.go#L86-L361) [Analyzer reference](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/doc/analyzers.md)

## Module, workspace and generated files

Dependency and workspace changes can alter the built program even when no application source is edited.
Module fixes may appear on the originating Go import or on a module diagnostic.
Code lenses and quick fixes reuse the same underlying commands. [Module diagnostics](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/mod/diagnostics.go) [Module code lenses](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/mod/code_lens.go) [Commands](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/protocol/command/command_gen.go)

| Action or command | Result | Source |
| --- | --- | --- |
| `gopls.add_dependency` | Add a missing module requirement detected by module diagnostics. | [Tidy diagnostics](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/cache/mod_tidy.go#L389-L413) |
| `gopls.go_get_package` | Resolve a missing Go import by running Go's package acquisition and updating module metadata. | [Import diagnostics](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/cache/errors.go#L131-L143) [Command implementation](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/server/command.go#L900-L958) |
| `gopls.upgrade_dependency` | Upgrade a selected dependency version, choose an available version from an upgrade or vulnerability diagnostic, or upgrade direct or transitive dependencies using the corresponding lens. | [Vulnerability and upgrade diagnostics](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/mod/diagnostics.go) [Upgrade lenses](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/mod/code_lens.go#L32-L80) |
| `gopls.remove_dependency` | Drop an unused requirement, or remove the dependency and run tidy according to the diagnostic and command arguments. | [Removal implementation](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/server/command.go#L690-L740) |
| Directness quick fix | Change a requirement to direct or indirect by updating its `// indirect` marker. | [Directness diagnostic](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/cache/mod_tidy.go#L345-L386) |
| `gopls.edit_go_directive` | Update the `go` directive for a feature requiring a newer language version. | [Diagnostic and command](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/cache/errors.go#L145-L156) |
| `gopls.tidy` | Run `go mod tidy` and apply resulting `go.mod` and `go.sum` changes. | [Module command](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/server/command.go#L621-L640) |
| `gopls.update_go_sum` | Populate missing module checksums. | [Command implementation](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/server/command.go#L600-L619) |
| `gopls.vendor` | Create or synchronize the vendor directory using `go mod vendor`. | [Vendor command](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/server/command.go#L642-L668) |
| `gopls.run_go_work_command` | Initialize `go.work` when needed and add one module or recursively add modules through `go work use`. | [Orphaned-file fixes](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/cache/snapshot.go#L1336-L1394) [Workspace command](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/server/command.go#L1541-L1619) |
| `gopls.generate` | Run the project's `go generate` directives for the current directory or recursively. The invoked generators determine the edits and files. | [Generate lenses](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/golang/code_lens.go#L157-L184) [Generate command](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/server/command.go#L871-L898) |

`source.splitPackage` visualizes declaration dependencies and lets the user plan groups in a web view.
The action's implementation leaves source files as-is. [Package split documentation](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/doc/features/web.md#sourcesplitpackage-split-package-into-components)
The other registered action families for browsing, running tests, toggling compiler diagnostics and demonstrating interactive dialogs perform their named tool or UI operations. [Action registry](https://github.com/golang/tools/blob/1f9922d1dcc5836d5c5bcb552c8fed230f885372/gopls/internal/golang/codeaction.go#L238-L279)
