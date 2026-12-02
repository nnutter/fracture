package refactor

import "go/ast"

type expressionMatcher func(*syntaxContext, ast.Expr, ast.Expr) (sourceRewrite, bool)

func expressionRewrites(c *syntaxContext, aligned []alignedToken) []sourceRewrite {
	targets := alignedExpressions(c, aligned)
	matchers := [...]expressionMatcher{
		convertRuneString,
		simplifyFormatting,
		simplifyTimeDifference,
		simplifyStringIndex,
		simplifyAppendClone,
		simplifyFormattedBytes,
		simplifyReplaceAll,
		simplifyBytesCompare,
		simplifyReflectTypeFor,
	}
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

// replaceAroundOperands keeps the original operands and separators while
// replacing the surrounding syntax.
func replaceAroundOperands(c *syntaxContext, before, after ast.Expr, args, targetArgs []ast.Expr, finding syntaxRewrite) (sourceRewrite, bool) {
	return replaceAroundOperandSpan(c, c.offset(before.Pos()), c.offset(before.End()), c.afterOffset(after.Pos()), c.afterOffset(after.End()), args, targetArgs, finding)
}

func replaceAroundOperandSpan(c *syntaxContext, start, end, targetStart, targetEnd int, args, targetArgs []ast.Expr, finding syntaxRewrite) (sourceRewrite, bool) {
	prefix := c.after[targetStart:c.afterOffset(targetArgs[0].Pos())]
	suffix := c.after[c.afterOffset(targetArgs[len(targetArgs)-1].End()):targetEnd]
	return replaceOperandWrapper(c, start, end, args, prefix, suffix, finding)
}

func replaceOperandWrapper(c *syntaxContext, start, end int, args []ast.Expr, prefix, suffix []byte, finding syntaxRewrite) (sourceRewrite, bool) {
	argStart, argEnd := c.offset(args[0].Pos()), c.offset(args[len(args)-1].End())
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
