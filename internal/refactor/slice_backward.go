package refactor

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
)

func backwardSliceRange(c *syntaxContext, loop *ast.ForStmt, target *ast.RangeStmt) (sourceRewrite, bool) {
	call := unaryCall(target.X)
	value, ok := target.Value.(*ast.Ident)
	switch {
	case !ok:
		return sourceRewrite{}, false
	case target.Tok != token.DEFINE:
		return sourceRewrite{}, false
	case call == nil:
		return sourceRewrite{}, false
	case !c.usesGoVersion("go1.23"):
		return sourceRewrite{}, false
	case !packageFunction(c.targetBindings(), call.Fun, "slices", "Backward"):
		return sourceRewrite{}, false
	}
	source, index := reverseSliceOperands(c, loop)
	if source == nil {
		return sourceRewrite{}, false
	}
	if index == nil {
		return sourceRewrite{}, false
	}
	read := reverseSliceRead(c, loop, target, value, source, index)
	if read == nil {
		return sourceRewrite{}, false
	}
	return replayBackwardSlice(c, loop, target, call, source, read, value)
}

func reverseSliceOperands(c *syntaxContext, loop *ast.ForStmt) (*ast.Ident, types.Object) {
	initial := scalarAssignment(loop.Init, token.DEFINE)
	if initial == nil {
		return nil, nil
	}
	bindings := c.localBindings()
	condition, index := countedIndex(bindings, loop, initial, token.GEQ, token.DEC)
	switch {
	case condition == nil:
		return nil, nil
	case !isZeroInteger(bindings, condition.Y):
		return nil, nil
	case variableMayChange(bindings, loop.Body, index):
		return nil, nil
	}
	source := reverseSliceStart(c, initial.Rhs[0])
	return source, index
}

func reverseSliceStart(c *syntaxContext, expr ast.Expr) *ast.Ident {
	id := reverseSliceLength(c, expr)
	if id == nil {
		return nil
	}
	bindings := c.localBindings()
	variable := bindings.variable(id)
	if variable == nil || variableMayChange(bindings, c.file, variable) {
		return nil
	}
	return id
}

func reverseSliceLength(c *syntaxContext, expr ast.Expr) *ast.Ident {
	start, ok := ast.Unparen(expr).(*ast.BinaryExpr)
	switch {
	case !ok:
		return nil
	case start.Op != token.SUB:
		return nil
	}
	length := unaryCall(start.X)
	if length == nil {
		return nil
	}
	id, ok := length.Args[0].(*ast.Ident)
	if !ok {
		return nil
	}
	bindings := c.localBindings()
	one := bindings.info.Types[start.Y].Value
	switch {
	case one == nil:
		return nil
	case one.ExactString() != "1":
		return nil
	case one.Kind() != constant.Int:
		return nil
	case !isSliceLength(c, id, length):
		return nil
	case sliceType(&bindings.info, id) == nil:
		return nil
	}
	return id
}

func reverseSliceRead(c *syntaxContext, loop *ast.ForStmt, target *ast.RangeStmt, value, source *ast.Ident, index types.Object) *ast.IndexExpr {
	read := initialIndexRead(loop.Body)
	if read == nil {
		return nil
	}
	bindings := c.localBindings()
	switch {
	case !identifierUses(bindings, ast.Unparen(read.X), bindings.info.Uses[source]):
		return nil
	case !identifierUses(bindings, ast.Unparen(read.Index), index):
		return nil
	case !backwardKeepsIndex(bindings, target, index):
		return nil
	}
	for node := range ast.Preorder(loop.Body) {
		id, ok := node.(*ast.Ident)
		if !ok {
			continue
		}
		if id.Name == value.Name {
			return nil // A new name must not shadow a reference in the base body.
		}
	}
	targetBindings := c.targetBindings()
	bound := targetBindings.info.Defs[value]
	if bound == nil {
		return nil
	}
	if countUses(targetBindings, bound) == 0 {
		return nil
	}
	return read
}

func backwardKeepsIndex(bindings *localBindings, target *ast.RangeStmt, index types.Object) bool {
	if identNamed(target.Key, "_") {
		// The condition, decrement, and first element read are the only uses.
		return countUses(bindings, index) == 3
	}
	return identNamed(target.Key, index.Name())
}

// Backward reads the element before the body runs. Require the old read
// to precede any code in that iteration that can change the slice data.
func initialIndexRead(body *ast.BlockStmt) *ast.IndexExpr {
	if len(body.List) == 0 {
		return nil
	}
	var first ast.Expr
	switch stmt := body.List[0].(type) {
	case *ast.ExprStmt:
		call := unaryCall(stmt.X)
		if call == nil {
			return nil
		}
		if _, ok := ast.Unparen(call.Fun).(*ast.Ident); !ok {
			return nil
		}
		first = call.Args[0]
	case *ast.ReturnStmt:
		first = singleValue(stmt.Results)
	}
	if first == nil {
		return nil
	}
	index, _ := ast.Unparen(first).(*ast.IndexExpr)
	return index
}

func replayBackwardSlice(c *syntaxContext, loop *ast.ForStmt, target *ast.RangeStmt, call *ast.CallExpr, source *ast.Ident, read *ast.IndexExpr, value *ast.Ident) (sourceRewrite, bool) {
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, target.Pos()), "slicesbackward", "analyzer slicesbackward"}
	retained := []retainedSpan{retainNodes(source, call.Args[0]), retainNodes(loop.Body, target.Body)}
	rewrite, ok := replaceAroundSpans(c, loop.Pos(), loop.End(), target, retained, finding)
	if !ok {
		return sourceRewrite{}, false
	}
	edit, ok := replaceGap(c, c.offset(read.Pos()), c.offset(read.End()), c.afterOffset(value.Pos()), c.afterOffset(value.End()))
	if !ok {
		return sourceRewrite{}, false
	}
	rewrite.edits = append(rewrite.edits, edit)
	return withRequiredImport(c, rewrite, "slices", call, loop.Pos())
}
