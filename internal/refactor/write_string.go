package refactor

import (
	"go/ast"
	"go/token"
)

func splitStringWrites(c *syntaxContext, aligned []alignedToken) []sourceRewrite {
	return rewritesInStatementWindows(c, aligned, 1, 2, splitStringWrite)
}

func splitStringWrite(c *syntaxContext, before, after []ast.Stmt) (sourceRewrite, bool) {
	base := statementCall(before[0])
	first, second := statementCall(after[0]), statementCall(after[1])
	switch {
	case base == nil:
		return sourceRewrite{}, false
	case first == nil:
		return sourceRewrite{}, false
	case second == nil:
		return sourceRewrite{}, false
	}
	receiver := writeStringReceiver(c.localBindings(), base)
	if receiver == nil || !isSameStringWriter(c, receiver, first, second) {
		return sourceRewrite{}, false
	}
	return replayStringWrites(c, base, receiver, first, second)
}

func writeStringReceiver(bindings *localBindings, call *ast.CallExpr) ast.Expr {
	if receiver := methodCall(bindings, call, "strings", "Builder", "WriteString", 1); receiver != nil {
		return receiver
	}
	return methodCall(bindings, call, "bytes", "Buffer", "WriteString", 1)
}

func isSameStringWriter(c *syntaxContext, base ast.Expr, first, second *ast.CallExpr) bool {
	if _, ok := base.(*ast.Ident); !ok {
		return false
	}
	a := writeStringReceiver(c.targetBindings(), first)
	b := writeStringReceiver(c.targetBindings(), second)
	switch {
	case a == nil:
		return false
	case b == nil:
		return false
	}
	return c.sameNode(base, a) && c.sameNode(base, b)
}

func replayStringWrites(c *syntaxContext, base *ast.CallExpr, receiver ast.Expr, first, second *ast.CallExpr) (sourceRewrite, bool) {
	args, ok := ast.Unparen(base.Args[0]).(*ast.BinaryExpr)
	switch {
	case !ok:
		return sourceRewrite{}, false
	case args.Op != token.ADD:
		return sourceRewrite{}, false
	case !discardableArgument(c.localBindings(), args.X):
		return sourceRewrite{}, false
	case !discardableArgument(c.localBindings(), args.Y):
		return sourceRewrite{}, false
	}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, first.Pos()), "writestring", "analyzer writestring"}
	spans := []retainedSpan{
		retainNodes(receiver, first.Fun.(*ast.SelectorExpr).X),
		retainNodes(args.X, first.Args[0]),
		retainNodes(args.Y, second.Args[0]),
	}
	target := syntaxSpan{first.Pos(), second.End()}
	return replaceAroundSpans(c, base.Pos(), base.End(), target, spans, finding)
}
