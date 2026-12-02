package refactor

import (
	"go/ast"
	"go/token"
	"go/types"
)

func returnExtractions(c *syntaxContext, aligned []alignedToken) []sourceRewrite {
	var rewrites []sourceRewrite
	for before, after := range alignedBlocks(c, aligned) {
		if rewrite, ok := extractReturn(c, before, after); ok {
			rewrites = append(rewrites, rewrite)
		}
	}
	return rewrites
}

func extractReturn(c *syntaxContext, before, after *ast.BlockStmt) (sourceRewrite, bool) {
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
	binding := extractedDeclaration(decl)
	if binding.name == nil {
		return sourceRewrite{}, false
	}
	if binding.value == nil {
		return sourceRewrite{}, false
	}
	ref, ok := target.Results[0].(*ast.Ident)
	if !ok {
		return sourceRewrite{}, false
	}
	if ref.Name != binding.name.Name {
		return sourceRewrite{}, false
	}
	if !canExtractReturn(c, original, binding) {
		return sourceRewrite{}, false
	}
	return replayReturnExtraction(c, original, target, decl, binding)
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

type extractedBinding struct {
	name  *ast.Ident
	value ast.Expr
	kind  Kind
}

func extractedDeclaration(stmt ast.Stmt) extractedBinding {
	switch decl := stmt.(type) {
	case *ast.DeclStmt:
		return constantDeclaration(decl)
	case *ast.AssignStmt:
		return variableDeclaration(decl)
	default:
		return extractedBinding{}
	}
}

func constantDeclaration(decl *ast.DeclStmt) extractedBinding {
	group, ok := decl.Decl.(*ast.GenDecl)
	if !ok {
		return extractedBinding{}
	}
	if group.Tok != token.CONST {
		return extractedBinding{}
	}
	if len(group.Specs) != 1 || group.Lparen.IsValid() {
		return extractedBinding{}
	}
	spec, ok := group.Specs[0].(*ast.ValueSpec)
	if !ok {
		return extractedBinding{}
	}
	if spec.Type != nil {
		return extractedBinding{}
	}
	if !isScalarAssignment(len(spec.Names), len(spec.Values)) {
		return extractedBinding{}
	}
	return extractedBinding{spec.Names[0], spec.Values[0], KindExtractConstant}
}

func variableDeclaration(decl *ast.AssignStmt) extractedBinding {
	if decl.Tok != token.DEFINE {
		return extractedBinding{}
	}
	if !isScalarAssignment(len(decl.Lhs), len(decl.Rhs)) {
		return extractedBinding{}
	}
	name, ok := decl.Lhs[0].(*ast.Ident)
	if !ok {
		return extractedBinding{}
	}
	return extractedBinding{name, decl.Rhs[0], KindExtractVariable}
}

func canExtractReturn(c *syntaxContext, original *ast.ReturnStmt, binding extractedBinding) bool {
	expr := original.Results[0]
	if !c.sameExpression(expr, binding.value) {
		return false
	}
	bindings := c.localBindings()
	if !canDeclareInBlock(bindings, original.Pos(), binding.name.Name) {
		return false
	}
	if binding.kind == KindExtractConstant {
		return bindings.info.Types[expr].Value != nil
	}
	return preservesReturnType(bindings, expr)
}

func preservesReturnType(bindings *localBindings, expr ast.Expr) bool {
	result := bindings.info.TypeOf(expr)
	if result == nil {
		return false
	}
	if _, tuple := result.(*types.Tuple); tuple {
		return false
	}
	// Evaluate without the return's assignment context to see the type a
	// short declaration would infer.
	init := types.Info{Types: make(map[ast.Expr]types.TypeAndValue)}
	if err := types.CheckExpr(bindings.fset, bindings.pkg, expr.Pos(), expr, &init); err != nil {
		return false
	}
	inferred := types.Default(init.TypeOf(expr))
	if inferred == nil || types.Identical(inferred, types.Typ[types.UntypedNil]) {
		return false
	}
	return types.Identical(result, inferred)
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

func replayReturnExtraction(c *syntaxContext, original, target *ast.ReturnStmt, decl ast.Stmt, binding extractedBinding) (sourceRewrite, bool) {
	prefix := c.after[c.afterOffset(decl.Pos()):c.afterOffset(target.Pos())]
	if hasComment(prefix) {
		return sourceRewrite{}, false
	}
	at := c.offset(original.Pos())
	expr := original.Results[0]
	description := "extract variable"
	if binding.kind == KindExtractConstant {
		description = "extract constant"
	}
	return sourceRewrite{
		edits: []sourceEdit{
			{at, at, string(prefix)},
			{c.offset(expr.Pos()), c.offset(expr.End()), binding.name.Name},
		},
		finding: syntaxRewrite{c.path, posLine(c.afterPositions, decl.Pos()), binding.kind, description},
	}, true
}
