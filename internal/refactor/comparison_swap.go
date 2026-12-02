package refactor

import (
	"go/ast"
	"go/token"
	"sort"
)

// alignedSpan locates a node by the unchanged tokens that fall inside it.
// A rewrite can move tokens past each other, so one node may span several
// token changes while still having the same anchors on both sides.
func alignedSpan(aligned []alignedToken, start, end int, after bool) [2]int {
	search := func(offset int) int {
		return sort.Search(len(aligned), func(i int) bool {
			if after {
				return aligned[i].after >= offset
			}
			return aligned[i].before >= offset
		})
	}
	return [2]int{search(start), search(end)}
}

func comparisonSwaps(c *syntaxContext, aligned []alignedToken) []sourceRewrite {
	if len(aligned) == 0 || !c.parse() || !c.parseAfter() {
		return nil
	}
	targets := alignedComparisons(c, aligned)
	var swaps []sourceRewrite
	for node := range ast.Preorder(c.file) {
		before, ok := equality(node)
		if !ok {
			continue
		}
		start, end := c.offset(before.Pos()), c.offset(before.End())
		span := alignedSpan(aligned, start, end, false)
		after := targets[span]
		switch {
		case span[0] == span[1]:
			continue
		case after == nil:
			continue
		case before.Op != after.Op:
			continue
		}
		if swap, ok := comparisonSwap(c, before, after); ok {
			swaps = append(swaps, swap)
		}
	}
	return swaps
}

func alignedComparisons(c *syntaxContext, aligned []alignedToken) map[[2]int]*ast.BinaryExpr {
	targets := make(map[[2]int]*ast.BinaryExpr)
	for node := range ast.Preorder(c.afterFile) {
		comparison, ok := equality(node)
		if ok {
			span := alignedSpan(aligned, c.afterOffset(comparison.Pos()), c.afterOffset(comparison.End()), true)
			targets[span] = comparison
		}
	}
	return targets
}

func equality(node ast.Node) (*ast.BinaryExpr, bool) {
	binary, ok := node.(*ast.BinaryExpr)
	if !ok {
		return nil, false
	}
	switch binary.Op {
	case token.EQL, token.NEQ:
		return binary, true
	default:
		return nil, false
	}
}

func comparisonSwap(c *syntaxContext, before, after *ast.BinaryExpr) (sourceRewrite, bool) {
	if !c.sameExpression(before.X, after.Y) || !c.sameExpression(before.Y, after.X) {
		return sourceRewrite{}, false
	}
	info := &c.localBindings().info
	left, right := info.Types[before.X], info.Types[before.Y]
	switch {
	case left.Value == nil:
		return sourceRewrite{}, false
	case right.Type == nil:
		return sourceRewrite{}, false
	case right.Value != nil:
		return sourceRewrite{}, false
	}
	start, end := c.offset(before.Pos()), c.offset(before.End())
	replacement := c.after[c.afterOffset(after.Pos()):c.afterOffset(after.End())]
	if hasComment(c.before[start:end]) || hasComment(replacement) {
		return sourceRewrite{}, false
	}
	line := posLine(c.afterPositions, after.Pos())
	return sourceRewrite{
		edits:   []sourceEdit{{start, end, string(replacement)}},
		finding: syntaxRewrite{c.path, line, KindSwapComparisonOperands, "Un-Yoda-fy"},
	}, true
}
