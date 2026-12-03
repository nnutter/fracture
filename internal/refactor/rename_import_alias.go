package refactor

import (
	"go/ast"
	"strconv"
)

func renamedImportAliases(c *syntaxContext, _ []alignedToken) []sourceRewrite {
	var rewrites []sourceRewrite
	for _, base := range c.file.Imports {
		if base.Name == nil {
			if rewrite, ok := explicitImportName(c, base); ok {
				rewrites = append(rewrites, rewrite)
			}
			continue
		}
		if !isOrdinaryQualifier(base.Name.Name) {
			continue
		}
		if rewrite, ok := renameImportAlias(c, base); ok {
			rewrites = append(rewrites, rewrite)
		}
	}
	return rewrites
}

func explicitImportName(c *syntaxContext, base *ast.ImportSpec) (sourceRewrite, bool) {
	path, err := strconv.Unquote(base.Path.Value)
	if err != nil {
		return sourceRewrite{}, false
	}
	target, name := namedImport(c, path)
	switch {
	case target == nil:
		return sourceRewrite{}, false
	case target.Name == nil:
		return sourceRewrite{}, false
	}
	binding := importBinding(c.localBindings(), base)
	switch {
	case binding == nil:
		return sourceRewrite{}, false
	case binding.Name() != name:
		return sourceRewrite{}, false
	}
	offset := c.offset(base.Path.Pos())
	edit := sourceEdit{offset, offset, name + " "}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, c.afterFile.Package), "rename-import", "rename import"}
	return sourceRewrite{edits: []sourceEdit{edit}, finding: finding}, true
}

func renameImportAlias(c *syntaxContext, base *ast.ImportSpec) (sourceRewrite, bool) {
	path, err := strconv.Unquote(base.Path.Value)
	if err != nil {
		return sourceRewrite{}, false
	}
	target, name := namedImport(c, path)
	switch {
	case target == nil:
		return sourceRewrite{}, false
	case name == base.Name.Name:
		return sourceRewrite{}, false
	}
	if c.baseDeclares != nil && c.baseDeclares(c.file.Name.Name, name) {
		return sourceRewrite{}, false
	}
	oldBinding := importBinding(c.localBindings(), base)
	newBinding := importBinding(c.targetBindings(), target)
	uses, ok := bindingRenameEdits(c, oldBinding, newBinding)
	if !ok || renameWouldCapture(c.localBindings(), oldBinding, name) {
		return sourceRewrite{}, false
	}
	edit, ok := importAliasEdit(c, base, target)
	if !ok {
		return sourceRewrite{}, false
	}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, target.Pos()), "rename-import-alias", "rename import alias"}
	return sourceRewrite{edits: append(uses, edit), finding: finding}, true
}

func importAliasEdit(c *syntaxContext, base, target *ast.ImportSpec) (sourceEdit, bool) {
	if target.Name == nil {
		return deletePlainSpan(c, base.Name.Pos(), base.Path.Pos())
	}
	return renameIdentifier(c, base.Name, target.Name.Name), true
}
