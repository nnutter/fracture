package refactor

import (
	"go/ast"
	"go/token"
	"go/types"
)

func replaceSliceSort(c *syntaxContext, before, after ast.Expr) (sourceRewrite, bool) {
	original, target := binaryCall(before), unaryCall(after)
	switch {
	case original == nil:
		return sourceRewrite{}, false
	case target == nil:
		return sourceRewrite{}, false
	case !packageFunction(c.targetBindings(), target.Fun, "slices", "Sort"):
		return sourceRewrite{}, false
	case !isAscendingSliceSort(c.localBindings(), original):
		return sourceRewrite{}, false
	}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, target.Pos()), "slicessort", "analyzer slicessort"}
	rewrite, ok := replaceAroundOperands(c, original, target, original.Args[:1], target.Args, finding)
	if !ok {
		return sourceRewrite{}, false
	}
	rewrite, ok = withRequiredImport(c, rewrite, "slices", target, original.Pos())
	if rewrite.requiredImport != nil {
		// The insertion starts on the line after the package clause.
		rewrite.finding.line = posLine(c.afterPositions, c.afterFile.Name.End()) + 1
	}
	return rewrite, ok
}

func isAscendingSliceSort(bindings *localBindings, call *ast.CallExpr) bool {
	source, ok := call.Args[0].(*ast.Ident)
	if !ok || !packageFunction(bindings, call.Fun, "sort", "Slice") {
		return false
	}
	slice := sliceType(&bindings.info, source)
	if slice == nil {
		return false
	}
	elem, ok := slice.Elem().Underlying().(*types.Basic)
	switch {
	case !ok:
		return false
	case elem.Info()&types.IsOrdered == 0:
		return false
	}
	// slices.Sort gives NaN a defined ordering. The comparator below does not.
	if elem.Info()&types.IsFloat != 0 {
		return false
	}
	return comparesSlicePositions(bindings, source, call.Args[1])
}

func comparesSlicePositions(bindings *localBindings, source *ast.Ident, comparator ast.Expr) bool {
	fn, ok := ast.Unparen(comparator).(*ast.FuncLit)
	if !ok {
		return false
	}
	less, ok := soleReturnValue(fn.Body).(*ast.BinaryExpr)
	switch {
	case !ok:
		return false
	case less.Op != token.LSS:
		return false
	}
	signature, ok := bindings.info.TypeOf(fn).(*types.Signature)
	switch {
	case !ok:
		return false
	case signature.Params().Len() != 2:
		return false
	}
	params := signature.Params()
	object := bindings.info.Uses[source]
	return indexesBinding(bindings, less.X, object, params.At(0)) &&
		indexesBinding(bindings, less.Y, object, params.At(1))
}

func indexesBinding(bindings *localBindings, expression ast.Expr, source, position types.Object) bool {
	index, ok := ast.Unparen(expression).(*ast.IndexExpr)
	return ok && identifierUses(bindings, index.X, source) && identifierUses(bindings, index.Index, position)
}
