package refactor

import (
	"go/ast"
	"go/constant"
)

func simplifyReplaceAll(c *syntaxContext, before, after ast.Expr) (sourceRewrite, bool) {
	call, ok := before.(*ast.CallExpr)
	if !ok || !isUnlimitedReplace(c, call) {
		return sourceRewrite{}, false
	}
	target, ok := after.(*ast.CallExpr)
	switch {
	case !ok:
		return sourceRewrite{}, false
	case len(target.Args) != 3:
		return sourceRewrite{}, false
	case target.Ellipsis.IsValid():
		return sourceRewrite{}, false
	case !samePackageQualifier(c, call.Fun, target.Fun):
		return sourceRewrite{}, false
	case !packageFunction(c.targetBindings(), target.Fun, "strings", "ReplaceAll"):
		return sourceRewrite{}, false
	}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, after.Pos()), "analyzer-qf1004", "Use strings.ReplaceAll instead"}
	return replaceAroundOperands(c, before, after, call.Args[:3], target.Args, finding)
}

func isUnlimitedReplace(c *syntaxContext, call *ast.CallExpr) bool {
	switch {
	case len(call.Args) != 4:
		return false
	case call.Ellipsis.IsValid():
		return false
	case !c.usesGoVersion("go1.12"):
		return false
	}
	bindings := c.localBindings()
	if !packageFunction(bindings, call.Fun, "strings", "Replace") {
		return false
	}
	count := bindings.info.Types[call.Args[3]].Value
	switch {
	case count == nil:
		return false
	case count.Kind() != constant.Int:
		return false
	}
	return constant.Sign(count) < 0
}
