package refactor

import (
	"go/ast"
	"go/token"
)

func hasInitialRangeCopy(c *syntaxContext, offset int, name string) bool {
	if isIgnoredVarName(name) || !c.usesGoVersion("go1.22") {
		return false
	}
	for node := range ast.Preorder(c.file) {
		loop, ok := node.(*ast.RangeStmt)
		if !ok || !hasInitialShortDeclaration(c, loop, offset) {
			continue
		}
		return isNamedIdentifier(loop.Key, name) || isNamedIdentifier(loop.Value, name)
	}
	return false
}

func hasInitialShortDeclaration(c *syntaxContext, loop *ast.RangeStmt, offset int) bool {
	if loop.Tok != token.DEFINE {
		return false
	}
	if len(loop.Body.List) == 0 {
		return false
	}
	return c.offset(loop.Body.List[0].Pos()) == offset
}

func isNamedIdentifier(expr ast.Expr, name string) bool {
	id, ok := expr.(*ast.Ident)
	if !ok {
		return false
	}
	return id.Name == name
}
