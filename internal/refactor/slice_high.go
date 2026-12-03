package refactor

import (
	"go/ast"
	"go/token"
	"go/types"
)

func sliceHighEdit(c *syntaxContext, change tokenChange) (sourceEdit, syntaxRewrite, bool) {
	if !dropsSliceLength(change) {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	if !c.parse() {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	start, end := change.before[0].offset, change.before[3].offset+1
	for node := range ast.Preorder(c.file) {
		slice, ok := node.(*ast.SliceExpr)
		if !ok {
			continue
		}
		if !matchesHighBound(c, slice, start, end) {
			continue
		}
		if !canOmitHighBound(c, slice) {
			break
		}
		return sourceEdit{start: start, end: end},
			syntaxRewrite{c.path, change.nextAfter.line, KindSimplifySlice, "analyzer simplifyslice"}, true
	}
	return sourceEdit{}, syntaxRewrite{}, false
}

func dropsSliceLength(change tokenChange) bool {
	switch {
	case len(change.before) != 4:
		return false
	case len(change.after) != 0:
		return false
	case change.prevAfter.kind != token.COLON:
		return false
	case change.nextAfter.kind != token.RBRACK:
		return false
	default:
		return change.before[0].text == "len"
	}
}

func matchesHighBound(c *syntaxContext, slice *ast.SliceExpr, start, end int) bool {
	if slice.High == nil {
		return false
	}
	if slice.Slice3 {
		return false
	}
	if c.offset(slice.High.Pos()) != start {
		return false
	}
	return c.offset(slice.High.End()) == end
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
