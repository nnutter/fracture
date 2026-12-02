package refactor

import (
	"go/ast"
	"go/constant"
	"go/token"
)

func simplifyStringIndex(c *syntaxContext, before, after ast.Expr) (sourceRewrite, bool) {
	comparison, ok := before.(*ast.BinaryExpr)
	if !ok {
		return sourceRewrite{}, false
	}
	if comparison.Op != token.GEQ {
		return sourceRewrite{}, false
	}
	index := binaryCall(comparison.X)
	if index == nil {
		return sourceRewrite{}, false
	}
	target := binaryCall(after)
	if target == nil {
		return sourceRewrite{}, false
	}
	if !isStringIndexTest(c, comparison, index, target) {
		return sourceRewrite{}, false
	}
	line := posLine(c.afterPositions, after.Pos())
	finding := syntaxRewrite{c.path, line, "analyzer-s1003", "Simplify use of strings.Index"}
	return replaceAroundOperands(c, before, after, index.Args, target.Args, finding)
}

func binaryCall(expr ast.Expr) *ast.CallExpr {
	call, ok := expr.(*ast.CallExpr)
	switch {
	case !ok:
		return nil
	case len(call.Args) != 2:
		return nil
	case call.Ellipsis.IsValid():
		return nil
	default:
		return call
	}
}

func isStringIndexTest(c *syntaxContext, comparison *ast.BinaryExpr, index, target *ast.CallExpr) bool {
	if !samePackageQualifier(c, index.Fun, target.Fun) {
		return false
	}
	bindings := c.localBindings()
	if !packageFunction(bindings, index.Fun, "strings", "Index") {
		return false
	}
	if !packageFunction(c.targetBindings(), target.Fun, "strings", "Contains") {
		return false
	}
	return isZeroInteger(bindings, comparison.Y)
}

func isZeroInteger(bindings *localBindings, expr ast.Expr) bool {
	bound := bindings.info.Types[expr].Value
	if bound == nil {
		return false
	}
	if bound.Kind() != constant.Int {
		return false
	}
	return constant.Sign(bound) == 0
}
