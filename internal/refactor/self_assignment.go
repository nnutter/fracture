package refactor

import (
	"bytes"
	"go/ast"
	"go/token"
)

func selfAssignmentEdit(c *syntaxContext, change tokenChange) (sourceEdit, syntaxRewrite, bool) {
	if !isStandaloneSelfAssignment(change) {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	start, newline := change.before[0].offset, change.before[3].offset
	lineStart := bytes.LastIndexByte(c.before[:start], '\n') + 1
	if len(bytes.TrimSpace(c.before[lineStart:start])) != 0 {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	if newline >= len(c.before) {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	if c.before[newline] != '\n' {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	if !hasLocalSelfAssignment(c, start) {
		return sourceEdit{}, syntaxRewrite{}, false
	}
	finding := syntaxRewrite{c.path, change.nextAfter.line, KindDeleteSelfAssignment, "delete self assignment"}
	return sourceEdit{start: lineStart, end: newline + 1}, finding, true
}

func isStandaloneSelfAssignment(change tokenChange) bool {
	if len(change.before) != 4 {
		return false
	}
	if len(change.after) != 0 {
		return false
	}
	name, assign, value, semi := change.before[0], change.before[1], change.before[2], change.before[3]
	if name.kind != token.IDENT || !isAssignmentToken(assign) {
		return false
	}
	if value.kind != token.IDENT {
		return false
	}
	if name.text != value.text {
		return false
	}
	return semi.text == "\n"
}

func isAssignmentToken(tok sourceToken) bool {
	return tok.kind == token.ASSIGN
}

func hasLocalSelfAssignment(c *syntaxContext, offset int) bool {
	if !c.parse() {
		return false
	}
	for node := range ast.Preorder(c.file) {
		block, ok := node.(*ast.BlockStmt)
		if !ok {
			continue
		}
		for _, stmt := range block.List {
			if c.offset(stmt.Pos()) == offset {
				return assignsLocal(c, stmt)
			}
		}
	}
	return false
}

func assignsLocal(c *syntaxContext, stmt ast.Stmt) bool {
	assign, ok := stmt.(*ast.AssignStmt)
	if !ok {
		return false
	}
	id, ok := assign.Lhs[0].(*ast.Ident)
	if !ok {
		return false
	}
	bindings := typeCheckLocals(c.file, c.positions)
	return bindings.variable(id) != nil
}
