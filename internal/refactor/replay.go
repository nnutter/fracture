package refactor

import (
	"bytes"
	"go/scanner"
	"go/token"
	"strconv"
	"unicode"
	"unicode/utf8"

	"github.com/sergi/go-diff/diffmatchpatch"
)

// Replay applies verified refactorings to the before source. The difference
// between the result and the after source is the remaining edit.
func Replay(change FileChange) ([]byte, []Refactoring, error) {
	source, renames, err := ApplyLocalRenames(change)
	if err != nil {
		return nil, nil, err
	}
	var findings []Refactoring
	for _, rename := range renames {
		findings = append(findings, rename)
	}
	edits, rewrites := syntaxEdits(change.Path, source, change.After)
	findings = append(findings, rewrites...)
	sortRefactorings(findings)
	return applySourceEdits(source, edits), findings, nil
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
		tokens = append(tokens, sourceToken{kind, text, file.Offset(pos), file.Line(pos)})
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
}

func alignTokens(before, after []sourceToken) []tokenChange {
	if len(before)+len(after) > unicode.MaxRune-0x820 {
		return nil
	}
	ids := make(map[tokenKey]rune)
	left, next := tokenIDs(before, ids, 0x20)
	right, _ := tokenIDs(after, ids, next)
	diff := diffmatchpatch.New().DiffMainRunes(left, right, false)
	var changes []tokenChange
	var pending tokenChange
	for _, part := range diff {
		n := utf8.RuneCountInString(part.Text)
		switch part.Type {
		case diffmatchpatch.DiffEqual:
			if pending.changed() {
				changes = append(changes, pending)
			}
			pending = tokenChange{}
			before, after = before[n:], after[n:]
		case diffmatchpatch.DiffDelete:
			pending.before, before = before[:n], before[n:]
		case diffmatchpatch.DiffInsert:
			pending.after, after = after[:n], after[n:]
		}
	}
	if pending.changed() {
		changes = append(changes, pending)
	}
	return changes
}

func (change tokenChange) changed() bool {
	return len(change.before)+len(change.after) != 0
}

func syntaxEdits(path string, before, after []byte) ([]sourceEdit, []Refactoring) {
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
	for _, change := range alignTokens(scanSource(path, before), scanSource(path, after)) {
		if edit, line, ok := quoteEdit(before, change); ok {
			edits = append(edits, edit)
			findings = append(findings, syntaxRewrite{path, line, KindChangeQuote, "change quote"})
		}
	}
	return edits, findings
}

func quoteEdit(source []byte, change tokenChange) (sourceEdit, int, bool) {
	if len(change.before) != 1 {
		return sourceEdit{}, 0, false
	}
	if len(change.after) != 1 {
		return sourceEdit{}, 0, false
	}
	before, after := change.before[0], change.after[0]
	if before.kind != token.STRING {
		return sourceEdit{}, 0, false
	}
	if after.kind != token.STRING {
		return sourceEdit{}, 0, false
	}
	if before.text[0] == after.text[0] {
		return sourceEdit{}, 0, false
	}
	left, err := strconv.Unquote(before.text)
	if err != nil {
		return sourceEdit{}, 0, false
	}
	right, err := strconv.Unquote(after.text)
	if err != nil {
		return sourceEdit{}, 0, false
	}
	if left != right {
		return sourceEdit{}, 0, false
	}
	if !bytes.HasPrefix(source[before.offset:], []byte(before.text)) {
		return sourceEdit{}, 0, false
	}
	return sourceEdit{before.offset, before.offset + len(before.text), after.text}, after.line, true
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
