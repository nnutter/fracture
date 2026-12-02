package refactor

import (
	"bytes"
	"go/ast"
	"go/token"
	"go/types"
	"go/version"
)

type syntaxContext struct {
	path            string
	before, after   []byte
	file            *ast.File
	positions       *token.FileSet
	afterFile       *ast.File
	afterPositions  *token.FileSet
	bindings        *localBindings
	moduleGoVersion string
	baseDeclares    func(packageName, name string) bool
}

func (c *syntaxContext) afterOffset(pos token.Pos) int {
	return c.afterPositions.PositionFor(pos, false).Offset
}

func (c *syntaxContext) isPredeclared(name string, object types.Object) bool {
	if object == nil {
		return false
	}
	if object != types.Universe.Lookup(name) {
		return false
	}
	return c.baseDeclares == nil || !c.baseDeclares(c.file.Name.Name, name)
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

func (c *syntaxContext) parseAfter() bool {
	if c.afterFile == nil {
		c.afterFile, c.afterPositions, _ = parseGoFile(c.path, c.after)
	}
	return c.afterFile != nil
}

func (c *syntaxContext) sameExpression(before, after ast.Expr) bool {
	return bytes.Equal(c.before[c.offset(before.Pos()):c.offset(before.End())],
		c.after[c.afterOffset(after.Pos()):c.afterOffset(after.End())])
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

type structuralMatcher func(*syntaxContext, []alignedToken) []sourceRewrite
