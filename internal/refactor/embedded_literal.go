package refactor

import (
	"go/ast"
	"go/token"
	"go/types"
)

func embeddedLiteralAssignments(c *syntaxContext, aligned []alignedToken) []sourceRewrite {
	if !c.usesGoVersion("go1.27") {
		return nil
	}
	var rewrites []sourceRewrite
	for before, after := range alignedBlocks(c, aligned) {
		for i, stmt := range before.List {
			if i+1 == len(before.List) {
				break
			}
			decl := shortLiteralDeclaration(stmt)
			if decl == nil {
				continue
			}
			target := alignedLiteralDeclaration(c, aligned, decl.id, after)
			if target == nil {
				continue
			}
			if rewrite, ok := embeddedLiteralAssignment(c, decl, before.List[i+1], target); ok {
				rewrites = append(rewrites, rewrite)
			}
		}
	}
	return rewrites
}

type literalDeclaration struct {
	id  *ast.Ident
	lit *ast.CompositeLit
}

func shortLiteralDeclaration(stmt ast.Stmt) *literalDeclaration {
	assign, ok := stmt.(*ast.AssignStmt)
	if !ok || !singleShortDeclaration(assign) {
		return nil
	}
	id, ok := assign.Lhs[0].(*ast.Ident)
	lit, literal := assign.Rhs[0].(*ast.CompositeLit)
	switch {
	case !ok:
		return nil
	case !literal:
		return nil
	}
	return new(literalDeclaration{id, lit})
}

func alignedLiteralDeclaration(c *syntaxContext, aligned []alignedToken, id *ast.Ident, block *ast.BlockStmt) *literalDeclaration {
	span := alignedSpan(aligned, c.offset(id.Pos()), c.offset(id.End()), false)
	if span[0] == span[1] {
		return nil
	}
	for _, stmt := range block.List {
		target := shortLiteralDeclaration(stmt)
		if target == nil {
			continue
		}
		if alignedSpan(aligned, c.afterOffset(target.id.Pos()), c.afterOffset(target.id.End()), true) == span {
			return target
		}
	}
	return nil
}

func embeddedLiteralAssignment(c *syntaxContext, before *literalDeclaration, next ast.Stmt, after *literalDeclaration) (sourceRewrite, bool) {
	switch {
	case len(before.lit.Elts) != 0:
		return sourceRewrite{}, false
	case len(after.lit.Elts) != 1:
		return sourceRewrite{}, false
	case !c.sameNode(before.lit.Type, after.lit.Type):
		return sourceRewrite{}, false
	}
	field, original := promotedFieldAssignment(c.localBindings(), before.id, next)
	keyed, ok := after.lit.Elts[0].(*ast.KeyValueExpr)
	switch {
	case original == nil:
		return sourceRewrite{}, false
	case !ok:
		return sourceRewrite{}, false
	case !identNamed(keyed.Key, field):
		return sourceRewrite{}, false
	}
	line := posLine(c.afterPositions, after.lit.Pos())
	finding := syntaxRewrite{c.path, line, "embedlit", "analyzer embedlit"}
	return replaceAroundOperandSpan(c, c.offset(before.lit.Pos()), c.offset(next.End()),
		c.afterOffset(after.lit.Pos()), c.afterOffset(after.lit.End()), []ast.Expr{original}, []ast.Expr{keyed.Value}, finding)
}

func promotedFieldAssignment(bindings *localBindings, id *ast.Ident, stmt ast.Stmt) (string, ast.Expr) {
	assign, ok := stmt.(*ast.AssignStmt)
	switch {
	case !ok:
		return "", nil
	case assign.Tok != token.ASSIGN:
		return "", nil
	case len(assign.Lhs) != 1:
		return "", nil
	case len(assign.Rhs) != 1:
		return "", nil
	}
	field, ok := assign.Lhs[0].(*ast.SelectorExpr)
	object := bindings.info.Defs[id]
	switch {
	case !ok:
		return "", nil
	case object == nil:
		return "", nil
	case !identifierUses(bindings, field.X, object):
		return "", nil
	case !promotedThroughValues(bindings.info.Selections[field]):
		return "", nil
	case referencesObject(bindings, assign.Rhs[0], object):
		return "", nil
	}
	return field.Sel.Name, assign.Rhs[0]
}

func promotedThroughValues(selection *types.Selection) bool {
	switch {
	case selection == nil:
		return false
	case selection.Kind() != types.FieldVal:
		return false
	case len(selection.Index()) < 2:
		return false
	}
	typ := selection.Recv()
	for _, index := range selection.Index()[:len(selection.Index())-1] {
		structure, ok := typ.Underlying().(*types.Struct)
		if !ok {
			return false
		}
		typ = structure.Field(index).Type()
	}
	_, pointer := typ.Underlying().(*types.Pointer)
	return !pointer
}

func referencesObject(bindings *localBindings, node ast.Node, object types.Object) bool {
	for child := range ast.Preorder(node) {
		if id, ok := child.(*ast.Ident); ok {
			if bindings.info.Uses[id] == object {
				return true
			}
		}
	}
	return false
}

func identNamed(expr ast.Expr, name string) bool {
	id, ok := expr.(*ast.Ident)
	if !ok {
		return false
	}
	return id.Name == name
}
