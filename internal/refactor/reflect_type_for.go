package refactor

import "go/ast"

func simplifyReflectTypeFor(c *syntaxContext, before, after ast.Expr) (sourceRewrite, bool) {
	call, ok := after.(*ast.CallExpr)
	if !ok || !isArgumentlessCall(call) {
		return sourceRewrite{}, false
	}
	target, ok := call.Fun.(*ast.IndexExpr)
	if !ok || !c.usesGoVersion("go1.22") {
		return sourceRewrite{}, false
	}
	pointer, typeOf := reflectedPointer(c, before)
	if pointer == nil {
		return sourceRewrite{}, false
	}
	if !samePackageQualifier(c, typeOf, target.X) {
		return sourceRewrite{}, false
	}
	if !packageFunction(c.targetBindings(), target.X, "reflect", "TypeFor") {
		return sourceRewrite{}, false
	}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, after.Pos()), "reflecttypefor", "analyzer reflecttypefor"}
	return replaceAroundOperands(c, before, after, []ast.Expr{pointer.X}, []ast.Expr{target.Index}, finding)
}

func isArgumentlessCall(call *ast.CallExpr) bool {
	return len(call.Args) == 0 && !call.Ellipsis.IsValid()
}

func reflectedPointer(c *syntaxContext, expr ast.Expr) (*ast.StarExpr, ast.Expr) {
	outer, ok := expr.(*ast.CallExpr)
	if !ok || !isArgumentlessCall(outer) {
		return nil, nil
	}
	elem, ok := outer.Fun.(*ast.SelectorExpr)
	switch {
	case !ok:
		return nil, nil
	case elem.Sel.Name != "Elem":
		return nil, nil
	}
	typeOf := unaryCall(elem.X)
	if typeOf == nil {
		return nil, nil
	}
	if !packageFunction(c.localBindings(), typeOf.Fun, "reflect", "TypeOf") {
		return nil, nil
	}
	return nilPointerConversion(c, typeOf.Args[0]), typeOf.Fun
}

func nilPointerConversion(c *syntaxContext, expr ast.Expr) *ast.StarExpr {
	call := unaryCall(expr)
	if call == nil {
		return nil
	}
	pointer, ok := ast.Unparen(call.Fun).(*ast.StarExpr)
	if !ok {
		return nil
	}
	id, ok := ast.Unparen(call.Args[0]).(*ast.Ident)
	if !ok {
		return nil
	}
	info := &c.localBindings().info
	if !info.Types[call.Fun].IsType() || !c.isPredeclared("nil", info.Uses[id]) {
		return nil
	}
	return pointer
}
