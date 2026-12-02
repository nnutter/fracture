package refactor

import (
	"go/ast"
	"go/token"
	"go/types"
)

func errorsAsType(c *syntaxContext, aligned []alignedToken) []sourceRewrite {
	if !c.usesGoVersion("go1.26") {
		return nil
	}
	var rewrites []sourceRewrite
	for before, after := range alignedBlocks(c, aligned) {
		rewrites = append(rewrites, errorsAsInBlock(c, aligned, before, after)...)
	}
	return rewrites
}

func errorsAsInBlock(c *syntaxContext, aligned []alignedToken, block, target *ast.BlockStmt) []sourceRewrite {
	guards := make(map[[2]int]*ast.IfStmt)
	for _, node := range target.List {
		if stmt, ok := node.(*ast.IfStmt); ok {
			body := stmt.Body
			span := alignedSpan(aligned, c.afterOffset(body.Pos()), c.afterOffset(body.End()), true)
			guards[span] = stmt
		}
	}

	var rewrites []sourceRewrite
	for i := 1; i < len(block.List); i++ {
		before, ok := block.List[i].(*ast.IfStmt)
		if !ok {
			continue
		}
		body := before.Body
		span := alignedSpan(aligned, c.offset(body.Pos()), c.offset(body.End()), false)
		after := guards[span]
		switch {
		case after == nil:
			continue
		case span[0] == span[1]:
			continue
		}
		decl := block.List[i-1]
		if rewrite, ok := errorsAsGuard(c, decl, before, after); ok {
			rewrites = append(rewrites, rewrite)
		}
	}
	return rewrites
}

func errorsAsGuard(c *syntaxContext, decl ast.Stmt, before, after *ast.IfStmt) (sourceRewrite, bool) {
	spec := singleVarDeclaration(decl)
	switch {
	case spec == nil:
		return sourceRewrite{}, false
	case before.Init != nil:
		return sourceRewrite{}, false
	}
	id := uninitializedVariable(spec)
	if id == nil {
		return sourceRewrite{}, false
	}
	original := oldErrorsAsCall(c.localBindings(), id, before)
	target := newErrorsAsCall(c, id.Name, spec.Type, before, after)
	switch {
	case original == nil:
		return sourceRewrite{}, false
	case target == nil:
		return sourceRewrite{}, false
	case !samePackageQualifier(c, original.Fun, target.Fun.(*ast.IndexExpr).X):
		return sourceRewrite{}, false
	}
	line := posLine(c.afterPositions, after.Pos())
	finding := syntaxRewrite{c.path, line, "errorsastype", "analyzer errorsastype"}
	return replaceAroundOperandSpan(c, c.offset(decl.Pos()), c.offset(before.Cond.End()),
		c.afterOffset(after.Pos()), c.afterOffset(after.Cond.End()), original.Args[:1], target.Args, finding)
}

func singleVarDeclaration(stmt ast.Stmt) *ast.ValueSpec {
	decl, ok := stmt.(*ast.DeclStmt)
	if !ok {
		return nil
	}
	group, ok := decl.Decl.(*ast.GenDecl)
	switch {
	case !ok:
		return nil
	case group.Tok != token.VAR:
		return nil
	case len(group.Specs) != 1:
		return nil
	}
	spec, _ := group.Specs[0].(*ast.ValueSpec)
	return spec
}

func oldErrorsAsCall(bindings *localBindings, id *ast.Ident, stmt *ast.IfStmt) *ast.CallExpr {
	call := binaryCall(stmt.Cond)
	object := bindings.info.Defs[id]
	switch {
	case call == nil:
		return nil
	case object == nil:
		return nil
	case !packageFunction(bindings, call.Fun, "errors", "As"):
		return nil
	case !types.Implements(object.Type(), types.Universe.Lookup("error").Type().Underlying().(*types.Interface)):
		return nil
	}
	address, ok := call.Args[1].(*ast.UnaryExpr)
	switch {
	case !ok:
		return nil
	case address.Op != token.AND:
		return nil
	case !identifierUses(bindings, address.X, object):
		return nil
	case referencesObject(bindings, call.Args[0], object):
		return nil
	case usedOutside(bindings, object, stmt):
		return nil
	}
	return call
}

func usedOutside(bindings *localBindings, object types.Object, scope ast.Node) bool {
	for id, used := range bindings.info.Uses {
		if used != object {
			continue
		}
		switch {
		case id.Pos() < scope.Pos():
			return true
		case id.Pos() >= scope.End():
			return true
		}
	}
	return false
}

func newErrorsAsCall(c *syntaxContext, name string, typ ast.Expr, before, after *ast.IfStmt) *ast.CallExpr {
	init, ok := after.Init.(*ast.AssignStmt)
	if !ok || !isAsTypeInit(init, name) {
		return nil
	}
	flag, ok := init.Lhs[1].(*ast.Ident)
	if !ok || !asTypeFlag(c.targetBindings(), flag, after.Cond) {
		return nil
	}
	if containsIdentifier(before, flag.Name) {
		return nil
	}
	call := unaryCall(init.Rhs[0])
	if call == nil {
		return nil
	}
	index, ok := call.Fun.(*ast.IndexExpr)
	if !ok || !c.sameNode(typ, index.Index) {
		return nil
	}
	if !packageFunction(c.targetBindings(), index.X, "errors", "AsType") {
		return nil
	}
	return call
}

func isAsTypeInit(init *ast.AssignStmt, name string) bool {
	switch {
	case init.Tok != token.DEFINE:
		return false
	case len(init.Lhs) != 2:
		return false
	case len(init.Rhs) != 1:
		return false
	default:
		return identNamed(init.Lhs[0], name)
	}
}

func asTypeFlag(bindings *localBindings, id *ast.Ident, cond ast.Expr) bool {
	object := bindings.info.Defs[id]
	return object != nil && identifierUses(bindings, cond, object)
}

func containsIdentifier(node ast.Node, name string) bool {
	for child := range ast.Preorder(node) {
		if expr, ok := child.(ast.Expr); ok {
			if identNamed(expr, name) {
				return true
			}
		}
	}
	return false
}
