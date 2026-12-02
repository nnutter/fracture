package refactor

import (
	"go/ast"
	"go/token"
	"go/types"
)

func simplifyReflectTypeAssert(c *syntaxContext, before, after ast.Expr) (sourceRewrite, bool) {
	assertion, ok := before.(*ast.TypeAssertExpr)
	if !ok {
		return sourceRewrite{}, false
	}
	target := unaryCall(after)
	if target == nil || !c.usesGoVersion("go1.25") {
		return sourceRewrite{}, false
	}
	index, ok := target.Fun.(*ast.IndexExpr)
	if !ok || !packageFunction(c.targetBindings(), index.X, "reflect", "TypeAssert") {
		return sourceRewrite{}, false
	}
	receiver := reflectionInterfaceReceiver(c.localBindings(), assertion)
	if receiver == nil || !hasBaseReflectQualifier(c, index.X, before.Pos()) {
		return sourceRewrite{}, false
	}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, after.Pos()), "reflecttypeassert", "analyzer reflecttypeassert"}
	return replaceAroundSwappedOperands(c, before, after, [2]ast.Expr{receiver, assertion.Type}, [2]ast.Expr{index.Index, target.Args[0]}, finding)
}

func reflectionInterfaceReceiver(bindings *localBindings, assertion *ast.TypeAssertExpr) ast.Expr {
	call, ok := ast.Unparen(assertion.X).(*ast.CallExpr)
	switch {
	case !ok:
		return nil
	case !isArgumentlessCall(call):
		return nil
	}
	// A single-result assertion panics on a mismatch. Only the comma-ok
	// form has the same result as reflect.TypeAssert.
	if _, ok := bindings.info.TypeOf(assertion).(*types.Tuple); !ok {
		return nil
	}
	method, ok := call.Fun.(*ast.SelectorExpr)
	switch {
	case !ok:
		return nil
	case method.Sel.Name != "Interface":
		return nil
	case !isNamedType(bindings.info.TypeOf(method.X), "reflect", "Value"):
		return nil
	}
	return method.X
}

func hasBaseReflectQualifier(c *syntaxContext, fun ast.Expr, at token.Pos) bool {
	sel, ok := fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	id, ok := sel.X.(*ast.Ident)
	if !ok {
		return false
	}
	object, resolved := qualifierInBase(c, id.Name, at)
	if !resolved {
		return false
	}
	imported, ok := object.(*types.PkgName)
	if !ok {
		return false
	}
	return imported.Imported().Path() == "reflect"
}
