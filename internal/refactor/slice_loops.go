package refactor

import (
	"go/ast"
	"go/token"
	"go/types"
)

func sliceLoopRewrites(c *syntaxContext, aligned []alignedToken) []sourceRewrite {
	targets := make(map[*ast.RangeStmt]ast.Stmt)
	for before, after := range alignedNodes[ast.Stmt](c, aligned) {
		if loop, ok := before.(*ast.RangeStmt); ok {
			targets[loop] = after
		}
	}
	var rewrites []sourceRewrite
	for before, after := range alignedBlocks(c, aligned) {
		for i := 1; i < len(before.List); i++ {
			loop, ok := before.List[i].(*ast.RangeStmt)
			if !ok {
				continue
			}
			target := targets[loop]
			if target == nil && sameStatementCount(before, after) {
				// With both operands edited, a copy call may share no
				// tokens with the original loop.
				target = after.List[i]
			}
			if rewrite, ok := rewriteSliceLoop(c, loop, before.List[i-1], target); ok {
				rewrites = append(rewrites, rewrite)
			}
		}
	}
	return rewrites
}

func sameStatementCount(before, after *ast.BlockStmt) bool {
	return len(before.List) == len(after.List)
}

func rewriteSliceLoop(c *syntaxContext, loop *ast.RangeStmt, prev, after ast.Stmt) (sourceRewrite, bool) {
	if after == nil {
		return sourceRewrite{}, false
	}
	switch stmt := after.(type) {
	case *ast.ExprStmt:
		return sliceCopyLoop(c, loop, prev, stmt)
	case *ast.AssignStmt:
		return sliceAppendLoop(c, loop, prev, stmt)
	default:
		return sourceRewrite{}, false
	}
}

func sliceCopyLoop(c *syntaxContext, loop *ast.RangeStmt, prev ast.Stmt, stmt *ast.ExprStmt) (sourceRewrite, bool) {
	target := binaryCall(stmt.X)
	switch {
	case target == nil:
		return sourceRewrite{}, false
	case !callsPredeclared(c, c.targetBindings(), target, "copy"):
		return sourceRewrite{}, false
	case !c.resolvesToPredeclared("copy", loop.Pos()):
		return sourceRewrite{}, false
	}
	destination, source := indexedRangeCopyOperands(c.localBindings(), loop)
	switch {
	case destination == nil:
		return sourceRewrite{}, false
	case source == nil:
		return sourceRewrite{}, false
	case !sameSliceElementType(c.localBindings(), destination, source):
		return sourceRewrite{}, false
	case !freshCopyDestination(c, prev, destination, source):
		return sourceRewrite{}, false
	}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, target.Pos()), "analyzer-s1001", "Replace loop with call to copy()"}
	return replaceAroundSwappedOperands(c, loop, target, [2]ast.Expr{source, destination}, [2]ast.Expr(target.Args), finding)
}

func freshCopyDestination(c *syntaxContext, prev ast.Stmt, destination, source *ast.Ident) bool {
	decl := scalarAssignment(prev, token.DEFINE)
	if decl == nil {
		return false
	}
	bindings := c.localBindings()
	if !sameIdentifierBinding(&bindings.info, decl.Lhs[0].(*ast.Ident), destination) {
		return false
	}
	makeSlice := binaryCall(decl.Rhs[0])
	switch {
	case makeSlice == nil:
		return false
	case !callsPredeclared(c, bindings, makeSlice, "make"):
		return false
	}
	// copy would otherwise truncate instead of panicking on a short
	// destination, or behave differently on overlapping slices.
	return isSliceLength(c, source, makeSlice.Args[1])
}

func callsPredeclared(c *syntaxContext, bindings *localBindings, call *ast.CallExpr, name string) bool {
	id, ok := call.Fun.(*ast.Ident)
	return ok && c.isPredeclared(name, bindings.info.Uses[id])
}

func sameSliceElementType(bindings *localBindings, a, b ast.Expr) bool {
	left, right := sliceType(&bindings.info, a), sliceType(&bindings.info, b)
	switch {
	case left == nil:
		return false
	case right == nil:
		return false
	}
	return types.Identical(left.Elem(), right.Elem())
}

func sliceType(info *types.Info, expression ast.Expr) *types.Slice {
	typ := info.TypeOf(expression)
	if typ == nil {
		return nil
	}
	slice, _ := typ.Underlying().(*types.Slice)
	return slice
}
