package refactor

import (
	"go/ast"
	"go/token"
	"go/types"
)

func tupleVariablesRange(c *syntaxContext, loop *ast.ForStmt, target *ast.RangeStmt) (sourceRewrite, bool) {
	iter := methodCall(c.targetBindings(), target.X, "go/types", "Tuple", "Variables", 0)
	switch {
	case iter == nil:
		return sourceRewrite{}, false
	case target.Value != nil:
		return sourceRewrite{}, false
	case target.Tok != token.DEFINE:
		return sourceRewrite{}, false
	}
	receiver, index := tupleLoopReceiver(c, loop)
	if receiver == nil {
		return sourceRewrite{}, false
	}
	value, updated := tupleItemAssignment(c, loop, target, receiver, index)
	switch {
	case value == nil:
		return sourceRewrite{}, false
	case updated == nil:
		return sourceRewrite{}, false
	}
	return replayTupleRange(c, loop, target, receiver, iter, value, updated)
}

func tupleLoopReceiver(c *syntaxContext, loop *ast.ForStmt) (*ast.Ident, types.Object) {
	initial := scalarAssignment(loop.Init, token.DEFINE)
	if initial == nil {
		return nil, nil
	}
	bindings := c.localBindings()
	cond, index := countedIndex(bindings, loop, initial, token.LSS, token.INC)
	switch {
	case cond == nil:
		return nil, nil
	case index == nil:
		return nil, nil
	case !startsAtIntZero(bindings, initial, index):
		return nil, nil
	case countUses(bindings, index) != 3:
		return nil, nil
	}
	receiver, _ := methodCall(bindings, cond.Y, "go/types", "Tuple", "Len", 0).(*ast.Ident)
	if receiver == nil {
		return nil, nil
	}
	variable := bindings.variable(receiver)
	if variable == nil || variableMayChange(bindings, c.file, variable) {
		return nil, nil
	}
	return receiver, index
}

func tupleItemAssignment(c *syntaxContext, loop *ast.ForStmt, target *ast.RangeStmt, receiver *ast.Ident, index types.Object) (*ast.CallExpr, *ast.AssignStmt) {
	switch {
	case len(loop.Body.List) == 0:
		return nil, nil
	case len(target.Body.List) == 0:
		return nil, nil
	}
	base := scalarAssignment(loop.Body.List[0], token.DEFINE)
	after := scalarAssignment(target.Body.List[0], token.DEFINE)
	switch {
	case base == nil:
		return nil, nil
	case after == nil:
		return nil, nil
	}
	call := unaryCall(base.Rhs[0])
	if call == nil || !isTupleItem(c.localBindings(), receiver, index, call) {
		return nil, nil
	}
	if !shadowsTupleItem(c, base.Lhs[0], target.Key, after) {
		return nil, nil
	}
	return call, after
}

func shadowsTupleItem(c *syntaxContext, original, key ast.Expr, after *ast.AssignStmt) bool {
	id, ok := key.(*ast.Ident)
	if !ok {
		return false
	}
	return c.sameNode(original, id) && c.sameNode(original, after.Lhs[0]) &&
		identNamed(after.Rhs[0], after.Lhs[0].(*ast.Ident).Name)
}

func isTupleItem(bindings *localBindings, receiver *ast.Ident, index types.Object, call *ast.CallExpr) bool {
	obj := bindings.info.Uses[receiver]
	return identifierUses(bindings, methodCall(bindings, call, "go/types", "Tuple", "At", 1), obj) &&
		identifierUses(bindings, call.Args[0], index)
}

func replayTupleRange(c *syntaxContext, loop *ast.ForStmt, target *ast.RangeStmt, receiver, iter ast.Expr, value *ast.CallExpr, after *ast.AssignStmt) (sourceRewrite, bool) {
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, target.Pos()), "analyzer-stditerators", "Replace Len/At loop with Tuple.Variables iteration"}
	kept := []retainedSpan{retainNodes(receiver, iter), retainNodes(loop.Body, target.Body)}
	rewrite, ok := replaceAroundSpans(c, loop.Pos(), loop.End(), target, kept, finding)
	if !ok {
		return sourceRewrite{}, false
	}
	edit, ok := replaceSyntax(c, value, after.Rhs[0])
	if !ok {
		return sourceRewrite{}, false
	}
	rewrite.edits = append(rewrite.edits, edit)
	return rewrite, true
}

// methodCall verifies the method's declared receiver, including promoted methods.
func methodCall(bindings *localBindings, expression ast.Expr, path, receiver, name string, arity int) ast.Expr {
	call, ok := ast.Unparen(expression).(*ast.CallExpr)
	if !ok || !fixedArity(call, arity) {
		return nil
	}
	selector, ok := call.Fun.(*ast.SelectorExpr)
	if !ok {
		return nil
	}
	selection := bindings.info.Selections[selector]
	if selection == nil {
		return nil
	}
	fn, ok := selection.Obj().(*types.Func)
	switch {
	case !ok:
		return nil
	case selection.Kind() != types.MethodVal:
		return nil
	case fn.Name() != name:
		return nil
	case !isNamedType(receiverBaseType(fn.Signature().Recv().Type()), path, receiver):
		return nil
	}
	return selector.X
}

func receiverBaseType(typ types.Type) types.Type {
	if pointer, ok := types.Unalias(typ).(*types.Pointer); ok {
		return pointer.Elem()
	}
	return typ
}
