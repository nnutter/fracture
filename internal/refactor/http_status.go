package refactor

import (
	"fmt"
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"strings"
)

func useHTTPStatus(c *syntaxContext, before, after ast.Expr) (sourceRewrite, bool) {
	base, baseOK := before.(*ast.CallExpr)
	target, targetOK := after.(*ast.CallExpr)
	switch {
	case !baseOK:
		return sourceRewrite{}, false
	case !targetOK:
		return sourceRewrite{}, false
	case !samePackageQualifier(c, base.Fun, target.Fun):
		return sourceRewrite{}, false
	}
	method, ok := base.Fun.(*ast.SelectorExpr)
	if !ok {
		return sourceRewrite{}, false
	}
	position := httpStatusArgument(method.Sel.Name)
	switch {
	case position < 0:
		return sourceRewrite{}, false
	case !fixedArity(base, position+1):
		return sourceRewrite{}, false
	case !fixedArity(target, position+1):
		return sourceRewrite{}, false
	case !packageFunction(c.localBindings(), base.Fun, "net/http", method.Sel.Name):
		return sourceRewrite{}, false
	case !packageFunction(c.targetBindings(), target.Fun, "net/http", method.Sel.Name):
		return sourceRewrite{}, false
	}
	return replaceStatusArgument(c, base.Args[position], target.Args[position])
}

func httpStatusArgument(name string) int {
	switch name {
	case "Redirect":
		return 3
	case "Error":
		return 2
	case "RedirectHandler":
		return 1
	case "StatusText":
		return 0
	default:
		return -1
	}
}

func replaceStatusArgument(c *syntaxContext, base, target ast.Expr) (sourceRewrite, bool) {
	number, numberOK := base.(*ast.BasicLit)
	status, statusOK := target.(*ast.SelectorExpr)
	switch {
	case !numberOK:
		return sourceRewrite{}, false
	case number.Kind != token.INT:
		return sourceRewrite{}, false
	case !statusOK:
		return sourceRewrite{}, false
	case !strings.HasPrefix(status.Sel.Name, "Status"):
		return sourceRewrite{}, false
	}
	if !matchesStatusConstant(c.targetBindings(), status, number) {
		return sourceRewrite{}, false
	}
	qualifier, ok := status.X.(*ast.Ident)
	if !ok {
		return sourceRewrite{}, false
	}
	pkg, _ := qualifierInBase(c, qualifier.Name, base.Pos())
	if !importsPackage(pkg, "net/http") {
		return sourceRewrite{}, false
	}
	edit, ok := replaceSyntax(c, number, status)
	description := fmt.Sprintf("Use http.%s instead of %s", status.Sel.Name, number.Value)
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, target.Pos()), "analyzer-st1013", description}
	return sourceRewrite{edits: []sourceEdit{edit}, finding: finding}, ok
}

func importsPackage(object types.Object, path string) bool {
	pkg, ok := object.(*types.PkgName)
	if !ok {
		return false
	}
	return pkg.Imported().Path() == path
}

func matchesStatusConstant(bindings *localBindings, status *ast.SelectorExpr, number *ast.BasicLit) bool {
	object, ok := bindings.info.Uses[status.Sel].(*types.Const)
	switch {
	case !ok:
		return false
	case object.Pkg() == nil:
		return false
	case object.Pkg().Path() != "net/http":
		return false
	}
	return constant.Compare(constant.MakeFromLiteral(number.Value, token.INT, 0), token.EQL, object.Val())
}
