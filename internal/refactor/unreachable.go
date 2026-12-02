package refactor

import (
	"go/ast"
	"go/token"
)

func unreachableReturns(c *syntaxContext, aligned []alignedToken) []sourceRewrite {
	if len(aligned) == 0 || !c.parse() || !c.parseAfter() {
		return nil
	}
	targets := make(map[[2]int]*ast.BlockStmt)
	for node := range ast.Preorder(c.afterFile) {
		if block, ok := node.(*ast.BlockStmt); ok {
			span := alignedSpan(aligned, c.afterOffset(block.Pos()), c.afterOffset(block.End()), true)
			targets[span] = block
		}
	}
	var rewrites []sourceRewrite
	for node := range ast.Preorder(c.file) {
		block, ok := node.(*ast.BlockStmt)
		if !ok {
			continue
		}
		span := alignedSpan(aligned, c.offset(block.Pos()), c.offset(block.End()), false)
		if rewrite, ok := unreachableReturn(c, aligned, block, targets[span]); ok {
			rewrites = append(rewrites, rewrite)
		}
	}
	return rewrites
}

func unreachableReturn(c *syntaxContext, aligned []alignedToken, before, after *ast.BlockStmt) (sourceRewrite, bool) {
	if after == nil {
		return sourceRewrite{}, false
	}
	if len(before.List) < 2 {
		return sourceRewrite{}, false
	}
	if len(after.List) == 0 {
		return sourceRewrite{}, false
	}
	dead, ok := before.List[len(before.List)-1].(*ast.ReturnStmt)
	if !ok || !returnsLiterals(dead) {
		return sourceRewrite{}, false
	}
	live, ok := before.List[len(before.List)-2].(*ast.ReturnStmt)
	if !ok {
		return sourceRewrite{}, false
	}
	target, ok := after.List[len(after.List)-1].(*ast.ReturnStmt)
	if !ok || !alignsReturn(c, aligned, live, target) {
		return sourceRewrite{}, false
	}
	start, end := c.offset(live.End()), c.offset(dead.End())
	if hasComment(c.before[start:end]) {
		return sourceRewrite{}, false
	}
	return sourceRewrite{
		edits:   []sourceEdit{{start: start, end: end}},
		finding: syntaxRewrite{c.path, posLine(c.afterPositions, after.Rbrace), KindRemoveUnreachableReturn, "analyzer unreachable"},
	}, true
}

func alignsReturn(c *syntaxContext, aligned []alignedToken, before, after *ast.ReturnStmt) bool {
	start := c.offset(before.Return)
	span := alignedSpan(aligned, start, start+len(token.RETURN.String()), false)
	if span[0] == span[1] {
		return false
	}
	return aligned[span[0]].after == c.afterOffset(after.Return)
}

// A literal-only return cannot keep a local or import in use.
func returnsLiterals(ret *ast.ReturnStmt) bool {
	for _, result := range ret.Results {
		if _, ok := ast.Unparen(result).(*ast.BasicLit); !ok {
			return false
		}
	}
	return true
}
