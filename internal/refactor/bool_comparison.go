package refactor

import (
	"bytes"
	"go/ast"
	"go/token"
	"go/types"
)

func boolComparisonEdit(c *syntaxContext, change tokenChange) (sourceEdit, syntaxRewrite, bool) {
	if len(change.before) != 2 {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	if len(change.after) != 0 {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	operator, constant := change.before[0], change.before[1]
	if !isRedundantBoolComparison(operator.kind, constant.text) {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	if !c.parse() {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	for node := range ast.Preorder(c.file) {
		comparison, ok := node.(*ast.BinaryExpr)
		if !ok {
			continue
		}
		if c.offset(comparison.OpPos) != operator.offset {
			continue
		}
		start := c.offset(comparison.X.End())
		if !canDropBoolComparison(c, comparison, constant.offset) {
			break
		}
		if len(bytes.TrimSpace(c.before[start:operator.offset])) != 0 {
			break
		}
		end := c.offset(comparison.End())
		return sourceEdit{start: start, end: end},
			syntaxRewrite{c.path, change.prevAfter.line, KindSimplifyBoolComparison, "Simplify bool comparison"}, true
	}
	return sourceEdit{}, syntaxRewrite{}, false
}

func isRedundantBoolComparison(op token.Token, name string) bool {
	switch op {
	case token.EQL:
		return name == "true"
	case token.NEQ:
		return name == "false"
	}
	return false
}

func canDropBoolComparison(c *syntaxContext, comparison *ast.BinaryExpr, offset int) bool {
	id, ok := comparison.Y.(*ast.Ident)
	if !ok {
		return false
	}
	if c.offset(id.Pos()) != offset {
		return false
	}
	info := &c.localBindings().info
	if !c.isPredeclared(id.Name, info.ObjectOf(id)) {
		return false
	}
	result, operand := info.TypeOf(comparison), info.TypeOf(comparison.X)
	return result != nil && types.Identical(result, operand)
}
