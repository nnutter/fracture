package refactor

import (
	"bytes"
	"go/ast"
	"go/token"
)

func unusedFunctions(c *syntaxContext, _ []alignedToken) []sourceRewrite {
	targets := collectFuncs(c.afterFile)
	var rewrites []sourceRewrite
	previous := c.file.Name.End()
	for _, decl := range c.file.Decls {
		if fn, ok := decl.(*ast.FuncDecl); ok {
			if rewrite, ok := removeUnusedFunction(c, fn, previous, targets); ok {
				rewrites = append(rewrites, rewrite)
			}
		}
		previous = decl.End()
	}
	return rewrites
}

func removeUnusedFunction(c *syntaxContext, fn *ast.FuncDecl, previous token.Pos, targets map[string]*ast.FuncDecl) (sourceRewrite, bool) {
	switch {
	case fn.Doc != nil:
		return sourceRewrite{}, false
	case fn.Body == nil:
		return sourceRewrite{}, false
	case !unreferencedLocalFunction(c, fn):
		return sourceRewrite{}, false
	case functionStillDeclared(c, targets, fn.Name.Name):
		return sourceRewrite{}, false
	}
	start, end := c.offset(previous), c.offset(fn.End())
	if len(bytes.TrimSpace(c.before[start:c.offset(fn.Pos())])) != 0 {
		return sourceRewrite{}, false
	}
	if hasComment(c.before[c.offset(fn.Pos()):end]) || !endsSourceLine(c.before[end:]) {
		return sourceRewrite{}, false
	}
	finding := syntaxRewrite{c.path, posLine(c.positions, fn.Pos()), "unusedfunc", "analyzer unusedfunc"}
	return sourceRewrite{edits: []sourceEdit{{start, end, ""}}, finding: finding}, true
}

func functionStillDeclared(c *syntaxContext, local map[string]*ast.FuncDecl, name string) bool {
	if c.packageReplay != nil {
		return c.targetBindings().pkg.Scope().Lookup(name) != nil
	}
	return local[name] != nil
}

func endsSourceLine(tail []byte) bool {
	line, _, _ := bytes.Cut(tail, []byte("\n"))
	return len(bytes.TrimSpace(line)) == 0
}

func unreferencedLocalFunction(c *syntaxContext, fn *ast.FuncDecl) bool {
	if !privateFunction(c, fn) {
		return false
	}
	bindings := c.localBindings()
	object := bindings.info.Defs[fn.Name]
	if object == nil {
		return false
	}
	return countUses(bindings, object) == 0
}

func privateFunction(c *syntaxContext, fn *ast.FuncDecl) bool {
	name := fn.Name.Name
	switch {
	case fn.Recv != nil:
		return false
	case name == "init":
		return false
	case isMainEntrypoint(c.file, name):
		return false
	case ast.IsExported(name):
		return false
	}
	if c.packageReplay != nil {
		return true
	}
	return c.baseSiblingReference == nil || !c.baseSiblingReference(c.file.Name.Name, name)
}

func isMainEntrypoint(file *ast.File, name string) bool {
	if name != "main" {
		return false
	}
	return file.Name.Name == "main"
}
