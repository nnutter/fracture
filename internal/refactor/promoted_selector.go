package refactor

import (
	"go/ast"
	"go/types"
	"slices"
	"strconv"
)

func simplifyPromotedSelector(c *syntaxContext, before, after ast.Expr) (sourceRewrite, bool) {
	original, ok := before.(*ast.SelectorExpr)
	if !ok {
		return sourceRewrite{}, false
	}
	target, ok := after.(*ast.SelectorExpr)
	if !ok {
		return sourceRewrite{}, false
	}
	embedded, ok := original.X.(*ast.SelectorExpr)
	if !ok {
		return sourceRewrite{}, false
	}
	if targetReceiver, ok := target.X.(*ast.SelectorExpr); ok {
		if targetReceiver.Sel.Name == embedded.Sel.Name {
			return sourceRewrite{}, false
		}
	}
	if !selectsSamePromotedMember(c.localBindings(), embedded, original) {
		return sourceRewrite{}, false
	}
	edit, ok := replaceGap(c, c.offset(embedded.X.End()), c.offset(original.Sel.Pos()), c.afterOffset(target.X.End()), c.afterOffset(target.Sel.Pos()))
	if !ok {
		return sourceRewrite{}, false
	}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, target.Pos()), "analyzer-qf1008", "Remove embedded field " + strconv.Quote(embedded.Sel.Name) + " from selector"}
	return sourceRewrite{edits: []sourceEdit{edit}, finding: finding}, true
}

func selectsSamePromotedMember(bindings *localBindings, embedded, original *ast.SelectorExpr) bool {
	embedding := bindings.info.Selections[embedded]
	selection := bindings.info.Selections[original]
	switch {
	case embedding == nil:
		return false
	case selection == nil:
		return false
	case selection.Kind() == types.MethodExpr:
		return false
	}
	field, ok := embedding.Obj().(*types.Var)
	switch {
	case !ok:
		return false
	case !field.Embedded():
		return false
	}
	receiver := bindings.info.Types[embedded.X]
	if receiver.Type == nil {
		return false
	}
	member, index, _ := types.LookupFieldOrMethod(receiver.Type, receiver.Addressable(), bindings.pkg, original.Sel.Name)
	return member == selection.Obj() && slices.Equal(index, slices.Concat(embedding.Index(), selection.Index()))
}
