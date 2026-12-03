package refactor

import (
	"go/ast"
	"go/token"
	"go/types"
)

func minMaxAssignment(c *syntaxContext, initial *ast.AssignStmt, guard *ast.IfStmt, target *ast.AssignStmt) (sourceRewrite, bool) {
	if target == nil || !c.sameNode(initial.Lhs[0], target.Lhs[0]) {
		return sourceRewrite{}, false
	}
	call := binaryCall(target.Rhs[0])
	update := conditionalAssignment(guard)
	comparison, ok := ast.Unparen(guard.Cond).(*ast.BinaryExpr)
	switch {
	case call == nil:
		return sourceRewrite{}, false
	case !c.usesGoVersion("go1.21"):
		return sourceRewrite{}, false
	case update == nil:
		return sourceRewrite{}, false
	case !ok:
		return sourceRewrite{}, false
	}
	name, ok := call.Fun.(*ast.Ident)
	if !ok || !c.isPredeclared(name.Name, c.targetBindings().info.Uses[name]) {
		return sourceRewrite{}, false
	}
	first, second := initial.Rhs[0], update.Rhs[0]
	if !minMaxOperands(c, initial, update, comparison, name.Name) {
		return sourceRewrite{}, false
	}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, target.Pos()), "analyzer-minmax", "Replace if/else with " + name.Name}
	return replaceAroundSpans(c, first.Pos(), guard.End(), call, []retainedSpan{retainNodes(first, call.Args[0]), retainNodes(second, call.Args[1])}, finding)
}

func minMaxOperands(c *syntaxContext, initial, update *ast.AssignStmt, comparison *ast.BinaryExpr, name string) bool {
	base := c.localBindings()
	result := assignedLocal(base, initial, update)
	first, second := initial.Rhs[0], update.Rhs[0]
	switch {
	case result == nil:
		return false
	case !c.resolvesToPredeclared(name, initial.Pos()):
		return false
	case referencesObject(base, second, result):
		// The update's operand moves above the local declaration.
		return false
	}
	return matchesMinMax(&base.info, comparison, first, second, name)
}

func matchesMinMax(info *types.Info, comparison *ast.BinaryExpr, first, second ast.Expr, name string) bool {
	typ, ok := types.Unalias(info.TypeOf(first)).(*types.Basic)
	switch {
	case !ok:
		return false
	case typ.Info()&(types.IsInteger|types.IsString) == 0:
		return false
	}
	if !sameStableValue(info, comparison.X, first) || !sameStableValue(info, comparison.Y, second) {
		return false
	}
	switch name {
	case "max":
		return comparison.Op == token.LSS
	case "min":
		return comparison.Op == token.GTR
	default:
		return false
	}
}

// sameStableValue recognizes constant values and reads of the same variable.
func sameStableValue(info *types.Info, a, b ast.Expr) bool {
	a, b = ast.Unparen(a), ast.Unparen(b)
	if x, ok := a.(*ast.Ident); ok {
		if y, ok := b.(*ast.Ident); ok {
			return sameIdentifierBinding(info, x, y)
		}
	}
	x, y := info.Types[a].Value, info.Types[b].Value
	switch {
	case x == nil:
		return false
	case y == nil:
		return false
	case x.Kind() != y.Kind():
		return false
	}
	return x.ExactString() == y.ExactString()
}
