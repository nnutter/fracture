package refactor

import (
	"go/ast"
	"go/token"
)

func mergedInitializers(c *syntaxContext, aligned []alignedToken) []sourceRewrite {
	var rewrites []sourceRewrite
	for before, after := range alignedBlocks(c, aligned) {
		rewrites = append(rewrites, mergeInitializersInBlock(c, before, after)...)
	}
	return rewrites
}

func mergeInitializersInBlock(c *syntaxContext, before, after *ast.BlockStmt) []sourceRewrite {
	targets := initializedLocals(after)
	var rewrites []sourceRewrite
	for i, stmt := range before.List {
		if i+1 == len(before.List) {
			break
		}
		spec := plainLocalDeclaration(stmt)
		if spec == nil {
			continue
		}
		name := uninitializedVariable(spec)
		if name == nil {
			continue
		}
		target := targets[name.Name]
		if target == nil {
			continue
		}
		rhs := assignedInitializer(c.localBindings(), name, before.List[i+1])
		if rhs == nil {
			continue
		}
		if rewrite, ok := mergeInitializer(c, spec, target, rhs); ok {
			rewrites = append(rewrites, rewrite)
		}
	}
	return rewrites
}

func initializedLocals(block *ast.BlockStmt) map[string]*ast.ValueSpec {
	targets := make(map[string]*ast.ValueSpec)
	for _, stmt := range block.List {
		spec := plainLocalDeclaration(stmt)
		if spec != nil && isScalarAssignment(len(spec.Names), len(spec.Values)) {
			targets[spec.Names[0].Name] = spec
		}
	}
	return targets
}

func plainLocalDeclaration(stmt ast.Stmt) *ast.ValueSpec {
	decl := singleVarDeclaration(stmt)
	switch {
	case decl == nil:
		return nil
	case decl.Lparen.IsValid():
		return nil
	}
	spec := decl.Specs[0].(*ast.ValueSpec)
	if spec.Type == nil {
		return nil
	}
	return spec
}

func assignedInitializer(bindings *localBindings, name *ast.Ident, stmt ast.Stmt) ast.Expr {
	assign, ok := stmt.(*ast.AssignStmt)
	switch {
	case !ok:
		return nil
	case assign.Tok != token.ASSIGN:
		return nil
	case !isScalarAssignment(len(assign.Lhs), len(assign.Rhs)):
		return nil
	}
	object := bindings.info.Defs[name]
	rhs := assign.Rhs[0]
	switch {
	case object == nil:
		return nil
	case !identifierUses(bindings, assign.Lhs[0], object):
		return nil
	case referencesObject(bindings, rhs, object):
		// The variable would no longer be in scope in its initializer.
		return nil
	case bindings.info.TypeOf(rhs) == nil:
		return nil
	default:
		return rhs
	}
}

func mergeInitializer(c *syntaxContext, before, after *ast.ValueSpec, rhs ast.Expr) (sourceRewrite, bool) {
	start, end := c.offset(before.Type.End()), c.offset(rhs.Pos())
	prefix := c.after[c.afterOffset(after.Type.End()):c.afterOffset(after.Values[0].Pos())]
	if hasComment(c.before[start:end]) || hasComment(prefix) {
		return sourceRewrite{}, false
	}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, after.Pos()), "analyzer-s1021", "Merge declaration with assignment"}
	return sourceRewrite{edits: []sourceEdit{{start, end, string(prefix)}}, finding: finding}, true
}
