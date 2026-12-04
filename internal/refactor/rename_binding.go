package refactor

import (
	"go/ast"
	"go/types"
)

// bindingRenameEdits replays the original occurrences of one binding. The
// target binding must account for the same number of references.
func bindingRenameEdits(c *syntaxContext, before, after types.Object) ([]sourceEdit, bool) {
	switch {
	case before == nil:
		return nil, false
	case after == nil:
		return nil, false
	case before.Name() == after.Name():
		return nil, false
	}
	var edits []sourceEdit
	for id, object := range c.localBindings().info.Uses {
		if object == before {
			edits = append(edits, renameIdentifier(c, id, after.Name()))
		}
	}
	return edits, len(edits) == countUses(c.targetBindings(), after)
}

func declaredRenameEdits(c *syntaxContext, from, to *ast.Ident) ([]sourceEdit, bool) {
	edits, ok := bindingRenameEdits(c, c.localBindings().info.Defs[from], c.targetBindings().info.Defs[to])
	if !ok {
		return nil, false
	}
	return append(edits, renameIdentifier(c, from, to.Name)), true
}

// addDeclarationRename verifies references file by file before recording any
// replacement. Positions from the package file set retain their file offsets.
func addDeclarationRename(c *syntaxContext, from, to *ast.Ident, rewrite *sourceRewrite) bool {
	base, target := c.localBindings(), c.targetBindings()
	oldObject, newObject := base.info.Defs[from], target.info.Defs[to]
	switch {
	case oldObject == nil:
		return false
	case newObject == nil:
		return false
	case from.Name == to.Name:
		return false
	}
	before := bindingUsesByFile(base, oldObject)
	after := bindingUsesByFile(target, newObject)
	if len(before) != len(after) {
		return false
	}
	for path, uses := range before {
		if len(uses) != len(after[path]) {
			return false
		}
	}
	for path, uses := range before {
		for _, id := range uses {
			rewrite.addEdits(rewrite.finding.file, path, renameIdentifier(c, id, to.Name))
		}
	}
	rewrite.addEdits(rewrite.finding.file, c.path, renameIdentifier(c, from, to.Name))
	return true
}

func bindingUsesByFile(bindings *localBindings, object types.Object) map[string][]*ast.Ident {
	files := make(map[string][]*ast.Ident)
	for id, use := range bindings.info.Uses {
		if use == object {
			path := bindings.fset.PositionFor(id.Pos(), false).Filename
			files[path] = append(files[path], id)
		}
	}
	return files
}

func renameIdentifier(c *syntaxContext, id *ast.Ident, name string) sourceEdit {
	return sourceEdit{c.offset(id.Pos()), c.offset(id.End()), name}
}

func packageRenameAvailable(c *syntaxContext, from, to string) bool {
	base, target := c.localBindings(), c.targetBindings()
	switch {
	case base.pkg == nil:
		return false
	case target.pkg == nil:
		return false
	case types.Universe.Lookup(to) != nil:
		return false
	case base.pkg.Scope().Lookup(to) != nil:
		return false
	default:
		return target.pkg.Scope().Lookup(from) == nil
	}
}

func renameInSibling(c *syntaxContext, before, after string) bool {
	if c.packageReplay != nil {
		return false
	}
	if c.baseSiblingReference == nil {
		return false
	}
	pkg := c.file.Name.Name
	return c.baseSiblingReference(pkg, before) || c.baseSiblingReference(pkg, after)
}

// A new name must be free at every original reference.
func renameWouldCapture(bindings *localBindings, before types.Object, name string) bool {
	for id, object := range bindings.info.Uses {
		if object != before {
			continue
		}
		scope := bindings.pkg.Scope().Innermost(id.Pos())
		if scope == nil {
			return true
		}
		if _, existing := scope.LookupParent(name, id.Pos()); existing != nil {
			return true
		}
	}
	return false
}
