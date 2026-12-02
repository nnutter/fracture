package refactor

import (
	"go/ast"
	"go/token"
)

func blankBindingEdit(c *syntaxContext, change tokenChange) (sourceEdit, syntaxRewrite, bool) {
	if !dropsBlankBinding(change) {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	if !c.parse() {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	comma, blank := change.before[0], change.before[1]
	for node := range ast.Preorder(c.file) {
		loop, ok := node.(*ast.RangeStmt)
		if !ok {
			continue
		}
		if isBlankAt(c, loop.Value, blank.offset) {
			finding := syntaxRewrite{c.path, change.nextAfterLine, KindSimplifyRange, "remove blank range value"}
			return sourceEdit{start: comma.offset, end: blank.offset + 1}, finding, true
		}
	}
	return sourceEdit{}, syntaxRewrite{}, false
}

func dropsBlankBinding(change tokenChange) bool {
	if len(change.before) != 2 {
		return false
	}
	if len(change.after) != 0 {
		return false
	}
	if change.before[0].kind != token.COMMA {
		return false
	}
	return change.before[1].text == "_"
}

func isBlankAt(c *syntaxContext, expr ast.Expr, offset int) bool {
	id, ok := expr.(*ast.Ident)
	if !ok {
		return false
	}
	return c.offset(id.Pos()) == offset
}
