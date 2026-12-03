package refactor

import (
	"go/ast"
	"go/token"
	"go/types"
	"maps"
)

func stringBuilders(c *syntaxContext, aligned []alignedToken) []sourceRewrite {
	var rewrites []sourceRewrite
	targets := maps.Collect(alignedNodes[ast.Stmt](c, aligned))
	for before, after := range alignedNodes[*ast.DeclStmt](c, aligned) {
		if rewrite, ok := replaceStringAccumulator(c, before, after, targets); ok {
			rewrites = append(rewrites, rewrite)
		}
	}
	return rewrites
}

func replaceStringAccumulator(c *syntaxContext, before, after *ast.DeclStmt, targets map[ast.Stmt]ast.Stmt) (sourceRewrite, bool) {
	base, target := zeroValueVar(before), zeroValueVar(after)
	switch {
	case base == nil:
		return sourceRewrite{}, false
	case target == nil:
		return sourceRewrite{}, false
	case base.Names[0].Name != target.Names[0].Name:
		return sourceRewrite{}, false
	case !types.Identical(c.localBindings().info.TypeOf(base.Type), types.Typ[types.String]):
		return sourceRewrite{}, false
	case !isNamedType(c.targetBindings().info.TypeOf(target.Type), "strings", "Builder"):
		return sourceRewrite{}, false
	}
	edit, ok := replaceSyntax(c, base.Type, target.Type)
	if !ok {
		return sourceRewrite{}, false
	}
	accumulator := c.localBindings().info.Defs[base.Names[0]]
	edits := stringAccumulatorUses(c, targets, accumulator)
	if len(edits) == 0 {
		return sourceRewrite{}, false
	}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, after.Pos()), "stringsbuilder", "analyzer stringsbuilder"}
	rewrite := sourceRewrite{edits: append(edits, edit), finding: finding}
	return withRequiredPackage(c, rewrite, "strings", target.Type, before.Pos())
}

func zeroValueVar(stmt *ast.DeclStmt) *ast.ValueSpec {
	decl, ok := stmt.Decl.(*ast.GenDecl)
	switch {
	case !ok:
		return nil
	case decl.Tok != token.VAR:
		return nil
	case len(decl.Specs) != 1:
		return nil
	}
	spec, ok := decl.Specs[0].(*ast.ValueSpec)
	switch {
	case !ok:
		return nil
	case len(spec.Names) != 1:
		return nil
	case len(spec.Values) != 0:
		return nil
	case spec.Type == nil:
		return nil
	}
	return spec
}

func stringAccumulatorUses(c *syntaxContext, targets map[ast.Stmt]ast.Stmt, accumulator types.Object) []sourceEdit {
	if accumulator == nil {
		return nil
	}
	var edits []sourceEdit
	var uses int
	for base, target := range targets {
		matched := stringAccumulatorUse(c, base, target, accumulator)
		if len(matched) != 0 {
			edits = append(edits, matched...)
			uses++
		}
	}
	if uses != countUses(c.localBindings(), accumulator) {
		return nil
	}
	return edits
}

func stringAccumulatorUse(c *syntaxContext, base, target ast.Stmt, accumulator types.Object) []sourceEdit {
	switch before := base.(type) {
	case *ast.AssignStmt:
		after, ok := target.(*ast.ExprStmt)
		if !ok {
			return nil
		}
		return replayBuilderWrite(c, before, after, accumulator)
	case *ast.ReturnStmt:
		after, ok := target.(*ast.ReturnStmt)
		if !ok {
			return nil
		}
		return replayBuilderResult(c, before, after, accumulator)
	default:
		return nil
	}
}

func replayBuilderWrite(c *syntaxContext, before *ast.AssignStmt, after *ast.ExprStmt, accumulator types.Object) []sourceEdit {
	call := unaryCall(after.X)
	switch {
	case call == nil:
		return nil
	case before.Tok != token.ADD_ASSIGN:
		return nil
	case !isScalarAssignment(len(before.Lhs), len(before.Rhs)):
		return nil
	case !identifierUses(c.localBindings(), before.Lhs[0], accumulator):
		return nil
	}
	receiver := methodCall(c.targetBindings(), call, "strings", "Builder", "WriteString", 1)
	if receiver == nil || !c.sameNode(before.Lhs[0], receiver) {
		return nil
	}
	kept := []retainedSpan{retainNodes(before.Lhs[0], receiver), retainNodes(before.Rhs[0], call.Args[0])}
	rewrite, _ := replaceAroundSpans(c, before.Pos(), before.End(), after, kept, syntaxRewrite{})
	return rewrite.edits
}

func replayBuilderResult(c *syntaxContext, before, after *ast.ReturnStmt, accumulator types.Object) []sourceEdit {
	value := singleValue(before.Results)
	target := singleValue(after.Results)
	switch {
	case value == nil:
		return nil
	case target == nil:
		return nil
	case !identifierUses(c.localBindings(), value, accumulator):
		return nil
	}
	receiver := methodCall(c.targetBindings(), target, "strings", "Builder", "String", 0)
	if receiver == nil || !c.sameNode(value, receiver) {
		return nil
	}
	rewrite, _ := replaceAroundOperands(c, value, target, []ast.Expr{value}, []ast.Expr{receiver}, syntaxRewrite{})
	return rewrite.edits
}
