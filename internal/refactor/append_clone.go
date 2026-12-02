package refactor

import (
	"go/ast"
	"go/types"
)

func simplifyAppendClone(c *syntaxContext, before, after ast.Expr) (sourceRewrite, bool) {
	call, ok := before.(*ast.CallExpr)
	target := unaryCall(after)
	switch {
	case !ok:
		return sourceRewrite{}, false
	case len(call.Args) != 2:
		return sourceRewrite{}, false
	case !call.Ellipsis.IsValid():
		return sourceRewrite{}, false
	case target == nil, !c.usesGoVersion("go1.21"):
		return sourceRewrite{}, false
	case !packageFunction(c.targetBindings(), target.Fun, "slices", "Clone"):
		return sourceRewrite{}, false
	case !isAppendToNilSlice(c, call):
		return sourceRewrite{}, false
	}
	line := posLine(c.afterPositions, target.Pos())
	finding := syntaxRewrite{c.path, line, "analyzer-appendclipped", "Replace append with slices.Clone"}
	rewrite, ok := replaceAroundOperands(c, call, target, call.Args[1:], target.Args, finding)
	if !ok {
		return sourceRewrite{}, false
	}
	return withRequiredImport(c, rewrite, "slices", target, call.Pos())
}

func isAppendToNilSlice(c *syntaxContext, call *ast.CallExpr) bool {
	bindings := c.localBindings()
	appendName, ok := call.Fun.(*ast.Ident)
	if !ok || !c.isPredeclared("append", bindings.info.Uses[appendName]) {
		return false
	}
	seed := unaryCall(ast.Unparen(call.Args[0]))
	if seed == nil {
		return false
	}
	nilName, ok := ast.Unparen(seed.Args[0]).(*ast.Ident)
	if !ok || !c.isPredeclared("nil", bindings.info.Uses[nilName]) {
		return false
	}
	typ := bindings.info.Types[seed.Fun]
	if !typ.IsType() || !types.Identical(typ.Type, bindings.info.TypeOf(call.Args[1])) {
		return false
	}
	if _, ok := typ.Type.Underlying().(*types.Slice); !ok {
		return false
	}
	return true
}
