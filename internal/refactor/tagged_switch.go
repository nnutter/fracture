package refactor

import (
	"go/ast"
	"go/token"
	"go/types"
)

func taggedSwitches(c *syntaxContext, aligned []alignedToken) []sourceRewrite {
	var rewrites []sourceRewrite
	for before, after := range alignedNodes[*ast.SwitchStmt](c, aligned) {
		if rewrite, ok := tagSwitch(c, before, after); ok {
			rewrites = append(rewrites, rewrite)
		}
	}
	return rewrites
}

func tagSwitch(c *syntaxContext, before, after *ast.SwitchStmt) (sourceRewrite, bool) {
	switch {
	case before.Tag != nil:
		return sourceRewrite{}, false
	case after.Tag == nil:
		return sourceRewrite{}, false
	case (before.Init == nil) != (after.Init == nil):
		return sourceRewrite{}, false
	case len(before.Body.List) != len(after.Body.List):
		return sourceRewrite{}, false
	}
	cases := taggedCases{info: &c.localBindings().info, seen: make(map[string]bool)}
	var edits []sourceEdit
	for i, stmt := range before.Body.List {
		clause := stmt.(*ast.CaseClause)
		target := after.Body.List[i].(*ast.CaseClause)
		if len(clause.List) != len(target.List) {
			return sourceRewrite{}, false
		}
		for _, condition := range clause.List {
			value := cases.add(condition)
			if value == nil {
				return sourceRewrite{}, false
			}
			drop, ok := replaceOperandWrapper(c, c.offset(condition.Pos()), c.offset(condition.End()), []ast.Expr{value}, nil, nil, syntaxRewrite{})
			if !ok {
				return sourceRewrite{}, false
			}
			edits = append(edits, drop.edits...)
		}
	}
	return switchTagRewrite(c, before, after, cases.tag, edits)
}

type taggedCases struct {
	info *types.Info
	tag  *ast.Ident
	seen map[string]bool
}

func (c *taggedCases) add(condition ast.Expr) ast.Expr {
	id, value := taggedEquality(c.info, condition)
	if id == nil {
		return nil
	}
	if c.tag == nil {
		c.tag = id
	}
	if !sameIdentifierBinding(c.info, c.tag, id) {
		return nil
	}
	key := c.info.Types[value].Value.ExactString()
	if c.seen[key] {
		return nil
	}
	c.seen[key] = true
	return value
}

func taggedEquality(info *types.Info, condition ast.Expr) (id *ast.Ident, value ast.Expr) {
	binary, ok := ast.Unparen(condition).(*ast.BinaryExpr)
	switch {
	case !ok:
		return nil, nil
	case binary.Op != token.EQL:
		return nil, nil
	case info.TypeOf(binary) == nil:
		return nil, nil
	}
	if id := variableComparedToConstant(info, binary.X, binary.Y); id != nil {
		return id, binary.Y
	}
	if id := variableComparedToConstant(info, binary.Y, binary.X); id != nil {
		return id, binary.X
	}
	return nil, nil
}

func variableComparedToConstant(info *types.Info, maybeVariable, value ast.Expr) *ast.Ident {
	id, ok := maybeVariable.(*ast.Ident)
	if !ok {
		return nil
	}
	variable, ok := info.Uses[id].(*types.Var)
	if !ok {
		return nil
	}
	basic, ok := variable.Type().Underlying().(*types.Basic)
	switch {
	case !ok:
		return nil
	case basic.Info()&(types.IsInteger|types.IsString) == 0:
		return nil
	case info.Types[value].Value == nil:
		return nil
	}
	return id
}

func switchTagRewrite(c *syntaxContext, before, after *ast.SwitchStmt, tag *ast.Ident, edits []sourceEdit) (sourceRewrite, bool) {
	if tag == nil {
		return sourceRewrite{}, false
	}
	// Insert a tag at the end of the existing header, after any initializer.
	beforeStart, afterStart := endOfSwitchInit(before), endOfSwitchInit(after)
	gap, ok := replaceGap(c, c.offset(beforeStart), c.offset(before.Body.Lbrace), c.afterOffset(afterStart), c.afterOffset(after.Body.Lbrace))
	if !ok {
		return sourceRewrite{}, false
	}
	// If an initializer is present, the header gap already contains its semicolon.
	prefix := c.after[c.afterOffset(afterStart):c.afterOffset(after.Tag.Pos())]
	suffix := c.after[c.afterOffset(after.Tag.End()):c.afterOffset(after.Body.Lbrace)]
	gap.replacement = string(prefix) + tag.Name + string(suffix)
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, after.Pos()), "analyzer-qf1002", "Replace with tagged switch"}
	return sourceRewrite{edits: append(edits, gap), finding: finding}, true
}

func endOfSwitchInit(stmt *ast.SwitchStmt) token.Pos {
	if stmt.Init != nil {
		return stmt.Init.End()
	}
	return stmt.Switch + token.Pos(len("switch"))
}
