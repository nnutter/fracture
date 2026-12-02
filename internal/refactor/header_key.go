package refactor

import "go/ast"

func simplifyHeaderKey(c *syntaxContext, before, after ast.Expr) (sourceRewrite, bool) {
	call, ok := before.(*ast.CallExpr)
	if !ok {
		return sourceRewrite{}, false
	}
	target, ok := after.(*ast.CallExpr)
	if !ok || !sameHeaderMethod(c, call, target) {
		return sourceRewrite{}, false
	}
	canonical := canonicalHeaderCall(c.localBindings(), call.Args[0])
	if canonical == nil {
		return sourceRewrite{}, false
	}
	key := target.Args[0]
	if canonicalHeaderCall(c.targetBindings(), key) != nil {
		return sourceRewrite{}, false
	}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, key.Pos()), "analyzer-s1035", "Remove call to CanonicalHeaderKey"}
	return replaceAroundOperands(c, call.Args[0], key, canonical.Args, target.Args[:1], finding)
}

func sameHeaderMethod(c *syntaxContext, call, target *ast.CallExpr) bool {
	before := headerKeyMethod(c.localBindings(), call)
	if before == "" {
		return false
	}
	return before == headerKeyMethod(c.targetBindings(), target)
}

func headerKeyMethod(bindings *localBindings, call *ast.CallExpr) string {
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok || !isNamedType(bindings.info.TypeOf(selector.X), "net/http", "Header") {
		return ""
	}
	name := selector.Sel.Name
	var arity int
	switch name {
	case "Get", "Del", "Values":
		arity = 1
	case "Set", "Add":
		arity = 2
	default:
		return ""
	}
	if !fixedArity(call, arity) {
		return ""
	}
	return name
}

func canonicalHeaderCall(bindings *localBindings, expr ast.Expr) *ast.CallExpr {
	call := unaryCall(ast.Unparen(expr))
	if call == nil {
		return nil
	}
	if !packageFunction(bindings, call.Fun, "net/http", "CanonicalHeaderKey") {
		return nil
	}
	return call
}
