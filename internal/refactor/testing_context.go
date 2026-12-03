package refactor

import (
	"go/ast"
	"go/token"
)

func testingContexts(c *syntaxContext, aligned []alignedToken) []sourceRewrite {
	if !c.usesGoVersion("go1.24") {
		return nil
	}
	var rewrites []sourceRewrite
	for base, target := range alignedBlocks(c, aligned) {
		rewrites = append(rewrites, testingContextsInBlock(c, base.List, target.List)...)
	}
	return rewrites
}

func testingContextsInBlock(c *syntaxContext, base, target []ast.Stmt) []sourceRewrite {
	var rewrites []sourceRewrite
	for i := 1; i < len(base); i++ {
		decl, ok := base[i-1].(*ast.AssignStmt)
		if !ok {
			continue
		}
		if !isDeferredBackgroundCancel(c.localBindings(), decl, base[i]) {
			continue
		}
		for _, stmt := range target {
			if rewrite, ok := replaceTestingContext(c, decl, base[i], stmt); ok {
				rewrites = append(rewrites, rewrite)
				break
			}
		}
	}
	return rewrites
}

func isDeferredBackgroundCancel(bindings *localBindings, decl *ast.AssignStmt, deferred ast.Stmt) bool {
	switch {
	case decl.Tok != token.DEFINE:
		return false
	case len(decl.Lhs) != 2:
		return false
	}
	call := unaryCall(singleValue(decl.Rhs))
	cancel, ok := decl.Lhs[1].(*ast.Ident)
	switch {
	case call == nil:
		return false
	case !ok:
		return false
	case !packageFunction(bindings, call.Fun, "context", "WithCancel"):
		return false
	}
	background, ok := call.Args[0].(*ast.CallExpr)
	if !ok || !fixedArity(background, 0) {
		return false
	}
	return packageFunction(bindings, background.Fun, "context", "Background") &&
		isSoleCancelUse(bindings, cancel, deferred)
}

func isSoleCancelUse(bindings *localBindings, cancel *ast.Ident, stmt ast.Stmt) bool {
	deferStmt, ok := stmt.(*ast.DeferStmt)
	if !ok || !fixedArity(deferStmt.Call, 0) {
		return false
	}
	object := bindings.info.Defs[cancel]
	if object == nil {
		return false
	}
	if !identifierUses(bindings, deferStmt.Call.Fun, object) {
		return false
	}
	return countUses(bindings, object) == 1
}

func replaceTestingContext(c *syntaxContext, decl *ast.AssignStmt, deferred, stmt ast.Stmt) (sourceRewrite, bool) {
	target := scalarAssignment(stmt, token.DEFINE)
	if target == nil || !c.sameNode(decl.Lhs[0], target.Lhs[0]) {
		return sourceRewrite{}, false
	}
	receiver := methodCall(c.targetBindings(), target.Rhs[0], "testing", "common", "Context", 0)
	if receiver == nil {
		receiver = methodCall(c.targetBindings(), target.Rhs[0], "testing", "T", "Context", 0)
	}
	id, ok := receiver.(*ast.Ident)
	if !ok {
		return sourceRewrite{}, false
	}
	object, _ := qualifierInBase(c, id.Name, decl.Pos())
	if object == nil || !isNamedType(receiverBaseType(object.Type()), "testing", "T") {
		return sourceRewrite{}, false
	}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, target.Pos()), "testingcontext", "analyzer testingcontext"}
	kept := []retainedSpan{retainNodes(decl.Lhs[0], target.Lhs[0])}
	return replaceAroundSpans(c, decl.Pos(), deferred.End(), target, kept, finding)
}
