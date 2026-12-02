package refactor

import (
	"go/ast"
	"go/token"
	"go/types"
)

func invertedIfs(c *syntaxContext, aligned []alignedToken) []sourceRewrite {
	var rewrites []sourceRewrite
	for before, after := range alignedBlocks(c, aligned) {
		if rewrite, ok := invertTerminalIf(c, before, after); ok {
			rewrites = append(rewrites, rewrite)
		}
	}
	return rewrites
}

func invertTerminalIf(c *syntaxContext, before, after *ast.BlockStmt) (sourceRewrite, bool) {
	original := terminalIf(before)
	target := invertedGuard(after)
	switch {
	case original == nil:
		return sourceRewrite{}, false
	case target == nil:
		return sourceRewrite{}, false
	case !c.sameNode(original.then, target.alternate), !c.sameNode(original.alternate, target.then):
		return sourceRewrite{}, false
	case !oppositeConditions(c, original.stmt.Cond, target.stmt.Cond):
		return sourceRewrite{}, false
	}
	start, end := c.offset(original.stmt.Pos()), c.offset(original.stmt.End())
	targetStart, targetEnd := c.afterOffset(target.stmt.Pos()), c.afterOffset(target.alternate.End())
	if hasComment(c.before[start:end]) || hasComment(c.after[targetStart:targetEnd]) {
		return sourceRewrite{}, false
	}
	return sourceRewrite{
		edits:   []sourceEdit{{start, end, string(c.after[targetStart:targetEnd])}},
		finding: syntaxRewrite{c.path, posLine(c.afterPositions, target.stmt.Pos()), "invert-if", "invert if"},
	}, true
}

type ifBranches struct {
	stmt            *ast.IfStmt
	then, alternate ast.Stmt
}

func terminalIf(block *ast.BlockStmt) *ifBranches {
	if len(block.List) == 0 {
		return nil
	}
	stmt, ok := block.List[len(block.List)-1].(*ast.IfStmt)
	if !ok {
		return nil
	}
	alternate, ok := stmt.Else.(*ast.BlockStmt)
	switch {
	case !ok:
		return nil
	case stmt.Init != nil:
		return nil
	}
	left, right := soleReturn(stmt.Body), soleReturn(alternate)
	switch {
	case left == nil:
		return nil
	case right == nil:
		return nil
	}
	return new(ifBranches{stmt, left, right})
}

func invertedGuard(block *ast.BlockStmt) *ifBranches {
	if len(block.List) < 2 {
		return nil
	}
	stmt, ok := block.List[len(block.List)-2].(*ast.IfStmt)
	if !ok {
		return nil
	}
	ret := soleReturn(stmt.Body)
	switch {
	case stmt.Init != nil:
		return nil
	case stmt.Else != nil:
		return nil
	case ret == nil:
		return nil
	}
	return new(ifBranches{stmt, ret, block.List[len(block.List)-1]})
}

func soleReturn(block *ast.BlockStmt) *ast.ReturnStmt {
	if len(block.List) != 1 {
		return nil
	}
	ret, _ := block.List[0].(*ast.ReturnStmt)
	return ret
}

func oppositeConditions(c *syntaxContext, before, after ast.Expr) bool {
	if operand := negatedOperand(after); operand != nil {
		return c.sameNode(ast.Unparen(before), operand)
	}
	if operand := negatedOperand(before); operand != nil {
		return c.sameNode(operand, ast.Unparen(after))
	}
	left, ok := before.(*ast.BinaryExpr)
	right, matched := after.(*ast.BinaryExpr)
	switch {
	case !ok:
		return false
	case !matched:
		return false
	case !oppositeComparison(left.Op, right.Op):
		return false
	case !c.sameNode(left.X, right.X), !c.sameNode(left.Y, right.Y):
		return false
	case equalityOperator(left.Op):
		return true
	}
	return orderedWithoutNaN(c.localBindings().info.TypeOf(left.X))
}

func negatedOperand(expr ast.Expr) ast.Expr {
	if unary, ok := expr.(*ast.UnaryExpr); ok {
		if unary.Op == token.NOT {
			return ast.Unparen(unary.X)
		}
	}
	return nil
}

func orderedWithoutNaN(typ types.Type) bool {
	// Ordered floating-point comparisons are both false for NaN.
	if typ == nil {
		return false
	}
	basic, ok := typ.Underlying().(*types.Basic)
	if !ok {
		return false
	}
	return basic.Info()&(types.IsInteger|types.IsString) != 0
}

func equalityOperator(op token.Token) bool {
	switch op {
	case token.EQL, token.NEQ:
		return true
	default:
		return false
	}
}

func oppositeComparison(before, after token.Token) bool {
	switch before {
	case token.EQL:
		return after == token.NEQ
	case token.NEQ:
		return after == token.EQL
	case token.LSS:
		return after == token.GEQ
	case token.GEQ:
		return after == token.LSS
	case token.GTR:
		return after == token.LEQ
	case token.LEQ:
		return after == token.GTR
	default:
		return false
	}
}
