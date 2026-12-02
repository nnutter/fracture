package refactor

import (
	"go/ast"
	"go/token"
	"go/types"
)

func mapCopyLoops(c *syntaxContext, aligned []alignedToken) []sourceRewrite {
	var rewrites []sourceRewrite
	for before, after := range alignedNodes[ast.Stmt](c, aligned) {
		loop, ok := before.(*ast.RangeStmt)
		if !ok {
			continue
		}
		stmt, ok := after.(*ast.ExprStmt)
		if !ok {
			continue
		}
		if rewrite, ok := mapCopyLoop(c, loop, stmt); ok {
			rewrites = append(rewrites, rewrite)
		}
	}
	return rewrites
}

func mapCopyLoop(c *syntaxContext, loop *ast.RangeStmt, stmt *ast.ExprStmt) (sourceRewrite, bool) {
	target := binaryCall(stmt.X)
	switch {
	case target == nil:
		return sourceRewrite{}, false
	case !c.usesGoVersion("go1.21"):
		return sourceRewrite{}, false
	case !packageFunction(c.targetBindings(), target.Fun, "maps", "Copy"):
		return sourceRewrite{}, false
	}
	destination, source := mapCopyOperands(c.localBindings(), loop)
	switch {
	case destination == nil:
		return sourceRewrite{}, false
	case source == nil:
		return sourceRewrite{}, false
	}
	return replayMapCopy(c, loop, target, destination, source)
}

func mapCopyOperands(bindings *localBindings, loop *ast.RangeStmt) (*ast.Ident, *ast.Ident) {
	index, value := rangeAssignment(loop)
	switch {
	case index == nil:
		return nil, nil
	case value == nil:
		return nil, nil
	}
	source, ok := loop.X.(*ast.Ident)
	destination, matched := index.X.(*ast.Ident)
	switch {
	case !ok:
		return nil, nil
	case !matched:
		return nil, nil
	case !matchesMapCopyBindings(bindings, loop, index, value, destination):
		return nil, nil
	case !mapCopyCompatible(bindings, destination, source):
		return nil, nil
	}
	return destination, source
}

func rangeAssignment(loop *ast.RangeStmt) (*ast.IndexExpr, ast.Expr) {
	switch {
	case loop.Tok != token.DEFINE:
		return nil, nil
	case len(loop.Body.List) != 1:
		return nil, nil
	}
	assign, ok := loop.Body.List[0].(*ast.AssignStmt)
	switch {
	case !ok:
		return nil, nil
	case assign.Tok != token.ASSIGN:
		return nil, nil
	case len(assign.Lhs) != 1:
		return nil, nil
	case len(assign.Rhs) != 1:
		return nil, nil
	}
	index, _ := assign.Lhs[0].(*ast.IndexExpr)
	return index, assign.Rhs[0]
}

func matchesMapCopyBindings(bindings *localBindings, loop *ast.RangeStmt, index *ast.IndexExpr, value ast.Expr, destination *ast.Ident) bool {
	keyID, keyOK := loop.Key.(*ast.Ident)
	valueID, valueOK := loop.Value.(*ast.Ident)
	switch {
	case !keyOK:
		return false
	case !valueOK:
		return false
	}
	key, element := bindings.info.Defs[keyID], bindings.info.Defs[valueID]
	target := bindings.info.Uses[destination]
	switch {
	case key == nil:
		return false
	case element == nil:
		return false
	case target == element:
		return false
	case target == key:
		return false
	}
	return identifierUses(bindings, index.Index, key) && identifierUses(bindings, value, element)
}

func mapCopyCompatible(bindings *localBindings, destination, source ast.Expr) bool {
	dst, src := mapType(bindings, destination), mapType(bindings, source)
	switch {
	case dst == nil:
		return false
	case src == nil:
		return false
	}
	return types.Identical(dst.Key(), src.Key()) && types.Identical(dst.Elem(), src.Elem())
}

func replayMapCopy(c *syntaxContext, loop *ast.RangeStmt, target *ast.CallExpr, destination, source *ast.Ident) (sourceRewrite, bool) {
	start, end := c.offset(loop.Pos()), c.offset(loop.End())
	prefix := c.after[c.afterOffset(target.Pos()):c.afterOffset(target.Args[0].Pos())]
	separator := c.after[c.afterOffset(target.Args[0].End()):c.afterOffset(target.Args[1].Pos())]
	suffix := c.after[c.afterOffset(target.Args[1].End()):c.afterOffset(target.End())]
	if hasComment(c.before[start:end]) || hasComment(prefix) || hasComment(separator) || hasComment(suffix) {
		return sourceRewrite{}, false
	}
	replacement := string(prefix) + destination.Name + string(separator) + source.Name + string(suffix)
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, target.Pos()), "mapsloop", "analyzer mapsloop"}
	return withRequiredImport(c, sourceRewrite{edits: []sourceEdit{{start, end, replacement}}, finding: finding}, "maps", target, loop.Pos())
}
