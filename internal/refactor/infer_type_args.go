package refactor

import (
	"go/ast"
	"go/types"
)

func inferredTypeArguments(c *syntaxContext, aligned []alignedToken) []sourceRewrite {
	var rewrites []sourceRewrite
	for before, after := range alignedNodes[*ast.CallExpr](c, aligned) {
		if rewrite, ok := omitTypeArguments(c, before, after); ok {
			rewrites = append(rewrites, rewrite)
		}
	}
	return rewrites
}

func omitTypeArguments(c *syntaxContext, before, after *ast.CallExpr) (sourceRewrite, bool) {
	name := indexedFunction(before.Fun)
	if name == nil {
		return sourceRewrite{}, false
	}
	if !c.sameNode(name, after.Fun) {
		return sourceRewrite{}, false
	}
	if !canInferTypeArguments(c.localBindings(), before, name) {
		return sourceRewrite{}, false
	}
	start, end := c.offset(name.End()), c.offset(before.Fun.End())
	if hasComment(c.before[start:end]) {
		return sourceRewrite{}, false
	}
	line := posLine(c.afterPositions, after.Pos())
	return sourceRewrite{
		edits:   []sourceEdit{{start: start, end: end}},
		finding: syntaxRewrite{c.path, line, "infertypeargs", "analyzer infertypeargs"},
	}, true
}

func indexedFunction(expr ast.Expr) *ast.Ident {
	switch indexed := expr.(type) {
	case *ast.IndexExpr:
		id, _ := indexed.X.(*ast.Ident)
		return id
	case *ast.IndexListExpr:
		id, _ := indexed.X.(*ast.Ident)
		return id
	default:
		return nil
	}
}

func canInferTypeArguments(bindings *localBindings, call *ast.CallExpr, name *ast.Ident) bool {
	explicit := bindings.info.Instances[name].TypeArgs
	if explicit.Len() == 0 {
		return false
	}
	probe := *call
	probe.Fun = name
	info := types.Info{Instances: make(map[*ast.Ident]types.Instance)}
	if err := types.CheckExpr(bindings.fset, bindings.pkg, call.Pos(), &probe, &info); err != nil {
		return false
	}
	inferred := info.Instances[name].TypeArgs
	if inferred.Len() != explicit.Len() {
		return false
	}
	for i := range explicit.Len() {
		if !types.Identical(explicit.At(i), inferred.At(i)) {
			return false
		}
	}
	return true
}
