package refactor

import (
	"go/ast"
	"go/token"
)

func liftedLoopConditions(c *syntaxContext, aligned []alignedToken) []sourceRewrite {
	var rewrites []sourceRewrite
	for before, after := range alignedNodes[*ast.ForStmt](c, aligned) {
		if rewrite, ok := liftLoopCondition(c, before, after); ok {
			rewrites = append(rewrites, rewrite)
		}
	}
	return rewrites
}

func liftLoopCondition(c *syntaxContext, before, after *ast.ForStmt) (sourceRewrite, bool) {
	switch {
	case !conditionOnlyLoop(before):
		return sourceRewrite{}, false
	case !conditionOnlyLoop(after):
		return sourceRewrite{}, false
	case before.Cond != nil:
		return sourceRewrite{}, false
	case after.Cond == nil:
		return sourceRewrite{}, false
	case len(before.Body.List) == 0:
		return sourceRewrite{}, false
	}
	condition := leadingBreakCondition(before.Body.List[0])
	if condition == nil {
		return sourceRewrite{}, false
	}
	retained := negatedConditionSpans(c, condition, after.Cond)
	if retained == nil {
		return sourceRewrite{}, false
	}
	retained = appendLoopBodySpans(retained, before.Body.List[1:], after.Body.List)
	if retained == nil {
		return sourceRewrite{}, false
	}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, after.Pos()), "analyzer-qf1006", "Lift into loop condition"}
	return replaceAroundSpans(c, before.Pos(), before.End(), after, retained, finding)
}

func conditionOnlyLoop(loop *ast.ForStmt) bool {
	if loop.Init != nil {
		return false
	}
	return loop.Post == nil
}

func leadingBreakCondition(stmt ast.Stmt) ast.Expr {
	guard, ok := stmt.(*ast.IfStmt)
	switch {
	case !ok:
		return nil
	case guard.Init != nil:
		return nil
	case guard.Else != nil:
		return nil
	case len(guard.Body.List) != 1:
		return nil
	}
	branch, ok := guard.Body.List[0].(*ast.BranchStmt)
	switch {
	case !ok:
		return nil
	case branch.Tok != token.BREAK:
		return nil
	case branch.Label != nil:
		return nil
	}
	return guard.Cond
}

func negatedConditionSpans(c *syntaxContext, before, after ast.Expr) []retainedSpan {
	if operand := negatedOperand(ast.Unparen(before)); operand != nil {
		return []retainedSpan{retainNodes(operand, ast.Unparen(after))}
	}
	if operand := negatedOperand(ast.Unparen(after)); operand != nil {
		return []retainedSpan{retainNodes(ast.Unparen(before), operand)}
	}
	left, ok := ast.Unparen(before).(*ast.BinaryExpr)
	right, matched := ast.Unparen(after).(*ast.BinaryExpr)
	switch {
	case !ok:
		return nil
	case !matched:
		return nil
	case !oppositeComparison(left.Op, right.Op):
		return nil
	case !safeComparisonNegation(c, left):
		return nil
	}
	return []retainedSpan{retainNodes(left.X, right.X), retainNodes(left.Y, right.Y)}
}

func safeComparisonNegation(c *syntaxContext, comparison *ast.BinaryExpr) bool {
	return equalityOperator(comparison.Op) || orderedWithoutNaN(c.localBindings().info.TypeOf(comparison.X))
}

func skipLeadingEmptyStatements(body []ast.Stmt) []ast.Stmt {
	for i, stmt := range body {
		if _, ok := stmt.(*ast.EmptyStmt); !ok {
			return body[i:]
		}
	}
	return nil
}

func appendLoopBodySpans(retained []retainedSpan, before, after []ast.Stmt) []retainedSpan {
	body := skipLeadingEmptyStatements(before)
	afterBody := skipLeadingEmptyStatements(after)
	if (len(body) == 0) != (len(afterBody) == 0) {
		return nil
	}
	if len(body) != 0 {
		retained = append(retained, retainedSpan{statementListSpan(body), statementListSpan(afterBody)})
	}
	return retained
}
