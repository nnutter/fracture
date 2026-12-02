package refactor

import (
	"go/ast"
	"go/types"
)

func simplifyTimeDifference(c *syntaxContext, before, after ast.Expr) (sourceRewrite, bool) {
	sub := unaryCall(before)
	target := unaryCall(after)
	if sub == nil {
		return sourceRewrite{}, false
	}
	if target == nil {
		return sourceRewrite{}, false
	}
	selector, ok := sub.Fun.(*ast.SelectorExpr)
	if !ok {
		return sourceRewrite{}, false
	}
	if selector.Sel.Name != "Sub" {
		return sourceRewrite{}, false
	}
	function, ok := target.Fun.(*ast.SelectorExpr)
	if !ok {
		return sourceRewrite{}, false
	}
	return replayTimeDifference(c, sub, target, selector.X, function.Sel.Name)
}

func replayTimeDifference(c *syntaxContext, sub, target *ast.CallExpr, receiver ast.Expr, name string) (sourceRewrite, bool) {
	var kind Kind
	clock, operand := receiver, sub.Args[0]
	switch name {
	case "Since":
		if _, ok := ast.Unparen(operand).(*ast.Ident); !ok {
			// Since reads the clock after evaluating its operand.
			return sourceRewrite{}, false
		}
		kind = "analyzer-s1012"
	case "Until":
		clock, operand = operand, clock
		kind = "analyzer-s1024"
	default:
		return sourceRewrite{}, false
	}
	if !matchesTimeDifference(c, clock, operand, target, name) {
		return sourceRewrite{}, false
	}
	line := posLine(c.afterPositions, target.Pos())
	finding := syntaxRewrite{c.path, line, kind, "Replace with call to time." + name}
	return replaceAroundOperand(c, sub, operand, target, target.Args[0], finding)
}

func unaryCall(expr ast.Expr) *ast.CallExpr {
	call, ok := expr.(*ast.CallExpr)
	switch {
	case !ok:
		return nil
	case len(call.Args) != 1:
		return nil
	case call.Ellipsis.IsValid():
		return nil
	default:
		return call
	}
}

func matchesTimeDifference(c *syntaxContext, clock, operand ast.Expr, target *ast.CallExpr, name string) bool {
	now, ok := clock.(*ast.CallExpr)
	if !ok {
		return false
	}
	if len(now.Args) != 0 {
		return false
	}
	bindings := c.localBindings()
	if !packageFunction(bindings, now.Fun, "time", "Now") {
		return false
	}
	if !types.Identical(bindings.info.TypeOf(operand), bindings.info.TypeOf(now)) {
		return false
	}
	if !packageFunction(c.targetBindings(), target.Fun, "time", name) {
		return false
	}
	return samePackageQualifier(c, now.Fun, target.Fun)
}

func samePackageQualifier(c *syntaxContext, before, after ast.Expr) bool {
	left, ok := before.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	right, ok := after.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	return c.sameNode(left.X, right.X)
}
