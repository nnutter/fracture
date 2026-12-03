package refactor

import (
	"go/ast"
	"go/token"
	"go/types"
)

func repeatedExtractions(c *syntaxContext, aligned []alignedToken) []sourceRewrite {
	var rewrites []sourceRewrite
	for base, target := range alignedBlocks(c, aligned) {
		if len(target.List) != len(base.List)+1 {
			continue
		}
		for i := range base.List {
			if rewrite, ok := extractAllInBlock(c, base, target, i); ok {
				rewrites = append(rewrites, rewrite)
				break
			}
		}
	}
	return rewrites
}

func extractAllInBlock(c *syntaxContext, base, target *ast.BlockStmt, at int) (sourceRewrite, bool) {
	decl := target.List[at]
	binding := extractedDeclaration(decl)
	switch {
	case binding.kind == "":
		return sourceRewrite{}, false
	case binding.name == nil:
		return sourceRewrite{}, false
	case binding.value == nil:
		return sourceRewrite{}, false
	case mentionsIdentifier(base, binding.name.Name):
		return sourceRewrite{}, false
	case !canDeclareInBlock(c.localBindings(), base.List[at].Pos(), binding.name.Name):
		return sourceRewrite{}, false
	}
	edits := extractionUses(c, base.List[at:], target.List[at+1:], binding)
	if len(edits) < 2 {
		return sourceRewrite{}, false
	}
	return buildRepeatedExtraction(c, base.List[at], target.List[at+1], decl, binding.kind, edits)
}

func mentionsIdentifier(tree ast.Node, name string) bool {
	for node := range ast.Preorder(tree) {
		if id, ok := node.(*ast.Ident); ok && identNamed(id, name) {
			return true
		}
	}
	return false
}

func extractionUses(c *syntaxContext, base, target []ast.Stmt, binding extractedBinding) []sourceEdit {
	bindings := c.targetBindings()
	object := bindings.info.Defs[binding.name]
	if object == nil {
		return nil
	}
	var edits []sourceEdit
	var inputs []types.Object
	for i, stmt := range target {
		use := scalarAssignment(stmt, token.DEFINE)
		if use == nil || !identifierUses(bindings, use.Rhs[0], object) {
			continue
		}
		original := originalExtractionExpression(c, base[i], binding.value)
		if original == nil {
			return nil
		}
		if binding.kind == KindExtractVariable {
			var ok bool
			inputs, ok = sharedExtractionInputs(c, i, original, inputs)
			if !ok {
				return nil
			}
		}
		edit, ok := extractedOccurrence(c, original, use.Rhs[0], binding)
		if !ok {
			return nil
		}
		edits = append(edits, edit)
	}
	if len(edits) != countUses(bindings, object) {
		return nil
	}
	return edits
}

func extractedOccurrence(c *syntaxContext, base, target ast.Expr, binding extractedBinding) (sourceEdit, bool) {
	if binding.kind == KindExtractConstant && !matchesExtractedConstant(c, base, binding.value) {
		return sourceEdit{}, false
	}
	return replaceSyntax(c, base, target)
}

func isConstantExpression(bindings *localBindings, expr ast.Expr) bool {
	return bindings.info.Types[expr].Value != nil
}

func buildRepeatedExtraction(c *syntaxContext, base, following, decl ast.Stmt, kind Kind, edits []sourceEdit) (sourceRewrite, bool) {
	prefix := c.after[c.afterOffset(decl.Pos()):c.afterOffset(following.Pos())]
	if hasComment(prefix) {
		return sourceRewrite{}, false
	}
	offset := c.offset(base.Pos())
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, decl.Pos()), "extract-constant-all", "extract constant all"}
	if kind == KindExtractVariable {
		finding = syntaxRewrite{c.path, posLine(c.afterPositions, c.afterFile.Package), "extract-variable-all", "extract variable all"}
	}
	return sourceRewrite{edits: append(edits, sourceEdit{offset, offset, string(prefix)}), finding: finding}, true
}

func matchesExtractedConstant(c *syntaxContext, base, extracted ast.Expr) bool {
	a := c.localBindings().info.Types[base].Value
	b := c.targetBindings().info.Types[extracted].Value
	switch {
	case a == nil:
		return false
	case b == nil:
		return false
	case a.Kind() != b.Kind():
		return false
	}
	return a.ExactString() == b.ExactString()
}

func originalExtractionExpression(c *syntaxContext, stmt ast.Stmt, initializer ast.Expr) ast.Expr {
	original := scalarAssignment(stmt, token.DEFINE)
	if original == nil || !c.sameNode(original.Rhs[0], initializer) {
		return nil
	}
	return original.Rhs[0]
}
