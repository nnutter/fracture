package refactor

import (
	"go/ast"
	"go/types"
	"strconv"
)

// ReplayPackageImport updates the import path and its bound qualifiers after
// relocating a package. The original selectors and their operands stay intact.
func ReplayPackageImport(change FileChange, from, to string, relocated PackageFile) ([]byte, bool) {
	c := relocationContext(change, to, []PackageFile{relocated})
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
		uses, ok := bindingRenameEdits(c, oldName, newName)
		if !ok || renameWouldCapture(c.localBindings(), oldName, newName.Name()) {
			return nil, false
		}
		edits = append(edits, uses...)
	}
	return applySourceEdits(c.before, edits), true
}

func relocationContext(change FileChange, path string, sources []PackageFile) *syntaxContext {
	load := func(importPath string) []PackageFile {
		if importPath == path {
			return sources
		}
		if change.BaseImport == nil {
			return nil
		}
		return change.BaseImport(importPath)
	}
	return new(syntaxContext{path: change.Path, before: change.Before, after: change.After, baseImport: load})
}

func boundImport(bindings *localBindings, file *ast.File, path string) (*ast.ImportSpec, *types.PkgName) {
	for _, spec := range file.Imports {
		if importHasPath(spec, path) {
			return spec, bindings.info.PkgNameOf(spec)
		}
	}
	return nil, nil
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
