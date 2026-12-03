package refactor

import (
	"go/ast"
	"maps"
)

// A wrapper and its replacement may share no tokens when the operands
// change. In an aligned block of the same size, also try the same slot.
func statementRewrites(c *syntaxContext, aligned []alignedToken) []sourceRewrite {
	targets := maps.Collect(alignedNodes[ast.Stmt](c, aligned))
	var rewrites []sourceRewrite
	for before, after := range alignedBlocks(c, aligned) {
		for i, stmt := range before.List {
			if rewrite, ok := matchStatement(c, stmt, targets[stmt]); ok {
				rewrites = append(rewrites, rewrite)
			} else if sameStatementCount(before, after) {
				if rewrite, ok := matchStatement(c, stmt, after.List[i]); ok {
					rewrites = append(rewrites, rewrite)
				}
			}
		}
	}
	return rewrites
}

func matchStatement(c *syntaxContext, before, after ast.Stmt) (sourceRewrite, bool) {
	switch stmt := before.(type) {
	case *ast.IfStmt:
		if target, ok := after.(*ast.IfStmt); ok {
			return matchIfRewrite(c, stmt, target)
		}
		if stmt.Else != nil {
			return removeMapIncrementGuard(c, stmt, after)
		}
		return removeDeleteGuard(c, stmt, after)
	case *ast.SelectStmt, *ast.ExprStmt:
		return replaceTimerReceive(c, stmt, after)
	default:
		return sourceRewrite{}, false
	}
}

func matchIfRewrite(c *syntaxContext, before, after *ast.IfStmt) (sourceRewrite, bool) {
	if rewrite, ok := replaceStringIndexGuard(c, before, after); ok {
		return rewrite, true
	}
	return replaceStringPrefixGuard(c, before, after)
}

// rewritesInStatementWindows pairs adjacent statements in aligned blocks
// when the change in block length matches the expected replacement.
func rewritesInStatementWindows(c *syntaxContext, aligned []alignedToken, beforeWidth, afterWidth int, match func(*syntaxContext, []ast.Stmt, []ast.Stmt) (sourceRewrite, bool)) []sourceRewrite {
	var rewrites []sourceRewrite
	for before, after := range alignedBlocks(c, aligned) {
		slots := len(before.List) - beforeWidth + 1
		if slots != len(after.List)-afterWidth+1 {
			continue
		}
		for i := range slots {
			if rewrite, ok := match(c, before.List[i:i+beforeWidth], after.List[i:i+afterWidth]); ok {
				rewrites = append(rewrites, rewrite)
			}
		}
	}
	return rewrites
}
