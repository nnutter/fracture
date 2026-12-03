package refactor

import (
	"go/ast"
	"go/token"
)

func replaceTimerReceive(c *syntaxContext, before, after ast.Stmt) (sourceRewrite, bool) {
	expr, ok := after.(*ast.ExprStmt)
	if !ok {
		return sourceRewrite{}, false
	}
	target := unaryCall(expr.X)
	timer := receivedTimer(before)
	switch {
	case target == nil:
		return sourceRewrite{}, false
	case timer == nil:
		return sourceRewrite{}, false
	case !samePackageQualifier(c, timer.Fun, target.Fun):
		return sourceRewrite{}, false
	case !packageFunction(c.localBindings(), timer.Fun, "time", "After"):
		return sourceRewrite{}, false
	case !packageFunction(c.targetBindings(), target.Fun, "time", "Sleep"):
		return sourceRewrite{}, false
	}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, after.Pos()), "analyzer-s1037", "Use time.Sleep"}
	return replaceAroundSpans(c, before.Pos(), before.End(), after, []retainedSpan{retainNodes(timer.Args[0], target.Args[0])}, finding)
}

func receivedTimer(stmt ast.Stmt) *ast.CallExpr {
	if selection, ok := stmt.(*ast.SelectStmt); ok {
		if len(selection.Body.List) != 1 {
			return nil
		}
		clause := selection.Body.List[0].(*ast.CommClause)
		if len(clause.Body) != 0 {
			return nil
		}
		stmt = clause.Comm
	}
	expr, ok := stmt.(*ast.ExprStmt)
	if !ok {
		return nil
	}
	receive, ok := ast.Unparen(expr.X).(*ast.UnaryExpr)
	if !ok {
		return nil
	}
	if receive.Op != token.ARROW {
		return nil
	}
	return unaryCall(ast.Unparen(receive.X))
}
