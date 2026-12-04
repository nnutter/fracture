package refactor

import (
	"bytes"
	"go/ast"
)

func renamedFunctions(c *syntaxContext, aligned []alignedToken) []sourceRewrite {
	var rewrites []sourceRewrite
	for before, after := range alignedNodes[*ast.FuncDecl](c, aligned) {
		if rewrite, ok := renameFunction(c, before, after); ok {
			rewrites = append(rewrites, rewrite)
		}
	}
	return rewrites
}

func renameFunction(c *syntaxContext, before, after *ast.FuncDecl) (sourceRewrite, bool) {
	from, to := before.Name, after.Name
	switch {
	case from.Name == to.Name:
		return sourceRewrite{}, false
	case !privateFunction(c, before):
		return sourceRewrite{}, false
	case !privateFunction(c, after):
		return sourceRewrite{}, false
	case !sameFunctionSignature(c, before, after):
		return sourceRewrite{}, false
	}
	if !packageRenameAvailable(c, from.Name, to.Name) {
		return sourceRewrite{}, false
	}
	return replayFunctionRename(c, before, after)
}

func sameFunctionSignature(c *syntaxContext, before, after *ast.FuncDecl) bool {
	switch {
	case before.Body == nil:
		return false
	case after.Body == nil:
		return false
	}
	left := c.before[c.offset(before.Name.End()):c.offset(before.Body.Pos())]
	right := c.after[c.afterOffset(after.Name.End()):c.afterOffset(after.Body.Pos())]
	return bytes.Equal(left, right)
}

func replayFunctionRename(c *syntaxContext, before, after *ast.FuncDecl) (sourceRewrite, bool) {
	from, to := before.Name, after.Name
	bindings := c.localBindings()
	oldObject := bindings.info.Defs[from]
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, to.Pos()), "rename-function", "rename function"}
	rewrite := sourceRewrite{finding: finding}
	switch {
	case !addDeclarationRename(c, from, to, &rewrite):
		return sourceRewrite{}, false
	case rewrite.onlyDeclaration() && !c.sameNode(before.Body, after.Body):
		return sourceRewrite{}, false
	case renameWouldCapture(bindings, oldObject, to.Name):
		return sourceRewrite{}, false
	}
	return rewrite, true
}
