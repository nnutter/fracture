package refactor

import (
	"go/ast"
	"go/token"
)

func sliceAppendLoop(c *syntaxContext, loop *ast.RangeStmt, previous ast.Stmt, target *ast.AssignStmt) (sourceRewrite, bool) {
	call := bulkAppend(c, target)
	decl := plainLocalDeclaration(previous)
	switch {
	case call == nil:
		return sourceRewrite{}, false
	case decl == nil:
		return sourceRewrite{}, false
	case !c.resolvesToPredeclared("append", loop.Pos()):
		return sourceRewrite{}, false
	}
	initial := uninitializedVariable(decl)
	if initial == nil {
		return sourceRewrite{}, false
	}
	destination, source := appendLoopOperands(c, loop)
	switch {
	case destination == nil:
		return sourceRewrite{}, false
	case source == nil:
		return sourceRewrite{}, false
	case !sameIdentifierBinding(&c.localBindings().info, initial, destination):
		// The destination must start nil so it cannot overwrite unread source elements.
		return sourceRewrite{}, false
	case !sameSliceElementType(c.localBindings(), destination, source):
		return sourceRewrite{}, false
	}
	return replaySliceAppend(c, loop, target, call, destination, source)
}

func bulkAppend(c *syntaxContext, target *ast.AssignStmt) *ast.CallExpr {
	if scalarAssignment(target, token.ASSIGN) == nil {
		return nil
	}
	call, ok := target.Rhs[0].(*ast.CallExpr)
	switch {
	case !ok:
		return nil
	case !call.Ellipsis.IsValid():
		return nil
	case len(call.Args) != 2:
		return nil
	case !callsPredeclared(c, c.targetBindings(), call, "append"):
		return nil
	}
	return call
}

func appendLoopOperands(c *syntaxContext, loop *ast.RangeStmt) (*ast.Ident, *ast.Ident) {
	switch {
	case loop.Tok != token.DEFINE:
		return nil, nil
	case !isNamedIdentifier(loop.Key, "_"):
		return nil, nil
	case len(loop.Body.List) != 1:
		return nil, nil
	}
	source, sourceOK := loop.X.(*ast.Ident)
	item, itemOK := loop.Value.(*ast.Ident)
	update := scalarAssignment(loop.Body.List[0], token.ASSIGN)
	switch {
	case !sourceOK:
		return nil, nil
	case !itemOK:
		return nil, nil
	case update == nil:
		return nil, nil
	}
	return appendIterationOperands(c, update, source, item)
}

func appendIterationOperands(c *syntaxContext, update *ast.AssignStmt, source, item *ast.Ident) (*ast.Ident, *ast.Ident) {
	destination, ok := update.Lhs[0].(*ast.Ident)
	call := binaryCall(update.Rhs[0])
	bindings := c.localBindings()
	switch {
	case !ok:
		return nil, nil
	case call == nil:
		return nil, nil
	case !callsPredeclared(c, bindings, call, "append"):
		return nil, nil
	}
	element, slice := bindings.info.Defs[item], bindings.info.Uses[destination]
	switch {
	case element == nil:
		return nil, nil
	case slice == nil:
		return nil, nil
	case !identifierUses(bindings, call.Args[0], slice):
		return nil, nil
	case !identifierUses(bindings, call.Args[1], element):
		return nil, nil
	}
	return destination, source
}

func replaySliceAppend(c *syntaxContext, loop *ast.RangeStmt, target *ast.AssignStmt, call *ast.CallExpr, destination, source *ast.Ident) (sourceRewrite, bool) {
	start, end := c.offset(loop.Pos()), c.offset(loop.End())
	if hasComment(c.before[start:end]) {
		return sourceRewrite{}, false
	}
	retained := []retainedSpan{
		retainNodes(destination, target.Lhs[0]),
		retainNodes(destination, call.Args[0]),
		retainNodes(source, call.Args[1]),
	}
	replacement, ok := renderRetainedSpans(c, target, retained)
	if !ok {
		return sourceRewrite{}, false
	}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, target.Pos()), "analyzer-s1011", "Replace loop with call to append"}
	return sourceRewrite{edits: []sourceEdit{{start, end, replacement}}, finding: finding}, true
}
