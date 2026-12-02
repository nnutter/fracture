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
		kind, description := blankBindingKind(c, node, blank.offset)
		if kind == "" {
			continue
		}
		finding := syntaxRewrite{c.path, change.nextAfter.line, kind, description}
		return sourceEdit{start: comma.offset, end: blank.offset + 1}, finding, true
	}
	return sourceEdit{}, syntaxRewrite{}, false
}

func blankBindingKind(c *syntaxContext, node ast.Node, offset int) (Kind, string) {
	switch stmt := node.(type) {
	case *ast.RangeStmt:
		if isBlankAt(c, stmt.Value, offset) {
			return KindSimplifyRange, "remove blank range value"
		}
	case *ast.AssignStmt:
		if isBlankReceive(c, stmt, offset) {
			return KindRemoveBlankReceive, "remove blank receive result"
		}
	}
	return "", ""
}

func isBlankReceive(c *syntaxContext, stmt *ast.AssignStmt, offset int) bool {
	if len(stmt.Lhs) != 2 {
		return false
	}
	if len(stmt.Rhs) != 1 {
		return false
	}
	if !isBlankAt(c, stmt.Lhs[1], offset) {
		return false
	}
	expr, ok := ast.Unparen(stmt.Rhs[0]).(*ast.UnaryExpr)
	if !ok {
		return false
	}
	return expr.Op == token.ARROW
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
