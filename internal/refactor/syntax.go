package refactor

import (
	"bytes"
	"go/ast"
	"go/token"
	"go/types"
	"go/version"
	"iter"
)

type syntaxContext struct {
	packageReplay        *packageReplay
	alignment            []alignedToken
	path                 string
	before, after        []byte
	file                 *ast.File
	positions            *token.FileSet
	afterFile            *ast.File
	afterPositions       *token.FileSet
	bindings             *localBindings
	afterBindings        *localBindings
	moduleGoVersion      string
	baseDeclares         func(packageName, name string) bool
	baseSiblingReference func(packageName, name string) bool
	baseImport           func(importPath string) []PackageFile
	imports              *importCache
}

func (c *syntaxContext) afterOffset(pos token.Pos) int {
	return c.afterPositions.PositionFor(pos, false).Offset
}

func (c *syntaxContext) atomicStorageMayEscape(variable *types.Var) bool {
	if variable.Parent() != variable.Pkg().Scope() {
		return false
	}
	if ast.IsExported(variable.Name()) {
		return true
	}
	return c.baseSiblingReference != nil && c.baseSiblingReference(c.file.Name.Name, variable.Name())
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
		c.bindings = new(typeCheckFile(c.file, c.positions, newSnapshotImports(c.imports, c.baseImport)))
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

func (c *syntaxContext) replayFiles(aligned []alignedToken) iter.Seq2[*syntaxContext, []alignedToken] {
	return func(yield func(*syntaxContext, []alignedToken) bool) {
		if c.packageReplay == nil {
			yield(c, aligned)
			return
		}
		if !yield(c, aligned) {
			return
		}
		for _, file := range c.packageReplay.files {
			if file != c && !yield(file, file.tokenAlignment()) {
				return
			}
		}
	}
}

func (c *syntaxContext) resolvesToPredeclared(name string, pos token.Pos) bool {
	pkg := c.localBindings().pkg
	if pkg == nil {
		return false
	}
	scope := pkg.Scope().Innermost(pos)
	if scope == nil {
		return false
	}
	_, object := scope.LookupParent(name, pos)
	return c.isPredeclared(name, object)
}

func (c *syntaxContext) sameNode(before, after ast.Node) bool {
	return bytes.Equal(c.before[c.offset(before.Pos()):c.offset(before.End())],
		c.after[c.afterOffset(after.Pos()):c.afterOffset(after.End())])
}

func (c *syntaxContext) targetBindings() *localBindings {
	if c.afterBindings == nil {
		c.afterBindings = new(typeCheckFile(c.afterFile, c.afterPositions, newSnapshotImports(c.imports, c.baseImport)))
	}
	return c.afterBindings
}

func (c *syntaxContext) tokenAlignment() []alignedToken {
	if c.alignment == nil {
		_, c.alignment = alignTokens(scanSource(c.path, c.before), scanSource(c.path, c.after))
	}
	return c.alignment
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

// alignedBlocks pairs blocks using the unchanged tokens they enclose.
func alignedBlocks(c *syntaxContext, aligned []alignedToken) iter.Seq2[*ast.BlockStmt, *ast.BlockStmt] {
	return alignedNodes[*ast.BlockStmt](c, aligned)
}

func alignedNodes[N ast.Node](c *syntaxContext, aligned []alignedToken) iter.Seq2[N, N] {
	targets := make(map[[2]int]N)
	for node := range ast.Preorder(c.afterFile) {
		if matched, ok := node.(N); ok {
			span := alignedSpan(aligned, c.afterOffset(matched.Pos()), c.afterOffset(matched.End()), true)
			targets[span] = matched
		}
	}
	return func(yield func(N, N) bool) {
		for node := range ast.Preorder(c.file) {
			matched, ok := node.(N)
			if !ok {
				continue
			}
			span := alignedSpan(aligned, c.offset(matched.Pos()), c.offset(matched.End()), false)
			if span[0] == span[1] {
				continue
			}
			target, found := targets[span]
			if !found {
				continue
			}
			if !yield(matched, target) {
				return
			}
		}
	}
}

// alignedExpressions indexes the outermost expression with each span. A
// wrapper and its operand can share all their unchanged tokens.
func alignedExpressions(c *syntaxContext, aligned []alignedToken) map[[2]int]ast.Expr {
	targets := make(map[[2]int]ast.Expr)
	for node := range ast.Preorder(c.afterFile) {
		expr, ok := node.(ast.Expr)
		if !ok {
			continue
		}
		start, end := c.afterOffset(expr.Pos()), c.afterOffset(expr.End())
		span := alignedSpan(aligned, start, end, true)
		if span[0] == span[1] {
			continue
		}
		if targets[span] == nil {
			targets[span] = expr
		}
	}
	return targets
}

// replaceSyntax is for a verified replacement with no retained operands.
func replaceSyntax(c *syntaxContext, before, after ast.Node) (sourceEdit, bool) {
	start, end := c.offset(before.Pos()), c.offset(before.End())
	target := c.after[c.afterOffset(after.Pos()):c.afterOffset(after.End())]
	if hasComment(c.before[start:end]) || hasComment(target) {
		return sourceEdit{}, false
	}
	return sourceEdit{start, end, string(target)}, true
}
