package refactor

import (
	"go/ast"
	"go/types"
	"strconv"
)

// ReplayPackageImport updates the import path and its bound qualifiers after
// relocating a package. The original selectors and their operands stay intact.
func ReplayPackageImport(change FileChange, from, to string, relocated PackageFile) ([]byte, bool) {
	imports := acquireImportCache()
	defer releaseImportCache(imports)
	c := relocationContext(change, to, []PackageFile{relocated}, imports)
	return replayRetargetedImport(c, from, to)
}

func replayRetargetedImport(c *syntaxContext, from, to string) ([]byte, bool) {
	if !c.parse() || !c.parseAfter() {
		return nil, false
	}
	oldSpec, oldName := boundImport(c.localBindings(), c.file, from)
	newSpec, newName := boundImport(c.targetBindings(), c.afterFile, to)
	switch {
	case oldSpec == nil:
		return nil, false
	case importAlias(oldSpec) != importAlias(newSpec):
		return nil, false
	case !canRetargetImport(c, oldName, newName, from, to):
		return nil, false
	}
	edits := []sourceEdit{importPathEdit(c, oldSpec, to)}
	if oldName.Name() != newName.Name() {
		uses, ok := retargetQualifiers(c, oldName, newName)
		if !ok {
			return nil, false
		}
		edits = append(edits, uses...)
	}
	return applySourceEdits(c.before, edits), true
}

func retargetQualifiers(c *syntaxContext, old, updated *types.PkgName) ([]sourceEdit, bool) {
	if c.baseDeclares != nil && c.baseDeclares(c.file.Name.Name, updated.Name()) {
		return nil, false
	}
	if renameWouldCapture(c.localBindings(), old, updated.Name()) {
		return nil, false
	}
	return bindingRenameEdits(c, old, updated)
}

func relocationContext(change FileChange, path string, sources []PackageFile, imports *importCache) *syntaxContext {
	load := func(importPath string) []PackageFile {
		if importPath == path {
			return sources
		}
		if change.BaseImport == nil {
			return nil
		}
		return change.BaseImport(importPath)
	}
	return new(syntaxContext{path: change.Path, before: change.Before, after: change.After, baseImport: load, baseDeclares: change.BaseDeclares, imports: imports})
}

func boundImport(bindings *localBindings, file *ast.File, path string) (*ast.ImportSpec, *types.PkgName) {
	var found *ast.ImportSpec
	for _, spec := range file.Imports {
		if !importHasPath(spec, path) {
			continue
		}
		if found != nil {
			return nil, nil
		}
		found = spec
	}
	if found == nil {
		return nil, nil
	}
	return found, bindings.info.PkgNameOf(found)
}

func importHasPath(spec *ast.ImportSpec, path string) bool {
	actual, err := strconv.Unquote(spec.Path.Value)
	if err != nil {
		return false
	}
	return actual == path
}

func hasImport(file *ast.File, path string) bool {
	for _, spec := range file.Imports {
		if importHasPath(spec, path) {
			return true
		}
	}
	return false
}

func canRetargetImport(c *syntaxContext, old, updated *types.PkgName, from, to string) bool {
	switch {
	case old == nil:
		return false
	case updated == nil:
		return false
	case old.Name() == ".":
		return false
	case hasImport(c.file, to):
		return false
	case hasImport(c.afterFile, from):
		return false
	case !old.Imported().Complete():
		return false
	case !updated.Imported().Complete():
		return false
	}
	return countUses(c.localBindings(), old) == countUses(c.targetBindings(), updated)
}

func importAlias(spec *ast.ImportSpec) string {
	switch {
	case spec == nil:
		return ""
	case spec.Name == nil:
		return ""
	default:
		return spec.Name.Name
	}
}

func importPathEdit(c *syntaxContext, from *ast.ImportSpec, path string) sourceEdit {
	literal := strconv.Quote(path)
	if from.Path.Value[0] == '`' {
		literal = "`" + path + "`"
	}
	return sourceEdit{c.offset(from.Path.Pos()), c.offset(from.Path.End()), literal}
}

// ReplayDeclarationImport follows a moved declaration through paired selectors.
// It can substitute an import if every use of its binding follows the move.
func ReplayDeclarationImport(change FileChange, from, to, name string, destination []PackageFile) ([]byte, bool) {
	imports := acquireImportCache()
	defer releaseImportCache(imports)
	c := relocationContext(change, to, destination, imports)
	if !c.parse() {
		return nil, false
	}
	_, old := boundImport(c.localBindings(), c.file, from)
	if !usableDeclarationImport(old) {
		return nil, false
	}
	base := packageMemberReferences(c.localBindings(), c.file, old, name)
	switch {
	case len(base) == 0:
		return change.Before, true
	case len(base) != countUses(c.localBindings(), old):
		return nil, false
	case !c.parseAfter():
		return nil, false
	}
	_, updated := boundImport(c.targetBindings(), c.afterFile, to)
	if !usableDeclarationImport(updated) {
		return nil, false
	}
	target := packageMemberReferences(c.targetBindings(), c.afterFile, updated, name)
	if !pairedMemberReferences(c, base, target) {
		return nil, false
	}
	return replayRetargetedImport(c, from, to)
}

func usableDeclarationImport(imported *types.PkgName) bool {
	switch {
	case imported == nil:
		return false
	case imported.Name() == ".":
		return false
	default:
		return imported.Imported().Complete()
	}
}

func packageMemberReferences(bindings *localBindings, file *ast.File, imported *types.PkgName, name string) map[*ast.SelectorExpr]bool {
	matches := make(map[*ast.SelectorExpr]bool)
	member := imported.Imported().Scope().Lookup(name)
	if member == nil {
		return matches
	}
	for node := range ast.Preorder(file) {
		sel, ok := node.(*ast.SelectorExpr)
		switch {
		case !ok:
			continue
		case bindings.info.Uses[sel.Sel] != member:
			continue
		case !identifierUses(bindings, sel.X, imported):
			continue
		}
		matches[sel] = true
	}
	return matches
}

func pairedMemberReferences(c *syntaxContext, before, after map[*ast.SelectorExpr]bool) bool {
	if len(before) != len(after) {
		return false
	}
	var count int
	for old, updated := range alignedNodes[*ast.SelectorExpr](c, c.tokenAlignment()) {
		if !before[old] {
			continue
		}
		if after[updated] {
			count++
		}
	}
	return count == len(before)
}
