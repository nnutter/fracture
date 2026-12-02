package refactor

import (
	"go/ast"
	"go/token"
	"go/version"
)

type syntaxContext struct {
	path            string
	before, after   []byte
	file            *ast.File
	positions       *token.FileSet
	bindings        *localBindings
	moduleGoVersion string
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

func (c *syntaxContext) usesGoVersion(minimum string) bool {
	if !c.parse() {
		return false
	}
	if c.file.GoVersion != "" {
		// A file's build constraint can override its module version.
		effective := c.file.GoVersion
		if version.Compare(effective, "go1.21") < 0 {
			effective = "go1.21"
		}
		return version.Compare(effective, minimum) >= 0
	}
	return version.Compare(c.moduleGoVersion, minimum) >= 0
}

type syntaxMatcher func(*syntaxContext, tokenChange) (sourceEdit, syntaxRewrite, bool)
