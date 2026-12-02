package refactor

import "go/ast"

type expressionMatcher func(*syntaxContext, ast.Expr, ast.Expr) (sourceRewrite, bool)

func expressionRewrites(c *syntaxContext, aligned []alignedToken) []sourceRewrite {
	targets := alignedExpressions(c, aligned)
	matchers := [...]expressionMatcher{simplifyFormatting, simplifyTimeDifference}
	var rewrites []sourceRewrite
	for node := range ast.Preorder(c.file) {
		before, ok := node.(ast.Expr)
		if !ok {
			continue
		}
		span := alignedSpan(aligned, c.offset(before.Pos()), c.offset(before.End()), false)
		if span[0] == span[1] {
			continue
		}
		after := targets[span]
		if after == nil {
			continue
		}
		for _, match := range matchers {
			if rewrite, ok := match(c, before, after); ok {
				rewrites = append(rewrites, rewrite)
				break
			}
		}
	}
	return rewrites
}

// replaceAroundOperand retains the original operand even when the target has
// a separate change to that operand.
func replaceAroundOperand(c *syntaxContext, before, arg, after, targetArg ast.Expr, finding syntaxRewrite) (sourceRewrite, bool) {
	start, end := c.offset(before.Pos()), c.offset(before.End())
	argStart, argEnd := c.offset(arg.Pos()), c.offset(arg.End())
	prefix := c.after[c.afterOffset(after.Pos()):c.afterOffset(targetArg.Pos())]
	suffix := c.after[c.afterOffset(targetArg.End()):c.afterOffset(after.End())]
	if hasComment(c.before[start:argStart]) || hasComment(c.before[argEnd:end]) {
		return sourceRewrite{}, false
	}
	if hasComment(prefix) || hasComment(suffix) {
		return sourceRewrite{}, false
	}
	return sourceRewrite{
		edits:   []sourceEdit{{start, argStart, string(prefix)}, {argEnd, end, string(suffix)}},
		finding: finding,
	}, true
}
