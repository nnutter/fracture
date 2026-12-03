package refactor

import (
	"go/ast"
	"go/token"
	"strings"
)

type syntaxSpan struct {
	start, end token.Pos
}

func (s syntaxSpan) End() token.Pos { return s.end }

func (s syntaxSpan) Pos() token.Pos { return s.start }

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

// renderRetainedSpans places original text into target spans in target order.
// A base span may move or occur more than once.
func renderRetainedSpans(c *syntaxContext, target ast.Node, retained []retainedSpan) (string, bool) {
	var result strings.Builder
	start := c.afterOffset(target.Pos())
	for _, span := range retained {
		gap := c.after[start:c.afterOffset(span.after.start)]
		if hasComment(gap) {
			return "", false
		}
		result.Write(gap)
		result.Write(c.before[c.offset(span.before.start):c.offset(span.before.end)])
		start = c.afterOffset(span.after.end)
	}
	suffix := c.after[start:c.afterOffset(target.End())]
	if hasComment(suffix) {
		return "", false
	}
	result.Write(suffix)
	return result.String(), true
}
