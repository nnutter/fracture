package refactor

import (
	"go/ast"
	"go/token"
)

func compositeTypeEdit(c *syntaxContext, change tokenChange) (sourceEdit, syntaxRewrite, bool) {
	if len(change.before) == 0 {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	if len(change.after) != 0 {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	if change.nextAfter.kind != token.LBRACE {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	if !c.parse() {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	first, last := change.before[0], change.before[len(change.before)-1]
	edit := sourceEdit{start: first.offset, end: last.offset + len(last.text)}
	for node := range ast.Preorder(c.file) {
		literal, ok := node.(*ast.CompositeLit)
		if !ok {
			continue
		}
		if elidesElementType(c, literal, edit) {
			finding := syntaxRewrite{c.path, change.nextAfter.line, KindSimplifyCompositeLiteral, "omit redundant composite literal type"}
			return edit, finding, true
		}
	}
	return sourceEdit{}, syntaxRewrite{}, false
}

func elidesElementType(c *syntaxContext, outer *ast.CompositeLit, edit sourceEdit) bool {
	array, ok := outer.Type.(*ast.ArrayType)
	if !ok {
		return false
	}
	for _, value := range outer.Elts {
		if item, ok := value.(*ast.KeyValueExpr); ok {
			value = item.Value
		}
		inner, ok := value.(*ast.CompositeLit)
		if !ok {
			continue
		}
		if isSameElementType(c, inner.Type, array.Elt, edit) {
			return true
		}
	}
	return false
}

func isSameElementType(c *syntaxContext, written, element ast.Expr, edit sourceEdit) bool {
	if written == nil {
		return false
	}
	if c.offset(written.Pos()) != edit.start {
		return false
	}
	if c.offset(written.End()) != edit.end {
		return false
	}
	return hashExprOf(written, nil) == hashExprOf(element, nil)
}
