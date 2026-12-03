package refactor

import (
	"go/ast"
	"go/token"
	"go/types"
)

func newExpressions(c *syntaxContext, _ []alignedToken) []sourceRewrite {
	if !c.usesGoVersion("go1.26") {
		return nil
	}
	targets := collectFuncs(c.afterFile)
	var rewrites []sourceRewrite
	for _, original := range c.file.Decls {
		before, ok := original.(*ast.FuncDecl)
		switch {
		case !ok:
			continue
		case before.Doc != nil:
			continue
		case before.Recv != nil:
			continue
		}
		if rewrite, ok := matchNewExpression(c, before, targets[funcName(before)]); ok {
			rewrites = append(rewrites, rewrite)
		}
	}
	return rewrites
}

func matchNewExpression(c *syntaxContext, before, after *ast.FuncDecl) (sourceRewrite, bool) {
	switch {
	case after == nil:
		return sourceRewrite{}, false
	case after.Doc == nil:
		return sourceRewrite{}, false
	case len(after.Doc.List) != 1:
		return sourceRewrite{}, false
	case after.Doc.List[0].Text != "//go:fix inline":
		return sourceRewrite{}, false
	}
	address, ok := soleReturnValue(before.Body).(*ast.UnaryExpr)
	right := soleReturnValue(after.Body)
	switch {
	case !ok:
		return sourceRewrite{}, false
	case address.Op != token.AND:
		return sourceRewrite{}, false
	case right == nil:
		return sourceRewrite{}, false
	}
	call := unaryCall(right)
	if call == nil {
		return sourceRewrite{}, false
	}
	if !isNewExpression(c, before, after, address, call) {
		return sourceRewrite{}, false
	}
	return replayNewExpression(c, before, after, address, call)
}

func isNewExpression(c *syntaxContext, before, after *ast.FuncDecl, address *ast.UnaryExpr, call *ast.CallExpr) bool {
	if !callsPredeclared(c, c.targetBindings(), call, "new") || !c.resolvesToPredeclared("new", address.Pos()) {
		return false
	}
	id, ok := address.X.(*ast.Ident)
	if !ok || !isSoleParameter(c.localBindings(), before, id) {
		return false
	}
	return c.sameNode(before.Type, after.Type) && c.sameNode(id, call.Args[0])
}

func replayNewExpression(c *syntaxContext, before, after *ast.FuncDecl, address *ast.UnaryExpr, call *ast.CallExpr) (sourceRewrite, bool) {
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, after.Doc.Pos()), "newexpr", "analyzer newexpr"}
	rewrite, ok := replaceAroundOperands(c, address, call, []ast.Expr{address.X}, call.Args, finding)
	if !ok {
		return sourceRewrite{}, false
	}
	at := c.offset(before.Pos())
	directive := c.after[c.afterOffset(after.Doc.Pos()):c.afterOffset(after.Pos())]
	rewrite.edits = append(rewrite.edits, sourceEdit{at, at, string(directive)})
	return rewrite, true
}

func soleReturnValue(body *ast.BlockStmt) ast.Expr {
	switch {
	case body == nil:
		return nil
	case len(body.List) != 1:
		return nil
	}
	ret := finalReturn(body)
	if ret == nil {
		return nil
	}
	return ret.Results[0]
}

func isSoleParameter(bindings *localBindings, fn *ast.FuncDecl, id *ast.Ident) bool {
	object, ok := bindings.info.Defs[fn.Name].(*types.Func)
	if !ok {
		return false
	}
	params := object.Signature().Params()
	if params.Len() != 1 {
		return false
	}
	return bindings.info.Uses[id] == params.At(0)
}
