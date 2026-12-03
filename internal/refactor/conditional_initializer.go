package refactor

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
)

type shortDeclaration struct {
	stmt      *ast.AssignStmt
	next      token.Pos
	following ast.Stmt
}

func conditionalInitializers(c *syntaxContext, aligned []alignedToken) []sourceRewrite {
	var rewrites []sourceRewrite
	for before, after := range alignedBlocks(c, aligned) {
		targets := shortDeclarations(after)
		for i := range len(before.List) - 1 {
			initial := scalarAssignment(before.List[i], token.DEFINE)
			guard, ok := before.List[i+1].(*ast.IfStmt)
			switch {
			case initial == nil:
				continue
			case !ok:
				continue
			}
			target := targets[initial.Lhs[0].(*ast.Ident).Name]
			if target.stmt == nil {
				continue
			}
			if rewrite, ok := minMaxAssignment(c, initial, guard, target.stmt); ok {
				rewrites = append(rewrites, rewrite)
				continue
			}
			if rewrite, ok := booleanInitializer(c, initial, guard, nextStatementPos(before, i+1), target); ok {
				rewrites = append(rewrites, rewrite)
			}
		}
	}
	return rewrites
}

func shortDeclarations(block *ast.BlockStmt) map[string]shortDeclaration {
	result := make(map[string]shortDeclaration)
	for i, stmt := range block.List {
		if assign := scalarAssignment(stmt, token.DEFINE); assign != nil {
			declaration := shortDeclaration{stmt: assign, next: nextStatementPos(block, i)}
			if i+1 < len(block.List) {
				declaration.following = block.List[i+1]
			}
			result[assign.Lhs[0].(*ast.Ident).Name] = declaration
		}
	}
	return result
}

func nextStatementPos(block *ast.BlockStmt, i int) token.Pos {
	if i+1 < len(block.List) {
		return block.List[i+1].Pos()
	}
	return block.Rbrace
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

func assignedLocal(bindings *localBindings, initial, update *ast.AssignStmt) types.Object {
	result := bindings.info.Defs[initial.Lhs[0].(*ast.Ident)]
	if result == nil {
		return nil
	}
	if !identifierUses(bindings, update.Lhs[0], result) {
		return nil
	}
	return result
}

func booleanInitializer(c *syntaxContext, initial *ast.AssignStmt, guard *ast.IfStmt, next token.Pos, target shortDeclaration) (sourceRewrite, bool) {
	if retainsConditionalAssignment(c.targetBindings(), target) {
		return sourceRewrite{}, false
	}
	update := conditionalAssignment(guard)
	if update == nil {
		return sourceRewrite{}, false
	}
	if !canInitializeWithCondition(c.localBindings(), initial, guard.Cond, update) {
		return sourceRewrite{}, false
	}
	rhs := target.stmt.Rhs[0]
	if !sameBooleanType(c.targetBindings().info.TypeOf(rhs), types.Typ[types.Bool]) {
		return sourceRewrite{}, false
	}
	targetStart := c.afterOffset(rhs.Pos())
	prefix, ok := replaceGap(c, c.offset(initial.Rhs[0].Pos()), c.offset(guard.Cond.Pos()), targetStart, targetStart)
	if !ok {
		return sourceRewrite{}, false
	}
	suffix, ok := replaceGap(c, c.offset(guard.Cond.End()), c.offset(next), c.afterOffset(rhs.End()), c.afterOffset(target.next))
	if !ok {
		return sourceRewrite{}, false
	}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, target.stmt.Pos()), "analyzer-qf1007", "Merge conditional assignment into variable declaration"}
	return sourceRewrite{edits: []sourceEdit{prefix, suffix}, finding: finding}, true
}

func retainsConditionalAssignment(bindings *localBindings, target shortDeclaration) bool {
	guard, ok := target.following.(*ast.IfStmt)
	if !ok {
		return false
	}
	update := conditionalAssignment(guard)
	if update == nil {
		return false
	}
	return assignedLocal(bindings, target.stmt, update) != nil
}

func canInitializeWithCondition(bindings *localBindings, initial *ast.AssignStmt, condition ast.Expr, update *ast.AssignStmt) bool {
	result := assignedLocal(bindings, initial, update)
	if result == nil {
		return false
	}
	if !boolConstant(&bindings.info, initial.Rhs[0], false) || !boolConstant(&bindings.info, update.Rhs[0], true) {
		return false
	}
	if referencesObject(bindings, condition, result) {
		return false
	}
	return sameBooleanType(bindings.info.TypeOf(condition), result.Type())
}

func boolConstant(info *types.Info, expr ast.Expr, want bool) bool {
	value := info.Types[expr].Value
	switch {
	case value == nil:
		return false
	case value.Kind() != constant.Bool:
		return false
	}
	return constant.BoolVal(value) == want
}

func sameBooleanType(condition, result types.Type) bool {
	return types.Identical(types.Default(condition), result)
}
