package refactor

import (
	"cmp"
	"go/ast"
	"go/types"
)

func simplifyStructConversion(c *syntaxContext, before, after ast.Expr) (sourceRewrite, bool) {
	literal, ok := before.(*ast.CompositeLit)
	target := unaryCall(after)
	switch {
	case !ok:
		return sourceRewrite{}, false
	case target == nil:
		return sourceRewrite{}, false
	case literal.Type == nil:
		return sourceRewrite{}, false
	case !c.targetBindings().info.Types[target.Fun].IsType():
		return sourceRewrite{}, false
	}
	receiver := copiedStruct(c.localBindings(), literal)
	if receiver == nil {
		return sourceRewrite{}, false
	}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, after.Pos()), "analyzer-s1016", "Use type conversion"}
	retained := []retainedSpan{retainNodes(literal.Type, target.Fun), retainNodes(receiver, target.Args[0])}
	return replaceAroundSpans(c, before.Pos(), before.End(), after, retained, finding)
}

func copiedStruct(bindings *localBindings, literal *ast.CompositeLit) *ast.Ident {
	typ := bindings.info.TypeOf(literal)
	if typ == nil {
		return nil
	}
	structure, ok := typ.Underlying().(*types.Struct)
	switch {
	case !ok:
		return nil
	case structure.NumFields() != len(literal.Elts):
		return nil
	}
	var receiver *ast.Ident
	seen := make([]bool, structure.NumFields())
	for index, element := range literal.Elts {
		keyed, keyedOK := element.(*ast.KeyValueExpr)
		if keyedOK {
			element = keyed.Value
		}
		field, ok := ast.Unparen(element).(*ast.SelectorExpr)
		if !ok {
			return nil
		}
		id, ok := field.X.(*ast.Ident)
		if !ok {
			return nil
		}
		receiver = cmp.Or(receiver, id)
		if !sameIdentifierBinding(&bindings.info, receiver, id) {
			return nil
		}
		if !copiedStructField(bindings, structure, field, keyed, index, seen) {
			return nil
		}
	}
	return receiver
}

func copiedStructField(bindings *localBindings, structure *types.Struct, field *ast.SelectorExpr, keyed *ast.KeyValueExpr, index int, seen []bool) bool {
	selection := bindings.info.Selections[field]
	switch {
	case selection == nil:
		return false
	case len(selection.Index()) != 1:
		return false
	case !types.IdenticalIgnoreTags(structure, selection.Recv().Underlying()):
		return false
	}
	sourceIndex := selection.Index()[0]
	if keyed == nil {
		return sourceIndex == index
	}
	key, ok := keyed.Key.(*ast.Ident)
	switch {
	case !ok:
		return false
	case seen[sourceIndex]:
		return false
	case key.Name != structure.Field(sourceIndex).Name():
		return false
	}
	seen[sourceIndex] = true
	return true
}
