package refactor

import (
	"go/ast"
	"go/types"
)

func simplifySliceClip(c *syntaxContext, before, after ast.Expr) (sourceRewrite, bool) {
	slice, ok := before.(*ast.SliceExpr)
	target := unaryCall(after)
	switch {
	case !ok:
		return sourceRewrite{}, false
	case target == nil:
		return sourceRewrite{}, false
	case !c.usesGoVersion("go1.21"):
		return sourceRewrite{}, false
	case !isFullSliceClip(c, slice):
		return sourceRewrite{}, false
	case !packageFunction(c.targetBindings(), target.Fun, "slices", "Clip"):
		return sourceRewrite{}, false
	}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, after.Pos()), "slicesclip", "analyzer slicesclip"}
	rewrite, ok := replaceAroundOperands(c, before, after, []ast.Expr{slice.X}, target.Args, finding)
	if !ok {
		return sourceRewrite{}, false
	}
	return withRequiredImport(c, rewrite, "slices", target, before.Pos())
}

func isFullSliceClip(c *syntaxContext, slice *ast.SliceExpr) bool {
	switch {
	case !slice.Slice3:
		return false
	case slice.Low != nil:
		return false
	case !canOmitHighBound(c, slice):
		return false
	case !isSliceLength(c, slice.X, slice.Max):
		return false
	}
	typ := c.localBindings().info.TypeOf(slice.X)
	if typ == nil {
		return false
	}
	_, ok := typ.Underlying().(*types.Slice)
	return ok
}
