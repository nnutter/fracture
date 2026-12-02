package refactor

import (
	"go/ast"
	"go/token"
	"go/types"
)

func benchmarkLoops(c *syntaxContext, aligned []alignedToken) []sourceRewrite {
	var rewrites []sourceRewrite
	for before, after := range alignedNodes[*ast.ForStmt](c, aligned) {
		if rewrite, ok := benchmarkCondition(c, before, after); ok {
			rewrites = append(rewrites, rewrite)
		}
	}
	return rewrites
}

func benchmarkCondition(c *syntaxContext, before, after *ast.ForStmt) (sourceRewrite, bool) {
	call, ok := after.Cond.(*ast.CallExpr)
	switch {
	case !ok:
		return sourceRewrite{}, false
	case len(call.Args) != 0:
		return sourceRewrite{}, false
	case after.Init == nil:
		return sourceRewrite{}, false
	case after.Post == nil:
		return sourceRewrite{}, false
	case !c.usesGoVersion("go1.24"):
		return sourceRewrite{}, false
	}
	receiver := benchmarkSelector(c.targetBindings(), call.Fun, "Loop")
	original := benchmarkBound(c.localBindings(), before)
	switch {
	case receiver == nil:
		return sourceRewrite{}, false
	case original == nil:
		return sourceRewrite{}, false
	}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, call.Pos()), "bloop", "analyzer bloop"}
	return replaceAroundOperands(c, before.Cond, after.Cond, []ast.Expr{original}, []ast.Expr{receiver}, finding)
}

func benchmarkBound(bindings *localBindings, loop *ast.ForStmt) ast.Expr {
	cmp, ok := loop.Cond.(*ast.BinaryExpr)
	if !ok || !isBenchmarkCounter(bindings, loop, cmp) {
		return nil
	}
	return benchmarkSelector(bindings, cmp.Y, "N")
}

func isBenchmarkCounter(bindings *localBindings, loop *ast.ForStmt, cmp *ast.BinaryExpr) bool {
	post, ok := loop.Post.(*ast.IncDecStmt)
	switch {
	case !ok:
		return false
	case post.Tok != token.INC:
		return false
	case cmp.Op != token.LSS:
		return false
	}
	index := benchmarkIndex(bindings, loop.Init)
	return index != nil && identifierUses(bindings, cmp.X, index) && identifierUses(bindings, post.X, index)
}

func benchmarkIndex(bindings *localBindings, stmt ast.Stmt) types.Object {
	init, ok := stmt.(*ast.AssignStmt)
	if !ok || !singleShortDeclaration(init) {
		return nil
	}
	zero, ok := init.Rhs[0].(*ast.BasicLit)
	if !ok || !isIntegerZero(zero) {
		return nil
	}
	id, ok := init.Lhs[0].(*ast.Ident)
	if !ok {
		return nil
	}
	return bindings.info.Defs[id]
}

func singleShortDeclaration(stmt *ast.AssignStmt) bool {
	switch {
	case stmt.Tok != token.DEFINE:
		return false
	case len(stmt.Lhs) != 1:
		return false
	default:
		return len(stmt.Rhs) == 1
	}
}

func isIntegerZero(literal *ast.BasicLit) bool {
	if literal.Kind != token.INT {
		return false
	}
	return literal.Value == "0"
}

func benchmarkSelector(bindings *localBindings, expr ast.Expr, name string) ast.Expr {
	sel, ok := expr.(*ast.SelectorExpr)
	switch {
	case !ok:
		return nil
	case sel.Sel.Name != name:
		return nil
	}
	typ, ok := bindings.info.TypeOf(sel.X).(*types.Pointer)
	if !ok || !isNamedType(typ.Elem(), "testing", "B") {
		return nil
	}
	if _, ok := sel.X.(*ast.Ident); !ok {
		return nil
	}
	return sel.X
}
