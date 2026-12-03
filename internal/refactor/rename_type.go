package refactor

import (
	"go/ast"
	"go/types"
)

func renamedTypes(c *syntaxContext, aligned []alignedToken) []sourceRewrite {
	var rewrites []sourceRewrite
	for before, after := range alignedNodes[*ast.TypeSpec](c, aligned) {
		if rewrite, ok := renameType(c, before, after); ok {
			rewrites = append(rewrites, rewrite)
		}
	}
	return rewrites
}

func renameType(c *syntaxContext, before, after *ast.TypeSpec) (sourceRewrite, bool) {
	from, to := before.Name, after.Name
	if !isIndependentTypeRename(c, before, after) {
		return sourceRewrite{}, false
	}
	base := c.localBindings()
	edits, ok := declaredRenameEdits(c, from, to)
	switch {
	case !ok:
		return sourceRewrite{}, false
	case len(edits) == 1 && !c.sameNode(before.Type, after.Type):
		return sourceRewrite{}, false
	case renameWouldCapture(base, base.info.Defs[from], to.Name):
		return sourceRewrite{}, false
	}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, to.Pos()), "rename-type", "rename type"}
	return sourceRewrite{edits: edits, finding: finding}, true
}

func isIndependentTypeRename(c *syntaxContext, before, after *ast.TypeSpec) bool {
	from, to := before.Name, after.Name
	switch {
	case from.Name == to.Name:
		return false
	case ast.IsExported(from.Name):
		return false
	case ast.IsExported(to.Name):
		return false
	case before.Assign.IsValid() != after.Assign.IsValid():
		return false
	case renameInSibling(c, from.Name, to.Name):
		return false
	case !packageRenameAvailable(c, from.Name, to.Name):
		return false
	}
	if !isIndependentPackageType(c.localBindings(), from) {
		return false
	}
	return isIndependentPackageType(c.targetBindings(), to)
}

func isIndependentPackageType(bindings *localBindings, name *ast.Ident) bool {
	object, ok := bindings.info.Defs[name].(*types.TypeName)
	switch {
	case !ok:
		return false
	case object.Parent() != bindings.pkg.Scope():
		return false
	}
	for id, use := range bindings.info.Uses {
		if use != object {
			continue
		}
		if fieldBinding(bindings, id) != nil {
			// The embedded field also has this name, and its uses would
			// need to be replayed as part of the same rename.
			return false
		}
	}
	return true
}
