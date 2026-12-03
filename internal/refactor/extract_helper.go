package refactor

import (
	"bytes"
	"go/ast"
	"go/token"
	"go/types"
)

func extractedHelpers(c *syntaxContext, _ []alignedToken) []sourceRewrite {
	base := collectFuncs(c.file)
	var rewrites []sourceRewrite
	for i := 1; i < len(c.afterFile.Decls); i++ {
		helper, ok := c.afterFile.Decls[i].(*ast.FuncDecl)
		if !ok {
			continue
		}
		caller, ok := c.afterFile.Decls[i-1].(*ast.FuncDecl)
		if !ok {
			continue
		}
		original := base[funcName(caller)]
		switch {
		case original == nil:
			continue
		case base[funcName(helper)] != nil:
			continue
		}
		if rewrite, ok := extractHelper(c, original, caller, helper); ok {
			rewrites = append(rewrites, rewrite)
		}
	}
	return rewrites
}

func extractHelper(c *syntaxContext, base, caller, helper *ast.FuncDecl) (sourceRewrite, bool) {
	switch {
	case !sameHelperReceiver(c, base.Recv, caller.Recv):
		return sourceRewrite{}, false
	case !sameHelperReceiver(c, base.Recv, helper.Recv):
		return sourceRewrite{}, false
	case !sameHelperSignature(c, base.Type, caller.Type):
		return sourceRewrite{}, false
	case helper.Doc != nil:
		return sourceRewrite{}, false
	case !sameHelperSignature(c, base.Type, helper.Type):
		return sourceRewrite{}, false
	case !matchesMovedBody(c, base.Body, helper.Body):
		return sourceRewrite{}, false
	case !forwardsToHelper(c.targetBindings(), caller, helper):
		return sourceRewrite{}, false
	case c.baseDeclares != nil && c.baseDeclares(c.file.Name.Name, helper.Name.Name):
		return sourceRewrite{}, false
	}
	return replayExtractedHelper(c, base, caller, helper)
}

func sameHelperReceiver(c *syntaxContext, base, after *ast.FieldList) bool {
	switch {
	case base == nil:
		return after == nil
	case after == nil:
		return false
	}
	return c.sameNode(base, after)
}

func sameHelperSignature(c *syntaxContext, base, helper *ast.FuncType) bool {
	switch {
	case base.TypeParams != nil:
		return false
	case helper.TypeParams != nil:
		return false
	case !c.sameNode(base.Params, helper.Params):
		return false
	case base.Results == nil:
		return helper.Results == nil
	case helper.Results == nil:
		return false
	}
	return c.sameNode(base.Results, helper.Results)
}

func matchesMovedBody(c *syntaxContext, base, helper *ast.BlockStmt) bool {
	switch {
	case base == nil:
		return false
	case helper == nil:
		return false
	case len(base.List) < 2:
		return false
	case len(base.List) != len(helper.List):
		return false
	}
	for i, stmt := range base.List {
		if c.sameNode(stmt, helper.List[i]) {
			return true
		}
	}
	return false
}

func forwardsToHelper(bindings *localBindings, caller, helper *ast.FuncDecl) bool {
	call := forwardedCall(bindings, caller.Body)
	if call == nil {
		return false
	}
	if !callsExtractedHelper(bindings, call, caller, helper) {
		return false
	}
	fn, ok := bindings.info.Defs[caller.Name].(*types.Func)
	if !ok || !fixedArity(call, fn.Signature().Params().Len()) {
		return false
	}
	params := fn.Signature().Params()
	for i, arg := range call.Args {
		if !identifierUses(bindings, arg, params.At(i)) {
			return false
		}
	}
	return true
}

func callsExtractedHelper(bindings *localBindings, call *ast.CallExpr, caller, helper *ast.FuncDecl) bool {
	callee := bindings.info.Defs[helper.Name]
	if callee == nil {
		return false
	}
	if caller.Recv == nil {
		return identifierUses(bindings, call.Fun, callee)
	}
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	return passesMethodReceiver(bindings, caller, selector, callee)
}

func passesMethodReceiver(bindings *localBindings, caller *ast.FuncDecl, selector *ast.SelectorExpr, callee types.Object) bool {
	selection := bindings.info.Selections[selector]
	switch {
	case selection == nil:
		return false
	case selection.Obj() != callee:
		return false
	}
	function, ok := bindings.info.Defs[caller.Name].(*types.Func)
	return ok && identifierUses(bindings, selector.X, function.Signature().Recv())
}

func forwardedCall(bindings *localBindings, body *ast.BlockStmt) *ast.CallExpr {
	if body == nil {
		return nil
	}
	ret := finalReturn(body)
	if ret == nil {
		return nil
	}
	var expr ast.Expr
	switch len(body.List) {
	case 1:
		expr = ret.Results[0]
	case 2:
		assign := scalarAssignment(body.List[0], token.DEFINE)
		if assign == nil || !returnsAssignedValue(bindings, ret, assign) {
			return nil
		}
		expr = assign.Rhs[0]
	}
	call, _ := expr.(*ast.CallExpr)
	return call
}

func returnsAssignedValue(bindings *localBindings, ret *ast.ReturnStmt, stmt *ast.AssignStmt) bool {
	object := bindings.info.Defs[stmt.Lhs[0].(*ast.Ident)]
	return object != nil && identifierUses(bindings, ret.Results[0], object)
}

func replayExtractedHelper(c *syntaxContext, base, caller, helper *ast.FuncDecl) (sourceRewrite, bool) {
	gap := c.after[c.afterOffset(caller.End()):c.afterOffset(helper.Pos())]
	if len(bytes.TrimSpace(gap)) != 0 {
		return sourceRewrite{}, false
	}
	header := c.after[c.afterOffset(helper.Pos()):c.afterOffset(helper.Body.Pos())]
	wrapper := c.after[c.afterOffset(caller.Body.Pos()):c.afterOffset(caller.Body.End())]
	if hasComment(header) || hasComment(wrapper) {
		return sourceRewrite{}, false
	}
	start, end := c.offset(base.Body.Pos()), c.offset(base.End())
	kind, description := KindExtractFunction, "extract function"
	if helper.Recv != nil {
		kind, description = "extract-method", "extract method"
	}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, helper.Pos()), kind, description}
	edits := []sourceEdit{{start, end, string(wrapper)}, {end, end, string(gap) + string(header) + string(c.before[start:end])}}
	return sourceRewrite{edits: edits, finding: finding}, true
}
