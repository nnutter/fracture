package refactor

import (
	"go/ast"
	"go/types"
)

func simplifyBufferString(c *syntaxContext, before, after ast.Expr) (sourceRewrite, bool) {
	conversion := unaryCall(before)
	target := bufferMethod(c.targetBindings(), after, "String")
	switch {
	case conversion == nil:
		return sourceRewrite{}, false
	case target == nil:
		return sourceRewrite{}, false
	}
	bindings := c.localBindings()
	typ := bindings.info.Types[conversion.Fun]
	switch {
	case !typ.IsType():
		return sourceRewrite{}, false
	case !types.Identical(typ.Type, types.Typ[types.String]):
		return sourceRewrite{}, false
	}
	receiver := bufferMethod(bindings, conversion.Args[0], "Bytes")
	if receiver == nil {
		return sourceRewrite{}, false
	}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, after.Pos()), "analyzer-s1030", "Simplify conversion"}
	return replaceAroundOperands(c, before, after, []ast.Expr{receiver}, []ast.Expr{target}, finding)
}

func bufferMethod(bindings *localBindings, expr ast.Expr, name string) ast.Expr {
	call, ok := ast.Unparen(expr).(*ast.CallExpr)
	if !ok || !fixedArity(call, 0) {
		return nil
	}
	method, ok := call.Fun.(*ast.SelectorExpr)
	switch {
	case !ok:
		return nil
	case method.Sel.Name != name:
		return nil
	case bindings.info.Selections[method] == nil:
		return nil
	case !isNamedType(bindings.info.TypeOf(method.X), "bytes", "Buffer"):
		// Bytes panics on a nil pointer, while String accepts it.
		return nil
	}
	return method.X
}
