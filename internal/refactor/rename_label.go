package refactor

import (
	"go/ast"
	"go/types"
)

type labelSite struct {
	id      *ast.Ident
	binding *types.Label
}

func labelSites(file *ast.File, bindingsForFile func() *localBindings) (map[int]labelSite, map[*types.Label]int) {
	sites := make(map[int]labelSite)
	counts := make(map[*types.Label]int)
	for node := range ast.Preorder(file) {
		switch stmt := node.(type) {
		case *ast.BranchStmt:
			if stmt.Label == nil {
				continue
			}
			bindings := bindingsForFile()
			binding, ok := bindings.info.Uses[stmt.Label].(*types.Label)
			if ok {
				sites[bindings.fset.PositionFor(stmt.TokPos, false).Offset] = labelSite{stmt.Label, binding}
				counts[binding]++
			}
		case *ast.LabeledStmt:
			bindings := bindingsForFile()
			binding, ok := bindings.info.Defs[stmt.Label].(*types.Label)
			if ok {
				sites[bindings.fset.PositionFor(stmt.Colon, false).Offset] = labelSite{stmt.Label, binding}
				counts[binding]++
			}
		}
	}
	return sites, counts
}

type labelPair struct {
	before, after *types.Label
}

func labelRenames(c *syntaxContext, aligned []alignedToken) []sourceRewrite {
	before, beforeCounts := labelSites(c.file, c.localBindings)
	if len(before) == 0 {
		return nil
	}
	after, afterCounts := labelSites(c.afterFile, c.targetBindings)
	pairs := make(map[labelPair][]sourceEdit)
	for _, anchor := range aligned {
		left, right := before[anchor.before], after[anchor.after]
		if !renamedLabelSite(left, right) {
			continue
		}
		pair := labelPair{left.binding, right.binding}
		pairs[pair] = append(pairs[pair], sourceEdit{c.offset(left.id.Pos()), c.offset(left.id.End()), right.id.Name})
	}
	var rewrites []sourceRewrite
	for pair, edits := range pairs {
		if len(edits) != beforeCounts[pair.before] {
			continue
		}
		if len(edits) != afterCounts[pair.after] {
			continue
		}
		line := posLine(c.afterPositions, pair.after.Pos())
		rewrites = append(rewrites, sourceRewrite{edits: edits, finding: syntaxRewrite{c.path, line, "rename-label", "rename label"}})
	}
	return rewrites
}

func renamedLabelSite(before, after labelSite) bool {
	if before.binding == nil {
		return false
	}
	if after.binding == nil {
		return false
	}
	return before.id.Name != after.id.Name
}
