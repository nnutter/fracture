package refactor

import (
	"go/ast"
	"go/token"
)

func ifChainSwitches(c *syntaxContext, aligned []alignedToken) []sourceRewrite {
	var rewrites []sourceRewrite
	for before, after := range alignedNodes[ast.Stmt](c, aligned) {
		chain, ok := before.(*ast.IfStmt)
		if !ok {
			continue
		}
		target, ok := after.(*ast.SwitchStmt)
		if !ok {
			continue
		}
		if rewrite, ok := ifChainSwitch(c, chain, target); ok {
			rewrites = append(rewrites, rewrite)
		}
	}
	return rewrites
}

func ifChainSwitch(c *syntaxContext, chain *ast.IfStmt, target *ast.SwitchStmt) (sourceRewrite, bool) {
	switch {
	case target.Tag == nil:
		return sourceRewrite{}, false
	case target.Init != nil:
		return sourceRewrite{}, false
	case len(target.Body.List) < 2:
		return sourceRewrite{}, false
	}
	cases := taggedCases{info: &c.localBindings().info, seen: make(map[string]bool)}
	retained := ifSwitchSpans(chain, target, &cases)
	if retained == nil {
		return sourceRewrite{}, false
	}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, target.Pos()), "analyzer-qf1003", "Convert the if/else chain to a tagged switch"}
	rewrite, ok := replaceAroundSpans(c, chain.Pos(), chain.End(), target, retained, finding)
	if !ok {
		return sourceRewrite{}, false
	}
	prefix := c.after[c.afterOffset(target.Pos()):c.afterOffset(target.Tag.Pos())]
	suffix := c.after[c.afterOffset(target.Tag.End()):c.afterOffset(retained[0].after.start)]
	rewrite.edits[0].replacement = string(prefix) + cases.tag.Name + string(suffix)
	return rewrite, true
}

func ifSwitchSpans(chain *ast.IfStmt, target *ast.SwitchStmt, cases *taggedCases) []retainedSpan {
	var retained []retainedSpan
	var rest ast.Stmt = chain
	for _, stmt := range target.Body.List {
		if rest == nil {
			return nil
		}
		clause := stmt.(*ast.CaseClause)
		body, value, ok := ifSwitchBranch(rest, clause, cases)
		if !ok {
			return nil
		}
		if !canMoveCaseBody(body) {
			return nil
		}
		if value != nil {
			retained = append(retained, retainNodes(value, clause.List[0]))
		}
		retained = append(retained, retainedSpan{statementListSpan(body), statementListSpan(clause.Body)})
		rest = nextIfBranch(rest)
	}
	if rest != nil {
		return nil
	}
	return retained
}

func ifSwitchBranch(stmt ast.Stmt, clause *ast.CaseClause, cases *taggedCases) ([]ast.Stmt, ast.Expr, bool) {
	if len(clause.Body) == 0 {
		return nil, nil, false
	}
	switch branch := stmt.(type) {
	case *ast.IfStmt:
		switch {
		case branch.Init != nil:
			return nil, nil, false
		case len(clause.List) != 1:
			return nil, nil, false
		}
		value := cases.add(branch.Cond)
		if value == nil {
			return nil, nil, false
		}
		return branch.Body.List, value, true
	case *ast.BlockStmt:
		return branch.List, nil, len(clause.List) == 0
	default:
		return nil, nil, false
	}
}

func nextIfBranch(stmt ast.Stmt) ast.Stmt {
	if branch, ok := stmt.(*ast.IfStmt); ok {
		return branch.Else
	}
	return nil
}

func canMoveCaseBody(body []ast.Stmt) bool {
	if len(body) == 0 {
		return false
	}
	for _, stmt := range body {
		for node := range ast.Preorder(stmt) {
			branch, ok := node.(*ast.BranchStmt)
			switch {
			case !ok:
			case branch.Tok != token.BREAK:
			case branch.Label != nil:
			default:
				// A new switch could intercept an unlabeled break.
				return false
			}
		}
	}
	return true
}

func statementListSpan(list []ast.Stmt) syntaxSpan {
	return syntaxSpan{list[0].Pos(), list[len(list)-1].End()}
}
