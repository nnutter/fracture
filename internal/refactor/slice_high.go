package refactor

import (
	"go/ast"
	"go/types"
)

func simplifySliceHigh(c *syntaxContext, before, after ast.Expr) (sourceRewrite, bool) {
	slice, ok := before.(*ast.SliceExpr)
	target, targetOK := after.(*ast.SliceExpr)
	switch {
	case !ok:
		return sourceRewrite{}, false
	case !targetOK:
		return sourceRewrite{}, false
	case slice.High == nil:
		return sourceRewrite{}, false
	case slice.Slice3:
		return sourceRewrite{}, false
	case target.High != nil:
		return sourceRewrite{}, false
	case target.Slice3:
		return sourceRewrite{}, false
	case (slice.Low == nil) != (target.Low == nil):
		return sourceRewrite{}, false
	case !canOmitHighBound(c, slice):
		return sourceRewrite{}, false
	}
	retained := []retainedSpan{retainNodes(slice.X, target.X)}
	if slice.Low != nil {
		retained = append(retained, retainNodes(slice.Low, target.Low))
	}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, after.Pos()), KindSimplifySlice, "analyzer simplifyslice"}
	return replaceAroundSpans(c, before.Pos(), before.End(), after, retained, finding)
}

func canOmitHighBound(c *syntaxContext, slice *ast.SliceExpr) bool {
	info := &c.localBindings().info
	if info.TypeOf(slice) == nil {
		return false
	}
	return isSliceLength(c, slice.X, slice.High) && stableSliceLow(info, slice.Low)
}

func isSliceLength(c *syntaxContext, operand, bound ast.Expr) bool {
	receiver, ok := ast.Unparen(operand).(*ast.Ident)
	if !ok {
		return false
	}
	call := unaryCall(ast.Unparen(bound))
	if call == nil {
		return false
	}
	length, ok := call.Fun.(*ast.Ident)
	if !ok {
		return false
	}
	arg, ok := ast.Unparen(call.Args[0]).(*ast.Ident)
	if !ok {
		return false
	}
	info := &c.localBindings().info
	if !c.isPredeclared("len", info.ObjectOf(length)) {
		return false
	}
	return sameIdentifierBinding(info, receiver, arg)
}

func sameIdentifierBinding(info *types.Info, receiver, arg *ast.Ident) bool {
	object := info.ObjectOf(receiver)
	if object == nil {
		return false
	}
	return object == info.ObjectOf(arg)
}

func stableSliceLow(info *types.Info, low ast.Expr) bool {
	// An effect in the low bound could change the value read by len.
	if low == nil {
		return true
	}
	if _, ok := ast.Unparen(low).(*ast.Ident); ok {
		return true
	}
	return info.Types[low].Value != nil
}
