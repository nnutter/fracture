package refactor

import (
	"go/ast"
	"go/types"
)

func compositeKeys(c *syntaxContext, aligned []alignedToken) []sourceRewrite {
	var rewrites []sourceRewrite
	for before, after := range alignedNodes[*ast.CompositeLit](c, aligned) {
		if rewrite, ok := keyedLiteral(c, before, after); ok {
			rewrites = append(rewrites, rewrite)
		}
	}
	return rewrites
}

func keyedLiteral(c *syntaxContext, before, after *ast.CompositeLit) (sourceRewrite, bool) {
	kind, description := compositeKeyFinding(c, before.Type, after.Type)
	if kind == "" {
		return sourceRewrite{}, false
	}
	if len(before.Elts) != len(after.Elts) {
		return sourceRewrite{}, false
	}
	edits := literalKeyEdits(c, before, after)
	if len(edits) == 0 {
		return sourceRewrite{}, false
	}
	line := posLine(c.afterPositions, after.Pos())
	return sourceRewrite{edits: edits, finding: syntaxRewrite{c.path, line, kind, description}}, true
}

func compositeKeyFinding(c *syntaxContext, before, after ast.Expr) (Kind, string) {
	switch {
	case before == nil:
		return "", ""
	case after == nil:
		return "", ""
	case !c.sameNode(before, after):
		return "", ""
	}
	switch target := after.(type) {
	case *ast.Ident:
		return "inlay-composite-keys", "Add keys to the " + target.Name + " literal"
	case *ast.SelectorExpr:
		if sameImportedType(c, before, target) {
			return "analyzer-composites", "Add field names to struct literal"
		}
	}
	return "", ""
}

func sameImportedType(c *syntaxContext, before ast.Expr, after *ast.SelectorExpr) bool {
	left, right := c.localBindings().info.TypeOf(before), c.targetBindings().info.TypeOf(after)
	switch {
	case left == nil:
		return false
	case right == nil:
		return false
	}
	// Each snapshot has its own type checker. Compare package paths and names.
	named, ok := types.Unalias(left).(*types.Named)
	switch {
	case !ok:
		return false
	case named.Obj().Pkg() == nil:
		return false
	}
	obj := named.Obj()
	return isNamedType(right, obj.Pkg().Path(), obj.Name())
}

func literalKeyEdits(c *syntaxContext, before, after *ast.CompositeLit) []sourceEdit {
	typ := c.localBindings().info.TypeOf(before)
	if typ == nil {
		return nil
	}
	fields, ok := typ.Underlying().(*types.Struct)
	if !ok {
		return nil
	}
	if fields.NumFields() != len(before.Elts) {
		return nil
	}
	var edits []sourceEdit
	for i, value := range before.Elts {
		edit, ok := literalKeyEdit(c, value, after.Elts[i], fields.Field(i).Name())
		if !ok {
			return nil
		}
		edits = append(edits, edit)
	}
	return edits
}

func literalKeyEdit(c *syntaxContext, before, after ast.Expr, name string) (sourceEdit, bool) {
	if _, keyed := before.(*ast.KeyValueExpr); keyed {
		return sourceEdit{}, false
	}
	pair, ok := after.(*ast.KeyValueExpr)
	if !ok {
		return sourceEdit{}, false
	}
	key, ok := pair.Key.(*ast.Ident)
	if !ok {
		return sourceEdit{}, false
	}
	if key.Name != name {
		return sourceEdit{}, false
	}
	if name == "_" {
		return sourceEdit{}, false
	}
	prefix := c.after[c.afterOffset(key.Pos()):c.afterOffset(pair.Value.Pos())]
	if hasComment(prefix) {
		return sourceEdit{}, false
	}
	at := c.offset(before.Pos())
	return sourceEdit{at, at, string(prefix)}, true
}
