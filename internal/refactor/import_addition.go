package refactor

import (
	"go/ast"
	"go/token"
	"strconv"
)

// withRequiredImport replays a new leading, standalone import along with the
// rewrite that uses it. An existing import needs no edit.
func withRequiredImport(c *syntaxContext, rewrite sourceRewrite, path string) (sourceRewrite, bool) {
	for _, spec := range c.file.Imports {
		if spec.Path.Value == strconv.Quote(path) {
			return rewrite, true
		}
	}
	if len(c.afterFile.Decls) == 0 {
		return sourceRewrite{}, false
	}
	decl, ok := c.afterFile.Decls[0].(*ast.GenDecl)
	switch {
	case !ok:
		return sourceRewrite{}, false
	case decl.Tok != token.IMPORT:
		return sourceRewrite{}, false
	case decl.Lparen.IsValid():
		return sourceRewrite{}, false
	case len(decl.Specs) != 1:
		return sourceRewrite{}, false
	}
	spec := decl.Specs[0].(*ast.ImportSpec)
	if spec.Path.Value != strconv.Quote(path) {
		return sourceRewrite{}, false
	}
	start := c.afterOffset(c.afterFile.Name.End())
	end := c.afterOffset(decl.End())
	insertion := c.after[start:end]
	if hasComment(insertion) {
		return sourceRewrite{}, false
	}
	at := c.offset(c.file.Name.End())
	rewrite.edits = append(rewrite.edits, sourceEdit{at, at, string(insertion)})
	rewrite.finding.line = posLine(c.afterPositions, decl.Pos())
	return rewrite, true
}
