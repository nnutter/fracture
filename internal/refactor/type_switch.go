package refactor

import (
	"go/ast"
	"go/token"
	"go/types"
)

type typeSwitchBinding struct {
	subject  *ast.Ident
	target   *ast.TypeAssertExpr
	variable *types.Var
}

func boundTypeSwitches(c *syntaxContext, aligned []alignedToken) []sourceRewrite {
	var rewrites []sourceRewrite
	for before, after := range alignedNodes[*ast.TypeSwitchStmt](c, aligned) {
		if rewrite, ok := bindTypeSwitch(c, before, after); ok {
			rewrites = append(rewrites, rewrite)
		}
	}
	return rewrites
}

func bindTypeSwitch(c *syntaxContext, before, after *ast.TypeSwitchStmt) (sourceRewrite, bool) {
	binding := typeSwitchSubject(c, before, after)
	switch {
	case binding == nil:
		return sourceRewrite{}, false
	case !sameStatementCount(before.Body, after.Body):
		return sourceRewrite{}, false
	}
	cases, ok := typeSwitchCaseEdits(c, before, after, binding.variable)
	switch {
	case !ok:
		return sourceRewrite{}, false
	case len(cases) == 0:
		return sourceRewrite{}, false
	}
	start := c.offset(binding.subject.Pos())
	bind, ok := replaceGap(c, start, start, c.afterOffset(after.Assign.Pos()), c.afterOffset(binding.target.X.Pos()))
	if !ok {
		return sourceRewrite{}, false
	}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, after.Pos()), "analyzer-s1034", "Simplify type switch"}
	return sourceRewrite{edits: append(cases, bind), finding: finding}, true
}

func typeSwitchSubject(c *syntaxContext, before, after *ast.TypeSwitchStmt) *typeSwitchBinding {
	old, ok := before.Assign.(*ast.ExprStmt)
	assign := scalarAssignment(after.Assign, token.DEFINE)
	switch {
	case !ok:
		return nil
	case assign == nil:
		return nil
	}
	original, originalOK := old.X.(*ast.TypeAssertExpr)
	target, targetOK := assign.Rhs[0].(*ast.TypeAssertExpr)
	switch {
	case !originalOK:
		return nil
	case !targetOK:
		return nil
	}
	subject, subjectOK := original.X.(*ast.Ident)
	name, nameOK := assign.Lhs[0].(*ast.Ident)
	switch {
	case !subjectOK:
		return nil
	case !nameOK:
		return nil
	case name.Name != subject.Name:
		return nil
	}
	bindings := c.localBindings()
	variable := bindings.variable(subject)
	if variable == nil || variableMayChange(bindings, c.file, variable) {
		return nil
	}
	return new(typeSwitchBinding{subject, target, variable})
}

func typeSwitchCaseEdits(c *syntaxContext, before, after *ast.TypeSwitchStmt, variable *types.Var) ([]sourceEdit, bool) {
	var edits []sourceEdit
	for i, stmt := range before.Body.List {
		clause := stmt.(*ast.CaseClause)
		target := after.Body.List[i].(*ast.CaseClause)
		assertions, ok := caseAssertions(c.localBindings(), clause, variable)
		if !ok {
			return nil, false
		}
		if len(assertions) == 0 {
			continue
		}
		bindings := c.targetBindings()
		bound := bindings.info.Implicits[target]
		switch {
		case bound == nil:
			return nil, false
		case countUses(bindings, bound) == 0:
			return nil, false
		}
		for _, assertion := range assertions {
			start, end := c.offset(assertion.X.End()), c.offset(assertion.End())
			if hasComment(c.before[start:end]) {
				return nil, false
			}
			edits = append(edits, sourceEdit{start: start, end: end})
		}
	}
	return edits, true
}

func caseAssertions(bindings *localBindings, clause *ast.CaseClause, variable *types.Var) ([]*ast.TypeAssertExpr, bool) {
	scope := bindings.info.Scopes[clause]
	switch {
	case scope == nil:
		return nil, false
	case scope.Lookup(variable.Name()) != nil:
		return nil, false
	}
	var assertions []*ast.TypeAssertExpr
	var uses int
	for node := range ast.Preorder(clause) {
		switch node := node.(type) {
		case *ast.Ident:
			if bindings.info.Uses[node] == variable {
				uses++
			}
		case *ast.TypeAssertExpr:
			if matchesCaseAssertion(bindings, clause, node, variable) {
				assertions = append(assertions, node)
			}
		}
	}
	return assertions, len(assertions) == uses
}

func matchesCaseAssertion(bindings *localBindings, clause *ast.CaseClause, assertion *ast.TypeAssertExpr, variable *types.Var) bool {
	switch {
	case len(clause.List) != 1:
		return false
	case assertion.Type == nil:
		return false
	case !identifierUses(bindings, ast.Unparen(assertion.X), variable):
		return false
	}
	typ := bindings.info.TypeOf(assertion)
	return typ != nil && types.Identical(typ, bindings.info.TypeOf(clause.List[0]))
}
