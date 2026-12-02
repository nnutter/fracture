package refactor

import "go/ast"

func stringSequenceRanges(c *syntaxContext, aligned []alignedToken) []sourceRewrite {
	if !c.usesGoVersion("go1.24") {
		return nil
	}
	var rewrites []sourceRewrite
	for before, after := range alignedNodes[*ast.RangeStmt](c, aligned) {
		if rewrite, ok := rangeOverStringSequence(c, before, after); ok {
			rewrites = append(rewrites, rewrite)
		}
	}
	return rewrites
}

func rangeOverStringSequence(c *syntaxContext, before, after *ast.RangeStmt) (sourceRewrite, bool) {
	if !keepsRangeValue(before, after) {
		return sourceRewrite{}, false
	}
	call, ok := before.X.(*ast.CallExpr)
	if !ok {
		return sourceRewrite{}, false
	}
	target, ok := after.X.(*ast.CallExpr)
	if !ok || !isStringSequencePair(c, call, target) {
		return sourceRewrite{}, false
	}
	start, end := c.offset(before.Key.Pos()), c.offset(before.Value.Pos())
	if hasComment(c.before[start:end]) {
		return sourceRewrite{}, false
	}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, after.Pos()), "stringsseq", "analyzer stringsseq"}
	rewrite, ok := replaceAroundOperands(c, call, target, call.Args, target.Args, finding)
	if !ok {
		return sourceRewrite{}, false
	}
	rewrite.edits = append(rewrite.edits, sourceEdit{start: start, end: end})
	return rewrite, true
}

func keepsRangeValue(before, after *ast.RangeStmt) bool {
	switch {
	case !identNamed(before.Key, "_"):
		return false
	case before.Tok != after.Tok:
		return false
	case after.Value != nil:
		return false
	}
	if _, ok := before.Value.(*ast.Ident); !ok {
		return false
	}
	_, ok := after.Key.(*ast.Ident)
	return ok
}

func isStringSequencePair(c *syntaxContext, call, target *ast.CallExpr) bool {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	switch {
	case !ok:
		return false
	case !samePackageQualifier(c, call.Fun, target.Fun):
		return false
	}
	name := selector.Sel.Name
	var arity int
	switch name {
	case "Fields":
		arity = 1
	case "Split", "SplitAfter":
		arity = 2
	default:
		return false
	}
	return fixedArity(call, arity) && fixedArity(target, arity) &&
		packageFunction(c.localBindings(), call.Fun, "strings", name) &&
		packageFunction(c.targetBindings(), target.Fun, "strings", name+"Seq")
}
