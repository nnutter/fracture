package refactor

import (
	"bytes"
	"go/scanner"
	"go/token"
	"slices"
	"sort"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/sergi/go-diff/diffmatchpatch"
)

// Replay applies verified refactorings to the before source. The difference
// between the result and the after source is the remaining edit.
func Replay(change FileChange) ([]byte, []Refactoring, error) {
	imports := acquireImportCache()
	defer releaseImportCache(imports)
	source, renames, err := ApplyLocalRenames(change)
	if err != nil {
		return nil, nil, err
	}
	var findings []Refactoring
	for _, rename := range renames {
		findings = append(findings, rename)
	}
	edits, rewrites := syntaxEdits(change, source, imports)
	findings = append(findings, rewrites...)
	sortRefactorings(findings)
	return applySourceEdits(source, edits), findings, nil
}

func applySourceEdits(source []byte, edits []sourceEdit) []byte {
	if len(edits) == 0 {
		return source
	}
	slices.SortFunc(edits, func(a, b sourceEdit) int { return a.start - b.start })
	var result strings.Builder
	start := 0
	for _, edit := range edits {
		result.Write(source[start:edit.start])
		result.WriteString(edit.replacement)
		start = edit.end
	}
	result.Write(source[start:])
	return []byte(result.String())
}

type sourceEdit struct {
	start, end  int
	replacement string
}

func (e sourceEdit) overlaps(other sourceEdit) bool {
	if e.start == other.start {
		return true
	}
	if e.start < other.start {
		return other.start < e.end
	}
	return e.start < other.end
}

type sourceToken struct {
	kind   token.Token
	text   string
	offset int
	line   int
}

func scanSource(path string, source []byte) []sourceToken {
	file := token.NewFileSet().AddFile(path, -1, len(source))
	var lexer scanner.Scanner
	lexer.Init(file, source, nil, scanner.ScanComments)
	tokens := make([]sourceToken, 0)
	for {
		pos, kind, text := lexer.Scan()
		if kind == token.EOF {
			return tokens
		}
		if text == "" {
			text = kind.String()
		}
		tokens = append(tokens, sourceToken{kind, text, file.Offset(pos), file.PositionFor(pos, false).Line})
	}
}

type tokenKey struct {
	kind token.Token
	text string
}

// tokenIDs assigns the same rune to occurrences of the same kind and spelling
// so the diff aligns whole Go tokens.
func tokenIDs(tokens []sourceToken, ids map[tokenKey]rune, next rune) ([]rune, rune) {
	result := make([]rune, len(tokens))
	for i, tok := range tokens {
		key := tokenKey{tok.kind, tok.text}
		id, exists := ids[key]
		if !exists {
			// Reserve ASCII control characters and skip invalid surrogate code points.
			if next == 0xd800 {
				next = 0xe000
			}
			id = next
			next++
			ids[key] = id
		}
		result[i] = id
	}
	return result, next
}

type tokenChange struct {
	before, after []sourceToken
	prevBefore    sourceToken
	prevAfter     sourceToken
	nextAfter     sourceToken
}

func (change tokenChange) changed() bool {
	return len(change.before)+len(change.after) != 0
}

func (change tokenChange) withNextToken(after []sourceToken) tokenChange {
	if len(after) != 0 {
		change.nextAfter = after[0]
	}
	return change
}

type alignedToken struct {
	before, after int
}

// alignedSpan locates a node by the unchanged tokens that fall inside it.
// A rewrite can move tokens past each other, so one node may span several
// token changes while still having the same anchors on both sides.
func alignedSpan(aligned []alignedToken, start, end int, after bool) [2]int {
	search := func(offset int) int {
		return sort.Search(len(aligned), func(i int) bool {
			if after {
				return aligned[i].after >= offset
			}
			return aligned[i].before >= offset
		})
	}
	return [2]int{search(start), search(end)}
}

func alignTokens(before, after []sourceToken) ([]tokenChange, []alignedToken) {
	if len(before)+len(after) > unicode.MaxRune-0x820 {
		return nil, nil
	}
	ids := make(map[tokenKey]rune)
	left, next := tokenIDs(before, ids, 0x20)
	right, _ := tokenIDs(after, ids, next)
	diff := diffmatchpatch.New().DiffMainRunes(left, right, false)
	var changes []tokenChange
	var aligned []alignedToken
	var pending tokenChange
	for _, part := range diff {
		n := utf8.RuneCountInString(part.Text)
		switch part.Type {
		case diffmatchpatch.DiffEqual:
			if pending.changed() {
				changes = append(changes, pending.withNextToken(after))
			}
			for i := range n {
				aligned = append(aligned, alignedToken{before[i].offset, after[i].offset})
			}
			pending = tokenChange{prevBefore: before[n-1], prevAfter: after[n-1]}
			before, after = before[n:], after[n:]
		case diffmatchpatch.DiffDelete:
			pending.before, before = before[:n], before[n:]
		case diffmatchpatch.DiffInsert:
			pending.after, after = after[:n], after[n:]
		}
	}
	if pending.changed() {
		changes = append(changes, pending.withNextToken(after))
	}
	return changes, aligned
}

