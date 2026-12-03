package refactor

import (
	"go/ast"
	"go/types"
)

func simplifyFormattedWrite(c *syntaxContext, before, after ast.Expr) (sourceRewrite, bool) {
	write := unaryCall(before)
	target, ok := after.(*ast.CallExpr)
	switch {
	case write == nil:
		return sourceRewrite{}, false
	case !ok:
		return sourceRewrite{}, false
	case len(target.Args) < 2:
		return sourceRewrite{}, false
	}
	base := c.localBindings()
	selector := writerSelector(base, write.Fun)
	conversion := unaryCall(write.Args[0])
	switch {
	case selector == nil:
		return sourceRewrite{}, false
	case conversion == nil:
		return sourceRewrite{}, false
	}
	format := sprintfConversion(base, conversion)
	switch {
	case format == nil:
		return sourceRewrite{}, false
	case !formattedWriteTarget(c, selector.X, format, target):
		return sourceRewrite{}, false
	}
	finding := syntaxRewrite{
		c.path, posLine(c.afterPositions, target.Pos()), "analyzer-qf1012",
		"Use fmt.Fprintf(...) instead of Write([]byte(fmt.Sprintf(...)))",
	}
	retained := []retainedSpan{
		retainNodes(selector.X, target.Args[0]),
		{argumentListSpan(format.Args), argumentListSpan(target.Args[1:])},
	}
	return replaceAroundSpans(c, write.Pos(), write.End(), target, retained, finding)
}

func writerSelector(bindings *localBindings, expr ast.Expr) *ast.SelectorExpr {
	selector, ok := expr.(*ast.SelectorExpr)
	switch {
	case !ok:
		return nil
	case selector.Sel.Name != "Write":
		return nil
	}
	selection := bindings.info.Selections[selector]
	switch {
	case selection == nil:
		return nil
	case selection.Kind() != types.MethodVal:
		return nil
	}
	return selector
}

func formattedWriteTarget(c *syntaxContext, receiver ast.Expr, format, target *ast.CallExpr) bool {
	after := c.targetBindings()
	switch {
	case len(target.Args) != len(format.Args)+1:
		return false
	case target.Ellipsis.IsValid() != format.Ellipsis.IsValid():
		return false
	case !samePackageQualifier(c, format.Fun, target.Fun):
		return false
	case !packageFunction(after, target.Fun, "fmt", "Fprintf"):
		return false
	}
	signature, ok := after.info.TypeOf(target.Fun).(*types.Signature)
	if !ok {
		return false
	}
	typ := c.localBindings().info.TypeOf(receiver)
	return typ != nil && types.AssignableTo(typ, signature.Params().At(0).Type())
}

func argumentListSpan(args []ast.Expr) syntaxSpan {
	return syntaxSpan{args[0].Pos(), args[len(args)-1].End()}
}
