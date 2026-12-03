package refactor

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
)

// Evaluate the new initializer at the first original evaluation site. Every
// later occurrence must read the same bindings and infer the same type.
func sharedExtractionInputs(c *syntaxContext, slot int, expr ast.Expr, first []types.Object) ([]types.Object, bool) {
	bindings := c.localBindings()
	if !preservesReturnType(bindings, expr) {
		return nil, false
	}
	var inputs []types.Object
	if !stableExtractionInputs(c, expr, &inputs) {
		return nil, false
	}
	if slot == 0 {
		return append([]types.Object{}, inputs...), true
	}
	if first == nil {
		return nil, false
	}
	return first, slices.Equal(first, inputs)
}

func stableExtractionInputs(c *syntaxContext, expr ast.Expr, inputs *[]types.Object) bool {
	bindings := c.localBindings()
	if isConstantExpression(bindings, expr) {
		return true
	}
	switch e := ast.Unparen(expr).(type) {
	case *ast.Ident:
		variable := bindings.variable(e)
		if variable == nil || variableMayChange(bindings, c.file, variable) {
			return false
		}
		if variable.Parent() == variable.Pkg().Scope() {
			return false
		}
		*inputs = append(*inputs, variable)
		return true
	case *ast.BinaryExpr:
		if !isStableExtractionOperator(e.Op) {
			return false
		}
		return stableExtractionInputs(c, e.X, inputs) && stableExtractionInputs(c, e.Y, inputs)
	default:
		return false
	}
}

func isStableExtractionOperator(op token.Token) bool {
	switch op {
	case token.ADD, token.SUB, token.MUL:
		return true
	default:
		return false
	}
}
