package refactor

import (
	"go/ast"
	"go/constant"
	"go/types"
	"strings"
)

func simplifyFormattedBytes(c *syntaxContext, before, after ast.Expr) (sourceRewrite, bool) {
	conversion := unaryCall(before)
	target, ok := after.(*ast.CallExpr)
	switch {
	case conversion == nil:
		return sourceRewrite{}, false
	case !ok:
		return sourceRewrite{}, false
	case !c.usesGoVersion("go1.19"):
		return sourceRewrite{}, false
	case !c.resolvesToPredeclared("nil", before.Pos()):
		return sourceRewrite{}, false
	}
	format := sprintfConversion(c.localBindings(), conversion)
	if format == nil || !isAppendfTarget(c, format, target) {
		return sourceRewrite{}, false
	}
	line := posLine(c.afterPositions, after.Pos())
	finding := syntaxRewrite{c.path, line, "fmtappendf", "analyzer fmtappendf"}
	return replaceAroundOperands(c, before, after, format.Args, target.Args[1:], finding)
}

func sprintfConversion(bindings *localBindings, conversion *ast.CallExpr) *ast.CallExpr {
	typ := bindings.info.Types[conversion.Fun]
	if !typ.IsType() || !types.Identical(typ.Type, types.NewSlice(types.Typ[types.Byte])) {
		return nil
	}
	format, ok := conversion.Args[0].(*ast.CallExpr)
	switch {
	case !ok:
		return nil
	case len(format.Args) == 0:
		return nil
	case !packageFunction(bindings, format.Fun, "fmt", "Sprintf"):
		return nil
	case !hasNonemptyFormat(bindings, format):
		return nil
	}
	return format
}

// Empty output would turn the old non-nil result into a nil slice.
func hasNonemptyFormat(bindings *localBindings, call *ast.CallExpr) bool {
	value := bindings.info.Types[call.Args[0]].Value
	switch {
	case value == nil:
		return false
	case value.Kind() != constant.String:
		return false
	}
	format := constant.StringVal(value)
	if format == "" {
		return false
	}
	if !strings.HasPrefix(format, "%") {
		return true // literal prefix
	}
	switch {
	case format != "%d":
		return false
	case len(call.Args) != 2:
		return false
	}
	typ, ok := bindings.info.TypeOf(call.Args[1]).(*types.Basic)
	if !ok {
		return false
	}
	return typ.Info()&types.IsInteger != 0
}

func isAppendfTarget(c *syntaxContext, format, target *ast.CallExpr) bool {
	switch {
	case len(target.Args) != len(format.Args)+1:
		return false
	case target.Ellipsis.IsValid() != format.Ellipsis.IsValid():
		return false
	case !samePackageQualifier(c, format.Fun, target.Fun):
		return false
	case !packageFunction(c.targetBindings(), target.Fun, "fmt", "Appendf"):
		return false
	}
	id, ok := target.Args[0].(*ast.Ident)
	return ok && c.isPredeclared("nil", c.targetBindings().info.Uses[id])
}
