package refactor

import (
	"bytes"
	"go/ast"
	"go/token"
	"go/types"
	"strconv"
)

// withRequiredImport pairs a leading import declaration with its rewrite.
// Resolve the qualifier in the base at the call site before reusing it.
func withRequiredImport(c *syntaxContext, rewrite sourceRewrite, path string, call *ast.CallExpr, at token.Pos) (sourceRewrite, bool) {
	return withRequiredPackage(c, rewrite, path, call.Fun, at)
}

func withRequiredPackage(c *syntaxContext, rewrite sourceRewrite, path string, expr ast.Expr, at token.Pos) (sourceRewrite, bool) {
	selector, ok := expr.(*ast.SelectorExpr)
	if !ok {
		return sourceRewrite{}, false
	}
	id, ok := selector.X.(*ast.Ident)
	if !ok {
		return sourceRewrite{}, false
	}
	object, ok := qualifierInBase(c, id.Name, at)
	if !ok {
		return sourceRewrite{}, false
	}
	if pkg, ok := object.(*types.PkgName); ok {
		return rewrite, pkg.Imported().Path() == path
	}
	switch {
	case object != nil:
		return sourceRewrite{}, false
	case importsPath(c.file, path):
		return sourceRewrite{}, false
	case c.baseDeclares != nil && c.baseDeclares(c.file.Name.Name, id.Name):
		return sourceRewrite{}, false
	}
	return addLeadingImport(c, rewrite, path)
}

func qualifierInBase(c *syntaxContext, name string, at token.Pos) (types.Object, bool) {
	pkg := c.localBindings().pkg
	if pkg == nil {
		return nil, false
	}
	scope := pkg.Scope().Innermost(at)
	if scope == nil {
		return nil, false
	}
	_, object := scope.LookupParent(name, at)
	return object, true
}

func importsPath(file *ast.File, wanted string) bool {
	for _, spec := range file.Imports {
		path, _ := strconv.Unquote(spec.Path.Value)
		if path == wanted {
			return true
		}
	}
	return false
}

func addLeadingImport(c *syntaxContext, rewrite sourceRewrite, path string) (sourceRewrite, bool) {
	decl := leadingImport(c.afterFile, path)
	if decl == nil {
		return sourceRewrite{}, false
	}
	at := packageLineEnd(c.before, c.offset(c.file.Name.End()))
	start := packageLineEnd(c.after, c.afterOffset(c.afterFile.Name.End()))
	switch {
	case at < 0:
		return sourceRewrite{}, false
	case start < 0:
		return sourceRewrite{}, false
	case start >= c.afterOffset(decl.Pos()):
		return sourceRewrite{}, false
	}
	insertion := c.after[start:c.afterOffset(decl.End())]
	if hasComment(insertion) {
		return sourceRewrite{}, false
	}
	rewrite.requiredImport = new(sourceEdit{at, at, string(insertion)})
	rewrite.finding.line = posLine(c.afterPositions, decl.Pos())
	return rewrite, true
}

func leadingImport(file *ast.File, path string) *ast.GenDecl {
	if len(file.Decls) == 0 {
		return nil
	}
	decl, ok := file.Decls[0].(*ast.GenDecl)
	switch {
	case !ok:
		return nil
	case decl.Tok != token.IMPORT:
		return nil
	case decl.Lparen.IsValid():
		return nil
	case len(decl.Specs) != 1:
		return nil
	}
	spec := decl.Specs[0].(*ast.ImportSpec)
	actual, _ := strconv.Unquote(spec.Path.Value)
	if actual != path {
		return nil
	}
	return decl
}

func packageLineEnd(source []byte, nameEnd int) int {
	line, _, found := bytes.Cut(source[nameEnd:], []byte("\n"))
	if !found {
		return -1
	}
	tail := bytes.TrimSpace(line)
	if len(tail) != 0 && !bytes.HasPrefix(tail, []byte("//")) {
		return -1
	}
	line = bytes.TrimSuffix(line, []byte("\r"))
	return nameEnd + len(line)
}
