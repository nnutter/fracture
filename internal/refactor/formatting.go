package refactor

import (
	"go/ast"
	"go/token"
	"go/types"
	"strconv"
)

func formattingRewrites(c *syntaxContext, aligned []alignedToken) []sourceRewrite {
	targets := alignedExpressions(c, aligned)
	var rewrites []sourceRewrite
	for node := range ast.Preorder(c.file) {
		call, ok := node.(*ast.CallExpr)
		if !ok {
			continue
		}
		span := alignedSpan(aligned, c.offset(call.Pos()), c.offset(call.End()), false)
		if span[0] == span[1] {
			continue
		}
		if rewrite, ok := simplifyFormatting(c, call, targets[span]); ok {
			rewrites = append(rewrites, rewrite)
		}
	}
	return rewrites
}

func simplifyFormatting(c *syntaxContext, call *ast.CallExpr, after ast.Expr) (sourceRewrite, bool) {
	if after == nil {
		return sourceRewrite{}, false
	}
	if call.Ellipsis.IsValid() {
		return sourceRewrite{}, false
	}
	switch len(call.Args) {
	case 1:
		return sprintLiteral(c, call, after)
	case 2:
		return sprintfString(c, call, after)
	default:
		return sourceRewrite{}, false
	}
}

func sprintLiteral(c *syntaxContext, call *ast.CallExpr, after ast.Expr) (sourceRewrite, bool) {
	arg, ok := call.Args[0].(*ast.BasicLit)
	if !ok {
		return sourceRewrite{}, false
	}
	if arg.Kind != token.STRING {
		return sourceRewrite{}, false
	}
	if !packageFunction(c.localBindings(), call.Fun, "fmt", "Sprint") {
		return sourceRewrite{}, false
	}
	if types.Default(c.targetBindings().info.TypeOf(after)) != types.Typ[types.String] {
		return sourceRewrite{}, false
	}
	return unwrapFormatting(c, call, arg, after, "analyzer-s1039", "Replace with string literal")
}

func sprintfString(c *syntaxContext, call *ast.CallExpr, after ast.Expr) (sourceRewrite, bool) {
	format, ok := call.Args[0].(*ast.BasicLit)
	if !ok {
		return sourceRewrite{}, false
	}
	if format.Kind != token.STRING {
		return sourceRewrite{}, false
	}
	unquoted, err := strconv.Unquote(format.Value)
	if err != nil {
		return sourceRewrite{}, false
	}
	if unquoted != "%s" {
		return sourceRewrite{}, false
	}
	arg, ok := call.Args[1].(*ast.Ident)
	if !ok {
		return sourceRewrite{}, false
	}
	bindings := c.localBindings()
	if !packageFunction(bindings, call.Fun, "fmt", "Sprintf") {
		return sourceRewrite{}, false
	}
	if !types.Identical(bindings.info.TypeOf(arg), types.Typ[types.String]) {
		return sourceRewrite{}, false
	}
	return unwrapFormatting(c, call, arg, after, "analyzer-s1025", "Remove unnecessary call to fmt.Sprintf")
}

func unwrapFormatting(c *syntaxContext, call *ast.CallExpr, arg, after ast.Expr, kind Kind, description string) (sourceRewrite, bool) {
	if !c.sameNode(arg, after) {
		return sourceRewrite{}, false
	}
	start, end := c.offset(call.Pos()), c.offset(call.End())
	argStart, argEnd := c.offset(arg.Pos()), c.offset(arg.End())
	if hasComment(c.before[start:argStart]) || hasComment(c.before[argEnd:end]) {
		return sourceRewrite{}, false
	}
	line := posLine(c.afterPositions, after.Pos())
	return sourceRewrite{
		edits:   []sourceEdit{{start: start, end: argStart}, {start: argEnd, end: end}},
		finding: syntaxRewrite{c.path, line, kind, description},
	}, true
}

func packageFunction(bindings *localBindings, expr ast.Expr, path, name string) bool {
	selector, ok := expr.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	id, ok := selector.X.(*ast.Ident)
	if !ok {
		return false
	}
	pkg, ok := bindings.info.Uses[id].(*types.PkgName)
	if !ok {
		return false
	}
	if pkg.Imported().Path() != path {
		return false
	}
	fn, ok := bindings.info.Uses[selector.Sel].(*types.Func)
	if !ok {
		return false
	}
	return fn.Name() == name
}
