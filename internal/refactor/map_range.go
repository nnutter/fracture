package refactor

import (
	"go/ast"
	"go/types"
)

func directMapRanges(c *syntaxContext, aligned []alignedToken) []sourceRewrite {
	var rewrites []sourceRewrite
	for before, after := range alignedNodes[*ast.RangeStmt](c, aligned) {
		if rewrite, ok := removeMapsKeys(c, before, after); ok {
			rewrites = append(rewrites, rewrite)
		}
	}
	return rewrites
}

func removeMapsKeys(c *syntaxContext, before, after *ast.RangeStmt) (sourceRewrite, bool) {
	call := unaryCall(before.X)
	switch {
	case call == nil:
		return sourceRewrite{}, false
	case before.Value != nil:
		return sourceRewrite{}, false
	case !c.usesGoVersion("go1.23"):
		return sourceRewrite{}, false
	case !packageFunction(c.localBindings(), call.Fun, "maps", "Keys"):
		return sourceRewrite{}, false
	case mapType(c.localBindings(), call.Args[0]) == nil:
		return sourceRewrite{}, false
	case mapType(c.targetBindings(), after.X) == nil:
		return sourceRewrite{}, false
	}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, after.Pos()), "analyzer-maprange", "Remove unnecessary call to maps.Keys"}
	return replaceAroundOperands(c, before.X, after.X, call.Args, []ast.Expr{ast.Unparen(after.X)}, finding)
}

func mapType(bindings *localBindings, expr ast.Expr) *types.Map {
	typ := bindings.info.TypeOf(expr)
	if typ == nil {
		return nil
	}
	m, _ := typ.Underlying().(*types.Map)
	return m
}
