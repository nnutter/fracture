package refactor

import (
	"go/ast"
	"go/token"
)

func makeNanosecondsExplicit(c *syntaxContext, before, after ast.Expr) (sourceRewrite, bool) {
	call, target := unaryCall(before), unaryCall(after)
	switch {
	case call == nil:
		return sourceRewrite{}, false
	case target == nil:
		return sourceRewrite{}, false
	case !sameDurationCall(c, call, target):
		return sourceRewrite{}, false
	}
	product, ok := target.Args[0].(*ast.BinaryExpr)
	if !ok || !multipliesByNanosecond(c, call.Fun, product) {
		return sourceRewrite{}, false
	}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, product.Pos()), "analyzer-sa1004-nanoseconds", "Explicitly use nanoseconds"}
	return replaceAroundOperands(c, call.Args[0], product, call.Args, []ast.Expr{product.X}, finding)
}

func sameDurationCall(c *syntaxContext, call, target *ast.CallExpr) bool {
	literal, ok := call.Args[0].(*ast.BasicLit)
	switch {
	case !ok:
		return false
	case literal.Kind != token.INT:
		return false
	}
	selector, ok := call.Fun.(*ast.SelectorExpr)
	switch {
	case !ok:
		return false
	case !samePackageQualifier(c, call.Fun, target.Fun):
		return false
	}
	bindings := c.localBindings()
	if !isNamedType(bindings.info.TypeOf(literal), "time", "Duration") {
		return false
	}
	name := selector.Sel.Name
	return packageFunction(bindings, call.Fun, "time", name) &&
		packageFunction(c.targetBindings(), target.Fun, "time", name)
}

func multipliesByNanosecond(c *syntaxContext, baseFun ast.Expr, expr *ast.BinaryExpr) bool {
	if expr.Op != token.MUL {
		return false
	}
	unit, ok := expr.Y.(*ast.SelectorExpr)
	if !ok || !samePackageQualifier(c, baseFun, unit) {
		return false
	}
	return unit.Sel.Name == "Nanosecond"
}
