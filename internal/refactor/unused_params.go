package refactor

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
)

func unusedParameters(c *syntaxContext, _ []alignedToken) []sourceRewrite {
	targets := collectFuncs(c.afterFile)
	var rewrites []sourceRewrite
	for name, fn := range collectFuncs(c.file) {
		after := targets[name]
		if after == nil || !privateFunction(c, fn) {
			continue
		}
		if rewrite, ok := removeUnusedParameter(c, fn, after); ok {
			rewrites = append(rewrites, rewrite)
		}
	}
	return rewrites
}

func removeUnusedParameter(c *syntaxContext, before, after *ast.FuncDecl) (sourceRewrite, bool) {
	base, baseOK := namedParameters(before)
	target, targetOK := namedParameters(after)
	switch {
	case !baseOK:
		return sourceRewrite{}, false
	case !targetOK:
		return sourceRewrite{}, false
	case len(base) != len(target)+1:
		return sourceRewrite{}, false
	}
	index := removedParameter(c, base, target)
	if index < 0 || !unusedParameter(c.localBindings(), base[index].name) {
		return sourceRewrite{}, false
	}
	edit, ok := removeParameterEdit(c, before.Type.Params, base[index])
	if !ok {
		return sourceRewrite{}, false
	}
	edits, ok := removeCallArguments(c, before, len(base), index)
	if !ok {
		return sourceRewrite{}, false
	}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, after.Pos()), "unusedparams", "analyzer unusedparams"}
	return sourceRewrite{edits: append(edits, edit), finding: finding}, true
}

type namedParameter struct {
	name  *ast.Ident
	field *ast.Field
}

func namedParameters(fn *ast.FuncDecl) ([]namedParameter, bool) {
	if fn.Type.TypeParams != nil {
		return nil, false
	}
	var params []namedParameter
	for _, field := range fn.Type.Params.List {
		if _, variadic := field.Type.(*ast.Ellipsis); variadic {
			return nil, false
		}
		if len(field.Names) == 0 {
			return nil, false
		}
		for _, name := range field.Names {
			params = append(params, namedParameter{name, field})
		}
	}
	return params, true
}

func removedParameter(c *syntaxContext, base, target []namedParameter) int {
	removed := -1
	j := 0
	for i, param := range base {
		if j < len(target) && sameParameter(c, param, target[j]) {
			j++
			continue
		}
		if removed >= 0 {
			return -1
		}
		removed = i
	}
	return removed
}

func sameParameter(c *syntaxContext, a, b namedParameter) bool {
	return a.name.Name == b.name.Name && c.sameNode(a.field.Type, b.field.Type)
}

func unusedParameter(bindings *localBindings, name *ast.Ident) bool {
	object := bindings.info.Defs[name]
	if object == nil {
		return false
	}
	return countUses(bindings, object) == 0
}

func removeParameterEdit(c *syntaxContext, fields *ast.FieldList, param namedParameter) (sourceEdit, bool) {
	if len(param.field.Names) > 1 {
		start, end := listItemSpan(param.field.Names, slices.Index(param.field.Names, param.name), 0, 0)
		return deletePlainSpan(c, start, end)
	}
	start, end := listItemSpan(fields.List, slices.Index(fields.List, param.field), fields.Opening, fields.Closing)
	return deletePlainSpan(c, start, end)
}

func removeCallArguments(c *syntaxContext, fn *ast.FuncDecl, arity, index int) ([]sourceEdit, bool) {
	bindings := c.localBindings()
	object := bindings.info.Defs[fn.Name]
	if object == nil {
		return nil, false
	}
	var edits []sourceEdit
	for node := range ast.Preorder(c.file) {
		call, ok := node.(*ast.CallExpr)
		if !ok || !identifierUses(bindings, call.Fun, object) {
			continue
		}
		edit, ok := removeCallArgument(c, call, arity, index)
		if !ok {
			return nil, false
		}
		edits = append(edits, edit)
	}
	return edits, len(edits) == countUses(bindings, object)
}

func removeCallArgument(c *syntaxContext, call *ast.CallExpr, arity, index int) (sourceEdit, bool) {
	if !fixedArity(call, arity) {
		return sourceEdit{}, false
	}
	if !discardableArgument(c.localBindings(), call.Args[index]) {
		return sourceEdit{}, false
	}
	start, end := listItemSpan(call.Args, index, call.Lparen, call.Rparen)
	return deletePlainSpan(c, start, end)
}

func discardableArgument(bindings *localBindings, expr ast.Expr) bool {
	if bindings.info.Types[expr].Value != nil {
		return true
	}
	id, ok := ast.Unparen(expr).(*ast.Ident)
	if !ok {
		return false
	}
	switch bindings.info.Uses[id].(type) {
	case *types.Var, *types.Nil:
		return true
	default:
		return false
	}
}

func listItemSpan[N ast.Node](items []N, index int, open, close token.Pos) (token.Pos, token.Pos) {
	switch {
	case len(items) == 1:
		return open + 1, close
	case index == 0:
		return items[0].Pos(), items[1].Pos()
	default:
		return items[index-1].End(), items[index].End()
	}
}

func deletePlainSpan(c *syntaxContext, from, to token.Pos) (sourceEdit, bool) {
	start, end := c.offset(from), c.offset(to)
	return sourceEdit{start, end, ""}, !hasComment(c.before[start:end])
}
