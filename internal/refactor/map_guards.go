package refactor

import (
	"go/ast"
	"go/constant"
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

func removeMapIncrementGuard(c *syntaxContext, guard *ast.IfStmt, after ast.Stmt) (sourceRewrite, bool) {
	target, ok := after.(*ast.IncDecStmt)
	switch {
	case !ok:
		return sourceRewrite{}, false
	case target.Tok != token.INC:
		return sourceRewrite{}, false
	}
	bindings := c.localBindings()
	lookup := guardedMapLookup(bindings, guard)
	increment := guardedMapIncrement(bindings, guard, lookup)
	if increment == nil {
		return sourceRewrite{}, false
	}
	index, ok := target.X.(*ast.IndexExpr)
	switch {
	case !ok:
		return sourceRewrite{}, false
	case mapType(c.targetBindings(), index.X) == nil:
		return sourceRewrite{}, false
	}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, after.Pos()), "analyzer-s1036", "Simplify map access"}
	retained := []retainedSpan{retainNodes(increment.X, target.X)}
	return replaceAroundSpans(c, guard.Pos(), guard.End(), after, retained, finding)
}

func guardedMapIncrement(bindings *localBindings, guard *ast.IfStmt, lookup *ast.IndexExpr) *ast.IncDecStmt {
	otherwise, ok := guard.Else.(*ast.BlockStmt)
	switch {
	case lookup == nil:
		return nil
	case !ok:
		return nil
	case len(guard.Body.List) != 1:
		return nil
	case len(otherwise.List) != 1:
		return nil
	}
	increment, ok := guard.Body.List[0].(*ast.IncDecStmt)
	switch {
	case !ok:
		return nil
	case increment.Tok != token.INC:
		return nil
	case !matchesGuardedIndex(bindings, lookup, increment.X):
		return nil
	}
	if !setsGuardedIndexToOne(bindings, lookup, otherwise.List[0]) {
		return nil
	}
	return increment
}

func setsGuardedIndexToOne(bindings *localBindings, lookup *ast.IndexExpr, stmt ast.Stmt) bool {
	first := scalarAssignment(stmt, token.ASSIGN)
	switch {
	case first == nil:
		return false
	case !matchesGuardedIndex(bindings, lookup, first.Lhs[0]):
		return false
	}
	value := bindings.info.Types[first.Rhs[0]].Value
	return value != nil && constant.Compare(value, token.EQL, constant.MakeInt64(1))
}

func matchesGuardedIndex(bindings *localBindings, lookup *ast.IndexExpr, expr ast.Expr) bool {
	index, ok := ast.Unparen(expr).(*ast.IndexExpr)
	return ok && sameMapLookup(bindings, lookup, index.X, index.Index)
}
