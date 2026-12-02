package refactor

import (
	"bytes"
	"go/ast"
	"go/token"
)

func deMorganEdit(c *syntaxContext, change tokenChange) (sourceEdit, syntaxRewrite, bool) {
	if len(change.before) != 1 {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	if len(change.after) == 0 {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	left, right := change.before[0], change.after[0]
	switch left.kind {
	case token.LAND:
		if right.kind != token.LOR {
			return sourceEdit{}, syntaxRewrite{}, false
		}
	case token.LOR:
		if right.kind != token.LAND {
			return sourceEdit{}, syntaxRewrite{}, false
		}
	default:
		return sourceEdit{}, syntaxRewrite{}, false
	}
	if !c.parse() || !c.parseAfter() {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	return matchDeMorgan(c, left.offset, right.offset)
}

func matchDeMorgan(c *syntaxContext, beforeOp, afterOp int) (sourceEdit, syntaxRewrite, bool) {
	var edit sourceEdit
	var finding syntaxRewrite
	var matched bool
	ast.PreorderStack(c.file, nil, func(node ast.Node, stack []ast.Node) bool {
		if matched {
			return false
		}
		before, ok := node.(*ast.UnaryExpr)
		if !ok {
			return true
		}
		if before.Op != token.NOT {
			return true
		}
		group, ok := before.X.(*ast.ParenExpr)
		if !ok {
			return true
		}
		binary, ok := group.X.(*ast.BinaryExpr)
		if !ok {
			return true
		}
		if c.offset(binary.OpPos) != beforeOp {
			return true
		}
		edit, finding, matched = replayDeMorgan(c, before, binary, stack[len(stack)-1], afterOp)
		return false
	})
	return edit, finding, matched
}

func replayDeMorgan(c *syntaxContext, before *ast.UnaryExpr, binary *ast.BinaryExpr, parent ast.Node, afterOp int) (sourceEdit, syntaxRewrite, bool) {
	for node := range ast.Preorder(c.afterFile) {
		after, ok := node.(*ast.BinaryExpr)
		if !ok {
			continue
		}
		if c.afterOffset(after.OpPos) != afterOp {
			continue
		}
		if !canReplaceWithBinary(parent, after.Op) ||
			!negatesOperand(c, binary.X, after.X) ||
			!negatesOperand(c, binary.Y, after.Y) {
			break
		}
		start, end := c.offset(before.Pos()), c.offset(before.End())
		replacement := c.after[c.afterOffset(after.Pos()):c.afterOffset(after.End())]
		if hasComment(c.before[start:end]) || hasComment(replacement) {
			break
		}
		line := posLine(c.afterPositions, after.Pos())
		return sourceEdit{start, end, string(replacement)},
			syntaxRewrite{c.path, line, KindDeMorgan, "Apply De Morgan's law"}, true
	}
	return sourceEdit{}, syntaxRewrite{}, false
}

func canReplaceWithBinary(parent ast.Node, op token.Token) bool {
	switch expr := parent.(type) {
	case *ast.BinaryExpr:
		return expr.Op.Precedence() < op.Precedence()
	case *ast.UnaryExpr, *ast.SelectorExpr:
		return false
	default:
		return true
	}
}

func negatesOperand(c *syntaxContext, before, after ast.Expr) bool {
	negation, ok := after.(*ast.UnaryExpr)
	if !ok {
		return false
	}
	if negation.Op != token.NOT {
		return false
	}
	before, after = ast.Unparen(before), ast.Unparen(negation.X)
	original := c.before[c.offset(before.Pos()):c.offset(before.End())]
	target := c.after[c.afterOffset(after.Pos()):c.afterOffset(after.End())]
	return bytes.Equal(original, target)
}

func hasComment(source []byte) bool {
	for _, tok := range scanSource("", source) {
		if tok.kind == token.COMMENT {
			return true
		}
	}
	return false
}
