package refactor

import (
	"go/ast"
	"go/token"
	"go/types"
)

func removeDeleteGuard(c *syntaxContext, guard *ast.IfStmt, after ast.Stmt) (sourceRewrite, bool) {
	switch {
	case guard.Else != nil:
		return sourceRewrite{}, false
	case len(guard.Body.List) != 1:
		return sourceRewrite{}, false
	}
	bindings := c.localBindings()
	lookup := guardedMapLookup(bindings, guard)
	call := deleteCall(c, bindings, guard.Body.List[0])
	target := deleteCall(c, c.targetBindings(), after)
	switch {
	case lookup == nil:
		return sourceRewrite{}, false
	case call == nil:
		return sourceRewrite{}, false
	case target == nil:
		return sourceRewrite{}, false
	case !sameMapLookup(bindings, lookup, call.Args[0], call.Args[1]):
		return sourceRewrite{}, false
	}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, target.Pos()), "analyzer-s1033", "Remove guard"}
	retained := []retainedSpan{retainNodes(call.Fun, target.Fun), retainNodes(call.Args[0], target.Args[0]), retainNodes(call.Args[1], target.Args[1])}
	return replaceAroundSpans(c, guard.Pos(), guard.End(), target, retained, finding)
}

func deleteCall(c *syntaxContext, bindings *localBindings, stmt ast.Stmt) *ast.CallExpr {
	expr, ok := stmt.(*ast.ExprStmt)
	if !ok {
		return nil
	}
	call := binaryCall(expr.X)
	if call == nil || !callsPredeclared(c, bindings, call, "delete") {
		return nil
	}
	return call
}

func guardedMapLookup(bindings *localBindings, guard *ast.IfStmt) *ast.IndexExpr {
	init, ok := guard.Init.(*ast.AssignStmt)
	switch {
	case !ok:
		return nil
	case init.Tok != token.DEFINE:
		return nil
	case len(init.Lhs) != 2:
		return nil
	case len(init.Rhs) != 1:
		return nil
	}
	blank, blankOK := init.Lhs[0].(*ast.Ident)
	present, presentOK := init.Lhs[1].(*ast.Ident)
	switch {
	case !blankOK:
		return nil
	case blank.Name != "_":
		return nil
	case !presentOK:
		return nil
	}
	object := bindings.info.Defs[present]
	if object == nil || !identifierUses(bindings, ast.Unparen(guard.Cond), object) {
		return nil
	}
	index, _ := ast.Unparen(init.Rhs[0]).(*ast.IndexExpr)
	return index
}

func sameMapLookup(bindings *localBindings, lookup *ast.IndexExpr, operand, key ast.Expr) bool {
	if mapType(bindings, lookup.X) == nil {
		return false
	}
	info := &bindings.info
	return sameStableValue(info, lookup.X, operand) &&
		sameStableValue(info, lookup.Index, key) &&
		types.Identical(types.Default(info.TypeOf(lookup.Index)), types.Default(info.TypeOf(key)))
}
