package refactor

import (
	"go/ast"
	"go/types"
)

func convertRuneString(c *syntaxContext, before, after ast.Expr) (sourceRewrite, bool) {
	conversion, target := unaryCall(before), binaryCall(after)
	switch {
	case conversion == nil:
		return sourceRewrite{}, false
	case target == nil:
		return sourceRewrite{}, false
	}
	if !integerStringConversion(c, conversion) || !isRuneFormatting(c, target) {
		return sourceRewrite{}, false
	}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, after.Pos()), "integer-to-rune-string", "integer to rune string"}
	rewrite, ok := replaceAroundOperands(c, before, after, conversion.Args, target.Args[1:], finding)
	if !ok {
		return sourceRewrite{}, false
	}
	rewrite, ok = withRequiredImport(c, rewrite, "fmt", target, before.Pos())
	if ok {
		rewrite.finding = finding
	}
	return rewrite, ok
}

func integerStringConversion(c *syntaxContext, call *ast.CallExpr) bool {
	name, ok := call.Fun.(*ast.Ident)
	switch {
	case !ok:
		return false
	case name.Name != "string":
		return false
	}
	info := &c.localBindings().info
	if !c.isPredeclared(name.Name, info.Uses[name]) {
		return false
	}
	// Named integer types can implement fmt.Formatter.
	typ, ok := info.TypeOf(call.Args[0]).(*types.Basic)
	switch {
	case !ok:
		return false
	case typ.Info()&types.IsInteger == 0:
		return false
	case typ.Info()&types.IsUntyped != 0:
		return false
	default:
		return true
	}
}

// Require a literal format so replay needs no new declaration.
func isRuneFormatting(c *syntaxContext, target *ast.CallExpr) bool {
	if !packageFunction(c.targetBindings(), target.Fun, "fmt", "Sprintf") {
		return false
	}
	format, ok := target.Args[0].(*ast.BasicLit)
	return ok && sameStringValue(format.Value, `"%c"`)
}
