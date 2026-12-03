package refactor

import (
	"go/ast"
	"go/token"
	"slices"
)

type expressionMatcher func(*syntaxContext, ast.Expr, ast.Expr) (sourceRewrite, bool)

func fixedArity(call *ast.CallExpr, arity int) bool {
	if call.Ellipsis.IsValid() {
		return false
	}
	return len(call.Args) == arity
}

func expressionRewrites(c *syntaxContext, aligned []alignedToken) []sourceRewrite {
	targets := alignedExpressions(c, aligned)
	returns := alignedReturnExpressions(c, aligned)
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
		simplifyReflectTypeAssert,
		simplifySliceClip,
		makeNanosecondsExplicit,
		simplifyHeaderKey,
		simplifyPromotedSelector,
	}
	var rewrites []sourceRewrite
	for node := range ast.Preorder(c.file) {
		before, ok := node.(ast.Expr)
		if !ok {
			continue
		}
		after := returns[before]
		if after == nil {
			span := alignedSpan(aligned, c.offset(before.Pos()), c.offset(before.End()), false)
			after = targets[span]
		}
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

// Repeated operand tokens can align across results in the same return.
// Pair those expressions by position in the aligned return statements.
func alignedReturnExpressions(c *syntaxContext, aligned []alignedToken) map[ast.Expr]ast.Expr {
	targets := make(map[ast.Expr]ast.Expr)
	for before, after := range alignedNodes[*ast.ReturnStmt](c, aligned) {
		if len(before.Results) != len(after.Results) {
			continue
		}
		for i, expr := range before.Results {
			targets[expr] = after.Results[i]
		}
	}
	return targets
}

// replaceAroundSwappedOperands moves the two base expressions into the
// target's syntax. The wrapper may change, but discarded text must be free
// of comments.
func replaceAroundSwappedOperands(c *syntaxContext, before, after ast.Expr, args, targetArgs [2]ast.Expr, finding syntaxRewrite) (sourceRewrite, bool) {
	start, end := c.offset(before.Pos()), c.offset(before.End())
	firstStart, firstEnd := c.offset(args[0].Pos()), c.offset(args[0].End())
	secondStart, secondEnd := c.offset(args[1].Pos()), c.offset(args[1].End())
	prefix := c.after[c.afterOffset(after.Pos()):c.afterOffset(targetArgs[0].Pos())]
	middle := c.after[c.afterOffset(targetArgs[0].End()):c.afterOffset(targetArgs[1].Pos())]
	suffix := c.after[c.afterOffset(targetArgs[1].End()):c.afterOffset(after.End())]
	if slices.ContainsFunc([][]byte{c.before[start:firstStart], c.before[firstEnd:secondStart], c.before[secondEnd:end], prefix, middle, suffix}, hasComment) {
		return sourceRewrite{}, false
	}
	replacement := string(prefix) + string(c.before[secondStart:secondEnd]) + string(middle) + string(c.before[firstStart:firstEnd]) + string(suffix)
	return sourceRewrite{edits: []sourceEdit{{start, end, replacement}}, finding: finding}, true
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

type syntaxSpan struct {
	start, end token.Pos
}

func spanOf(node ast.Node) syntaxSpan {
	return syntaxSpan{node.Pos(), node.End()}
}

type retainedSpan struct {
	before, after syntaxSpan
}

func retainNodes(before, after ast.Node) retainedSpan {
	return retainedSpan{spanOf(before), spanOf(after)}
}

// replaceAroundSpans transfers syntax between retained spans in source
// order. Changes inside those spans stay in the remaining diff.
func replaceAroundSpans(c *syntaxContext, start, end token.Pos, target ast.Node, retained []retainedSpan, finding syntaxRewrite) (sourceRewrite, bool) {
	var edits []sourceEdit
	beforeStart, afterStart := c.offset(start), c.afterOffset(target.Pos())
	for _, span := range retained {
		beforeEnd, afterEnd := c.offset(span.before.start), c.afterOffset(span.after.start)
		edit, ok := replaceGap(c, beforeStart, beforeEnd, afterStart, afterEnd)
		if !ok {
			return sourceRewrite{}, false
		}
		edits = append(edits, edit)
		beforeStart, afterStart = c.offset(span.before.end), c.afterOffset(span.after.end)
	}
	edit, ok := replaceGap(c, beforeStart, c.offset(end), afterStart, c.afterOffset(target.End()))
	if !ok {
		return sourceRewrite{}, false
	}
	return sourceRewrite{edits: append(edits, edit), finding: finding}, true
}

func replaceGap(c *syntaxContext, start, end, targetStart, targetEnd int) (sourceEdit, bool) {
	target := c.after[targetStart:targetEnd]
	if hasComment(c.before[start:end]) || hasComment(target) {
		return sourceEdit{}, false
	}
	return sourceEdit{start, end, string(target)}, true
}
