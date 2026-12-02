package refactor

import (
	"go/ast"
	"go/token"
)

type syntaxContext struct {
	path          string
	before, after []byte
	file          *ast.File
	positions     *token.FileSet
	bindings      *localBindings
}

func (c *syntaxContext) localBindings() *localBindings {
	if c.bindings == nil {
		c.bindings = new(typeCheckLocals(c.file, c.positions))
	}
	return c.bindings
}

func (c *syntaxContext) offset(pos token.Pos) int {
	return c.positions.PositionFor(pos, false).Offset
}

func (c *syntaxContext) parse() bool {
	if c.file != nil {
		return true
	}
	file, positions, err := parseGoFile(c.path, c.before)
	if err != nil {
		return false
	}
	c.file, c.positions = file, positions
	return true
}

type syntaxMatcher func(*syntaxContext, tokenChange) (sourceEdit, syntaxRewrite, bool)
