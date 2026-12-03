package refactor

import (
	"go/ast"
	"go/types"
)

func inlineReturnVariables(c *syntaxContext, aligned []alignedToken) []sourceRewrite {
	var rewrites []sourceRewrite
	for before, after := range alignedBlocks(c, aligned) {
		rewrites = append(rewrites, inlineReturnVariable(c, before, after)...)
	}
	return rewrites
}

func inlineReturnVariable(c *syntaxContext, before, after *ast.BlockStmt) []sourceRewrite {
	original, target := finalReturn(before), finalReturn(after)
	switch {
	case original == nil:
		return nil
	case target == nil:
		return nil
	}
	binding := unchangedInlineBinding(c, before, after)
	if binding.name == nil {
		return nil
	}
	left, lok := original.Results[0].(*ast.BinaryExpr)
	right, rok := target.Results[0].(*ast.BinaryExpr)
	switch {
	case !lok:
		return nil
	case !rok:
		return nil
	case left.Op != right.Op:
		return nil
	}
	return inlineVariableOperands(c, binding, left, right)
}

func unchangedInlineBinding(c *syntaxContext, before, after *ast.BlockStmt) extractedBinding {
	switch {
	case len(before.List) < 2:
		return extractedBinding{}
	case len(after.List) < 2:
		return extractedBinding{}
	}
	decl := before.List[len(before.List)-2]
	if !c.sameNode(decl, after.List[len(after.List)-2]) {
		return extractedBinding{}
	}
	binding := extractedDeclaration(decl)
	if binding.value == nil {
		return extractedBinding{}
	}
	return binding
}

func inlineVariableOperands(c *syntaxContext, binding extractedBinding, before, after *ast.BinaryExpr) []sourceRewrite {
	bindings := c.localBindings()
	object := bindings.variable(binding.name)
	var inputs []types.Object
	if object == nil || !stableExtractionInputs(c, binding.value, &inputs) {
		return nil
	}
	// Replacing a variable with an untyped constant can change evaluation.
	if !sameIntegerType(object.Type(), bindings.info.TypeOf(binding.value)) {
		return nil
	}
	var rewrites []sourceRewrite
	for i, use := range []ast.Expr{before.X, before.Y} {
		target := []ast.Expr{after.X, after.Y}[i]
		if !identifierUses(bindings, use, object) || !inlineValueMatches(c, binding.value, use, target, inputs) {
			continue
		}
		if !inlinePrecedenceAllows(binding.value, before, i == 1) {
			continue
		}
		start, end := c.offset(binding.value.Pos()), c.offset(binding.value.End())
		text := c.before[start:end]
		if hasComment(text) {
			continue
		}
		finding := syntaxRewrite{c.path, posLine(c.afterPositions, target.Pos()), KindInlineVariable, "inline variable"}
		rewrites = append(rewrites, sourceRewrite{edits: []sourceEdit{{c.offset(use.Pos()), c.offset(use.End()), string(text)}}, finding: finding})
	}
	return rewrites
}

func inlinePrecedenceAllows(value ast.Expr, parent *ast.BinaryExpr, right bool) bool {
	binary, ok := value.(*ast.BinaryExpr)
	if !ok {
		return true
	}
	inner, outer := binary.Op.Precedence(), parent.Op.Precedence()
	if right {
		return inner > outer
	}
	return inner >= outer
}

func sameIntegerType(variable, value types.Type) bool {
	if !types.Identical(variable, value) {
		return false
	}
	basic, ok := variable.Underlying().(*types.Basic)
	if !ok {
		return false
	}
	return basic.Info()&types.IsInteger != 0
}

func inlineValueMatches(c *syntaxContext, value, use, target ast.Expr, inputs []types.Object) bool {
	if initializerShape(value) != initializerShape(target) {
		return false
	}
	scope := c.localBindings().pkg.Scope().Innermost(use.Pos())
	if scope == nil {
		return false
	}
	for _, input := range inputs {
		_, resolved := scope.LookupParent(input.Name(), use.Pos())
		if resolved != input {
			return false
		}
	}
	return true
}
