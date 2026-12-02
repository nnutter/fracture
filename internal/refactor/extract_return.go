package refactor

import (
	"go/ast"
	"go/token"
)

func constantExtractions(c *syntaxContext, aligned []alignedToken) []sourceRewrite {
	var rewrites []sourceRewrite
	for before, after := range alignedBlocks(c, aligned) {
		if rewrite, ok := extractReturnConstant(c, before, after); ok {
			rewrites = append(rewrites, rewrite)
		}
	}
	return rewrites
}

func extractReturnConstant(c *syntaxContext, before, after *ast.BlockStmt) (sourceRewrite, bool) {
	original, target := finalReturn(before), finalReturn(after)
	if original == nil {
		return sourceRewrite{}, false
	}
	if target == nil {
		return sourceRewrite{}, false
	}
	if len(after.List) < 2 {
		return sourceRewrite{}, false
	}
	decl := after.List[len(after.List)-2]
	name, value := constantDeclaration(decl)
	if name == nil {
		return sourceRewrite{}, false
	}
	if value == nil {
		return sourceRewrite{}, false
	}
	ref, ok := target.Results[0].(*ast.Ident)
	if !ok {
		return sourceRewrite{}, false
	}
	if ref.Name != name.Name {
		return sourceRewrite{}, false
	}
	expr := original.Results[0]
	if !c.sameExpression(expr, value) || !canExtractConstant(c, original, name.Name) {
		return sourceRewrite{}, false
	}
	return replayReturnExtraction(c, original, target, decl, name.Name)
}

func finalReturn(block *ast.BlockStmt) *ast.ReturnStmt {
	if len(block.List) == 0 {
		return nil
	}
	ret, ok := block.List[len(block.List)-1].(*ast.ReturnStmt)
	if !ok {
		return nil
	}
	if len(ret.Results) != 1 {
		return nil
	}
	return ret
}

func constantDeclaration(stmt ast.Stmt) (*ast.Ident, ast.Expr) {
	decl, ok := stmt.(*ast.DeclStmt)
	if !ok {
		return nil, nil
	}
	group, ok := decl.Decl.(*ast.GenDecl)
	if !ok {
		return nil, nil
	}
	if group.Tok != token.CONST {
		return nil, nil
	}
	if len(group.Specs) != 1 || group.Lparen.IsValid() {
		return nil, nil
	}
	spec, ok := group.Specs[0].(*ast.ValueSpec)
	if !ok {
		return nil, nil
	}
	if spec.Type != nil {
		return nil, nil
	}
	if !isScalarAssignment(len(spec.Names), len(spec.Values)) {
		return nil, nil
	}
	return spec.Names[0], spec.Values[0]
}

func canExtractConstant(c *syntaxContext, original *ast.ReturnStmt, name string) bool {
	bindings := c.localBindings()
	if bindings.info.Types[original.Results[0]].Value == nil {
		return false
	}
	return canDeclareInBlock(bindings, original.Pos(), name)
}

func canDeclareInBlock(bindings *localBindings, pos token.Pos, name string) bool {
	if bindings.pkg == nil {
		return false
	}
	if name == "_" {
		return false
	}
	scope := bindings.pkg.Scope().Innermost(pos)
	if scope == nil {
		return false
	}
	return scope.Lookup(name) == nil
}

func replayReturnExtraction(c *syntaxContext, original, target *ast.ReturnStmt, decl ast.Stmt, name string) (sourceRewrite, bool) {
	prefix := c.after[c.afterOffset(decl.Pos()):c.afterOffset(target.Pos())]
	if hasComment(prefix) {
		return sourceRewrite{}, false
	}
	at := c.offset(original.Pos())
	expr := original.Results[0]
	return sourceRewrite{
		edits: []sourceEdit{
			{at, at, string(prefix)},
			{c.offset(expr.Pos()), c.offset(expr.End()), name},
		},
		finding: syntaxRewrite{c.path, posLine(c.afterPositions, decl.Pos()), KindExtractConstant, "extract constant"},
	}, true
}
