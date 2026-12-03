package refactor

import (
	"go/ast"
	"go/constant"
	"strings"
)

func simplifyFormattedError(c *syntaxContext, before, after ast.Expr) (sourceRewrite, bool) {
	constructor := unaryCall(before)
	target, ok := after.(*ast.CallExpr)
	switch {
	case constructor == nil:
		return sourceRewrite{}, false
	case !ok:
		return sourceRewrite{}, false
	case !packageFunction(c.localBindings(), constructor.Fun, "errors", "New"):
		return sourceRewrite{}, false
	}
	format := formattedErrorArgs(c.localBindings(), constructor.Args[0])
	switch {
	case format == nil:
		return sourceRewrite{}, false
	case len(target.Args) != len(format.Args):
		return sourceRewrite{}, false
	case target.Ellipsis.IsValid() != format.Ellipsis.IsValid():
		return sourceRewrite{}, false
	case !samePackageQualifier(c, format.Fun, target.Fun):
		return sourceRewrite{}, false
	case !packageFunction(c.targetBindings(), target.Fun, "fmt", "Errorf"):
		return sourceRewrite{}, false
	}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, after.Pos()), "analyzer-s1028", "Use fmt.Errorf"}
	return replaceAroundOperands(c, before, after, format.Args, target.Args, finding)
}

func formattedErrorArgs(bindings *localBindings, expr ast.Expr) *ast.CallExpr {
	call, ok := ast.Unparen(expr).(*ast.CallExpr)
	switch {
	case !ok:
		return nil
	case len(call.Args) == 0:
		return nil
	case !packageFunction(bindings, call.Fun, "fmt", "Sprintf"):
		return nil
	}
	value := bindings.info.Types[call.Args[0]].Value
	switch {
	case value == nil:
		return nil
	case value.Kind() != constant.String:
		return nil
	}
	// Errorf treats a w verb as wrapping. Reject any format that
	// could contain one, including a verb with flags or an index.
	_, directives, _ := strings.Cut(constant.StringVal(value), "%")
	if strings.ContainsRune(directives, 'w') {
		return nil
	}
	return call
}
