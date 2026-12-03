package refactor

import (
	"go/ast"
	"go/types"
	"strconv"
)

func qualifiedDotImports(c *syntaxContext, _ []alignedToken) []sourceRewrite {
	var rewrites []sourceRewrite
	for _, spec := range c.file.Imports {
		if spec.Name == nil || !identNamed(spec.Name, ".") {
			continue
		}
		if rewrite, ok := qualifyDotImport(c, spec); ok {
			rewrites = append(rewrites, rewrite)
		}
	}
	return rewrites
}

func qualifyDotImport(c *syntaxContext, base *ast.ImportSpec) (sourceRewrite, bool) {
	path, err := strconv.Unquote(base.Path.Value)
	if err != nil {
		return sourceRewrite{}, false
	}
	target, qualifier := namedImport(c, path)
	if target == nil {
		return sourceRewrite{}, false
	}
	if c.baseDeclares != nil && c.baseDeclares(c.file.Name.Name, qualifier) {
		return sourceRewrite{}, false
	}
	edits, ok := qualifyImportedNames(c, path, qualifier)
	if !ok {
		return sourceRewrite{}, false
	}
	edit, ok := replaceGap(c, c.offset(base.Pos()), c.offset(base.Path.Pos()), c.afterOffset(target.Pos()), c.afterOffset(target.Path.Pos()))
	if !ok {
		return sourceRewrite{}, false
	}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, target.Pos()), "eliminate-dot-import", "eliminate dot import"}
	return sourceRewrite{edits: append(edits, edit), finding: finding}, true
}

func namedImport(c *syntaxContext, path string) (*ast.ImportSpec, string) {
	for _, spec := range c.afterFile.Imports {
		actual, err := strconv.Unquote(spec.Path.Value)
		switch {
		case err != nil:
			continue
		case actual != path:
			continue
		}
		object := importBinding(c.targetBindings(), spec)
		if object != nil && isOrdinaryQualifier(object.Name()) {
			return spec, object.Name()
		}
	}
	return nil, ""
}

func importBinding(bindings *localBindings, spec *ast.ImportSpec) types.Object {
	if spec.Name == nil {
		return bindings.info.Implicits[spec]
	}
	return bindings.info.Defs[spec.Name]
}

func isOrdinaryQualifier(name string) bool {
	switch name {
	case ".", "_":
		return false
	default:
		return true
	}
}

func qualifyImportedNames(c *syntaxContext, path, qualifier string) ([]sourceEdit, bool) {
	var edits []sourceEdit
	for id, object := range c.localBindings().info.Uses {
		if !isPackageMember(object, path) {
			continue
		}
		existing, ok := qualifierInBase(c, qualifier, id.Pos())
		if !ok {
			return nil, false
		}
		if existing != nil {
			return nil, false
		}
		offset := c.offset(id.Pos())
		edits = append(edits, sourceEdit{offset, offset, qualifier + "."})
	}
	return edits, len(edits) != 0
}

func isPackageMember(object types.Object, path string) bool {
	pkg := object.Pkg()
	switch {
	case pkg == nil:
		return false
	case pkg.Path() != path:
		return false
	}
	return object.Parent() == pkg.Scope()
}