func syntaxEdits(file FileChange, before []byte, imports *importCache) ([]sourceEdit, []Refactoring) {
	path, after := file.Path, file.After
	if len(before) == 0 {
		return nil, nil
	}
	if len(after) == 0 {
		return nil, nil
	}
	if bytes.Equal(before, after) {
		return nil, nil
	}
	var edits []sourceEdit
	var findings []Refactoring
	context := new(syntaxContext{
		path: path, before: before, after: after,
		moduleGoVersion: file.ModuleGoVersion, baseDeclares: file.BaseDeclares,
		baseSiblingReference: file.BaseSiblingReference, baseImport: file.BaseImport,
		imports: imports,
	})
	matchers := [...]syntaxMatcher{
		deMorganEdit, boolComparisonEdit, quoteEdit, anyEdit,
		redundantAssignmentEdit, blankBindingEdit, compositeTypeEdit, fillStructEdit, legacyBuildTagEdit, importCommentEdit,
	}
	changes, aligned := alignTokens(scanSource(path, before), scanSource(path, after))
	for _, change := range changes {
		for _, match := range matchers {
			edit, finding, ok := match(context, change)
			if ok {
				edits = append(edits, edit)
				findings = append(findings, finding)
				break
			}
		}
	}
	return addStructuralRewrites(context, aligned, edits, findings)
}

func addStructuralRewrites(c *syntaxContext, aligned []alignedToken, edits []sourceEdit, findings []Refactoring) ([]sourceEdit, []Refactoring) {
	if len(aligned) == 0 || !c.parse() || !c.parseAfter() {
		return edits, findings
	}
	for _, match := range [...]structuralMatcher{
		comparisonSwaps,
		unreachableReturns,
		returnExtractions,
		extractedHelpers,
		repeatedExtractions,
		newExpressions,
		unusedFunctions,
		unusedParameters,
		reorderedParameters,
		qualifiedDotImports,
		renamedImportAliases,
		stringBuilders,
		testingContexts,
		waitGroupLaunches,
		splitStringWrites,
		invertedIfs,
		labelRenames,
		renamedFields,
		renamedTypes,
		renamedInterfaceMethods,
		renamedFunctions,
		compositeKeys,
		embeddedLiteralAssignments,
		inferredTypeArguments,
		typedAtomics,
		benchmarkLoops,
		errorsAsType,
		inlineReturnCalls,
		inlineReturnVariables,
		directMapRanges,
		stringSequenceRanges,
		mergedInitializers,
		conditionalInitializers,
		taggedSwitches,
		boundTypeSwitches,
		ifChainSwitches,
		liftedLoopConditions,
		countedLoopRanges,
		mapCopyLoops,
		sliceLoopRewrites,
		sliceContainsLoops,
		statementRewrites,
		expressionRewrites,
	} {
		for _, rewrite := range match(c, aligned) {
			edits, findings = addRewrite(edits, findings, rewrite)
		}
	}
	return edits, findings
}

type sourceRewrite struct {
	edits          []sourceEdit
	siblingEdits   map[string][]sourceEdit
	finding        syntaxRewrite
	requiredImport *sourceEdit
}

func (r *sourceRewrite) addEdits(home, file string, edits ...sourceEdit) {
	if home == file {
		r.edits = append(r.edits, edits...)
		return
	}
	if r.siblingEdits == nil {
		r.siblingEdits = make(map[string][]sourceEdit)
	}
	r.siblingEdits[file] = append(r.siblingEdits[file], edits...)
}

func (r sourceRewrite) onlyDeclaration() bool {
	if len(r.siblingEdits) != 0 {
		return false
	}
	return len(r.edits) == 1
}

// Add a rewrite only if all of its edits can be replayed together.
func addRewrite(edits []sourceEdit, findings []Refactoring, rewrite sourceRewrite) ([]sourceEdit, []Refactoring) {
	for _, candidate := range rewrite.edits {
		if slices.ContainsFunc(edits, candidate.overlaps) {
			return edits, findings
		}
	}
	if importEdit := rewrite.requiredImport; importEdit != nil && !slices.Contains(edits, *importEdit) {
		if slices.ContainsFunc(edits, importEdit.overlaps) {
			return edits, findings
		}
		edits = append(edits, *importEdit)
	}
	return append(edits, rewrite.edits...), append(findings, rewrite.finding)
}

func quoteEdit(c *syntaxContext, change tokenChange) (sourceEdit, syntaxRewrite, bool) {
	if len(change.before) != 1 {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	if len(change.after) != 1 {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	before, after := change.before[0], change.after[0]
	if before.kind != token.STRING {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	if after.kind != token.STRING {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	if before.text[0] == after.text[0] {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	if !sameStringValue(before.text, after.text) {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	if !matchesSource(c.before, before) || !matchesSource(c.after, after) {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	return sourceEdit{before.offset, before.offset + len(before.text), after.text},
		syntaxRewrite{c.path, after.line, KindChangeQuote, "change quote"}, true
}

func sameStringValue(before, after string) bool {
	left, err := strconv.Unquote(before)
	if err != nil {
		return false
	}
	right, err := strconv.Unquote(after)
	if err != nil {
		return false
	}
	return left == right
}

func matchesSource(source []byte, tok sourceToken) bool {
	return bytes.HasPrefix(source[tok.offset:], []byte(tok.text))
}

type syntaxRewrite struct {
	file        string
	line        int
	kind        Kind
	description string
}

func (r syntaxRewrite) Describe() string { return r.description }
func (r syntaxRewrite) Kind() Kind       { return r.kind }
func (r syntaxRewrite) Line() int        { return r.line }
func (r syntaxRewrite) Path() string     { return r.file }
func (syntaxRewrite) sealedRefactoring() {}
