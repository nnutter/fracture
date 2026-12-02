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
	name, ok := before.Type.(*ast.Ident)
	if !ok {
		return sourceRewrite{}, false
	}
	target, ok := after.Type.(*ast.Ident)
	if !ok {
		return sourceRewrite{}, false
	}
	if name.Name != target.Name {
		return sourceRewrite{}, false
	}
	if len(before.Elts) != len(after.Elts) {
		return sourceRewrite{}, false
	}
	edits := literalKeyEdits(c, before, after)
	if len(edits) == 0 {
		return sourceRewrite{}, false
	}
	description := "Add keys to the " + target.Name + " literal"
	line := posLine(c.afterPositions, after.Pos())
	return sourceRewrite{edits, syntaxRewrite{c.path, line, "inlay-composite-keys", description}}, true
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
