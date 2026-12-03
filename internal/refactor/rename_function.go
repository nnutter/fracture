package refactor

import (
	"bytes"
	"go/ast"
	"go/types"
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
	base, target := c.localBindings(), c.targetBindings()
	switch {
	case base.pkg == nil:
		return sourceRewrite{}, false
	case target.pkg == nil:
		return sourceRewrite{}, false
	case types.Universe.Lookup(to.Name) != nil:
		return sourceRewrite{}, false
	case base.pkg.Scope().Lookup(to.Name) != nil:
		return sourceRewrite{}, false
	case target.pkg.Scope().Lookup(from.Name) != nil:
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
	edits, ok := bindingRenameEdits(c, oldObject, c.targetBindings().info.Defs[to])
	switch {
	case !ok:
		return sourceRewrite{}, false
	case len(edits) == 0 && !c.sameNode(before.Body, after.Body):
		return sourceRewrite{}, false
	case renameWouldCapture(bindings, oldObject, to.Name):
		return sourceRewrite{}, false
	}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, to.Pos()), "rename-function", "rename function"}
	return sourceRewrite{edits: append(edits, renameIdentifier(c, from, to.Name)), finding: finding}, true
}
