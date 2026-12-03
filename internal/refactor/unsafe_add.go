package refactor

import (
	"go/ast"
	"go/token"
	"go/types"
)

func replaceUnsafeAdd(c *syntaxContext, before, after ast.Expr) (sourceRewrite, bool) {
	target := binaryCall(after)
	switch {
	case target == nil:
		return sourceRewrite{}, false
	case !c.usesGoVersion("go1.17"):
		return sourceRewrite{}, false
	case !isUnsafeAdd(c.targetBindings(), target):
		return sourceRewrite{}, false
	}
	original := unaryCall(before)
	if original == nil || !samePackageQualifier(c, original.Fun, target.Fun) {
		return sourceRewrite{}, false
	}
	ptr, offset := pointerArithmetic(c, original)
	switch {
	case ptr == nil:
		return sourceRewrite{}, false
	case offset == nil:
		return sourceRewrite{}, false
	}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, target.Pos()), "unsafefuncs", "analyzer unsafefuncs"}
	kept := []retainedSpan{retainNodes(ptr, target.Args[0]), retainNodes(offset, target.Args[1])}
	return replaceAroundSpans(c, before.Pos(), before.End(), after, kept, finding)
}

func isUnsafeAdd(bindings *localBindings, call *ast.CallExpr) bool {
	fun, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	id, ok := fun.X.(*ast.Ident)
	if !ok {
		return false
	}
	builtin, ok := bindings.info.Uses[fun.Sel].(*types.Builtin)
	if !ok {
		return false
	}
	return builtin.Name() == "Add" && importsPackage(bindings.info.Uses[id], "unsafe")
}

func pointerArithmetic(c *syntaxContext, original *ast.CallExpr) (ast.Expr, ast.Expr) {
	bindings := c.localBindings()
	t := bindings.info.Types[original.Fun]
	if !t.IsType() || !types.Identical(t.Type, types.Typ[types.UnsafePointer]) {
		return nil, nil
	}
	sum, ok := ast.Unparen(original.Args[0]).(*ast.BinaryExpr)
	switch {
	case !ok:
		return nil, nil
	case sum.Op != token.ADD:
		return nil, nil
	}
	cast := unaryCall(ast.Unparen(sum.X))
	if cast == nil {
		return nil, nil
	}
	conversion := bindings.info.Types[cast.Fun]
	switch {
	case !conversion.IsType():
		return nil, nil
	case !types.Identical(conversion.Type, types.Typ[types.Uintptr]):
		return nil, nil
	case !types.Identical(bindings.info.TypeOf(cast.Args[0]), types.Typ[types.UnsafePointer]):
		return nil, nil
	}
	return cast.Args[0], sum.Y
}
