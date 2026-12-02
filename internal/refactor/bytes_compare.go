package refactor

import (
	"go/ast"
	"go/token"
)

func simplifyBytesCompare(c *syntaxContext, before, after ast.Expr) (sourceRewrite, bool) {
	comparison, ok := before.(*ast.BinaryExpr)
	switch {
	case !ok:
		return sourceRewrite{}, false
	case comparison.Op != token.EQL:
		return sourceRewrite{}, false
	}
	call, target := binaryCall(ast.Unparen(comparison.X)), binaryCall(after)
	switch {
	case call == nil:
		return sourceRewrite{}, false
	case target == nil:
		return sourceRewrite{}, false
	case !samePackageQualifier(c, call.Fun, target.Fun):
		return sourceRewrite{}, false
	}
	bindings := c.localBindings()
	if !packageFunction(bindings, call.Fun, "bytes", "Compare") || !isZeroInteger(bindings, comparison.Y) {
		return sourceRewrite{}, false
	}
	if !packageFunction(c.targetBindings(), target.Fun, "bytes", "Equal") {
		return sourceRewrite{}, false
	}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, after.Pos()), "analyzer-s1004", "Simplify use of bytes.Compare"}
	return replaceAroundOperands(c, before, after, call.Args, target.Args, finding)
}
