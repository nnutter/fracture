package refactor

import (
	"go/ast"
	"go/token"
	"go/types"
)

func simplifyDoubleNegation(c *syntaxContext, before, after ast.Expr) (sourceRewrite, bool) {
	outer := logicalNegation(before)
	if outer == nil {
		return sourceRewrite{}, false
	}
	inner := logicalNegation(outer.X)
	switch {
	case inner == nil:
		return sourceRewrite{}, false
	case logicalNegation(after) != nil:
		// A single negation reverses the original result.
		return sourceRewrite{}, false
	}
	original := c.localBindings().info.TypeOf(before)
	target := c.targetBindings().info.TypeOf(after)
	if original == nil || !types.Identical(original, target) {
		return sourceRewrite{}, false
	}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, after.Pos()), "analyzer-sa4013", "Remove double negation"}
	return replaceAroundOperands(c, before, after, []ast.Expr{inner.X}, []ast.Expr{after}, finding)
}

func logicalNegation(expr ast.Expr) *ast.UnaryExpr {
	unary, ok := ast.Unparen(expr).(*ast.UnaryExpr)
	if !ok {
		return nil
	}
	if unary.Op != token.NOT {
		return nil
	}
	return unary
}
