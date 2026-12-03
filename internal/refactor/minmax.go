package refactor

import (
	"go/ast"
	"go/token"
	"go/types"
)

func minMaxAssignments(c *syntaxContext, aligned []alignedToken) []sourceRewrite {
	var rewrites []sourceRewrite
	if !c.usesGoVersion("go1.21") {
		return nil
	}
	for before, after := range alignedBlocks(c, aligned) {
		for i, stmt := range before.List {
			if i+1 == len(before.List) {
				break
			}
			initial := scalarAssignment(stmt, token.DEFINE)
			guard, ok := before.List[i+1].(*ast.IfStmt)
			switch {
			case initial == nil:
				continue
			case !ok:
				continue
			}
			for _, target := range after.List {
				if rewrite, ok := minMaxAssignment(c, initial, guard, scalarAssignment(target, token.DEFINE)); ok {
					rewrites = append(rewrites, rewrite)
					break
				}
			}
		}
	}
	return rewrites
}

func scalarAssignment(stmt ast.Stmt, operator token.Token) *ast.AssignStmt {
	assign, ok := stmt.(*ast.AssignStmt)
	switch {
	case !ok:
		return nil
	case assign.Tok != operator:
		return nil
	case !isScalarAssignment(len(assign.Lhs), len(assign.Rhs)):
		return nil
	}
	return assign
}

func conditionalAssignment(guard *ast.IfStmt) *ast.AssignStmt {
	switch {
	case guard.Init != nil:
		return nil
	case guard.Else != nil:
		return nil
	case len(guard.Body.List) != 1:
		return nil
	}
	return scalarAssignment(guard.Body.List[0], token.ASSIGN)
}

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
	return replaceAroundSpans(c, first.Pos(), guard.End(), call, []syntaxSpan{spanOf(first), spanOf(second)}, []syntaxSpan{spanOf(call.Args[0]), spanOf(call.Args[1])}, finding)
}

func minMaxOperands(c *syntaxContext, initial, update *ast.AssignStmt, comparison *ast.BinaryExpr, name string) bool {
	base := c.localBindings()
	id := initial.Lhs[0].(*ast.Ident)
	result := base.info.Defs[id]
	first, second := initial.Rhs[0], update.Rhs[0]
	switch {
	case result == nil:
		return false
	case !identifierUses(base, update.Lhs[0], result):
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
