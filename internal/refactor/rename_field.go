package refactor

import (
	"go/ast"
	"go/types"
	"slices"
)

func renamedFields(c *syntaxContext, aligned []alignedToken) []sourceRewrite {
	var rewrites []sourceRewrite
	for before, after := range alignedNodes[*ast.StructType](c, aligned) {
		if len(before.Fields.List) != len(after.Fields.List) {
			continue
		}
		for i, field := range before.Fields.List {
			if rewrite, ok := renameField(c, before, after, field, after.Fields.List[i]); ok {
				rewrites = append(rewrites, rewrite)
			}
		}
	}
	return rewrites
}

func renameField(c *syntaxContext, before, after *ast.StructType, old, newField *ast.Field) (sourceRewrite, bool) {
	if !singleNamedFields(old, newField) || !c.sameNode(old.Type, newField.Type) {
		return sourceRewrite{}, false
	}
	from, to := old.Names[0], newField.Names[0]
	switch {
	case from.Name == to.Name:
		return sourceRewrite{}, false
	case isIgnoredVarName(from.Name) || isIgnoredVarName(to.Name):
		return sourceRewrite{}, false
	case hasFieldName(before, to.Name):
		return sourceRewrite{}, false
	case hasFieldName(after, from.Name):
		return sourceRewrite{}, false
	case renameInSibling(c, from.Name, to.Name):
		return sourceRewrite{}, false
	}
	edits, ok := bindingRenameEdits(c, fieldBinding(c.localBindings(), from), fieldBinding(c.targetBindings(), to))
	if !ok {
		return sourceRewrite{}, false
	}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, to.Pos()), "rename-field", "rename field"}
	return sourceRewrite{edits: append(edits, renameIdentifier(c, from, to.Name)), finding: finding}, true
}

func hasFieldName(owner *ast.StructType, name string) bool {
	for _, field := range owner.Fields.List {
		if slices.ContainsFunc(field.Names, func(id *ast.Ident) bool { return id.Name == name }) {
			return true
		}
	}
	return false
}

func fieldBinding(bindings *localBindings, id *ast.Ident) types.Object {
	object, ok := bindings.info.Defs[id].(*types.Var)
	if ok && object.IsField() {
		return object
	}
	return nil
}
