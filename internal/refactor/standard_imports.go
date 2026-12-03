package refactor

import (
	"fmt"
	"go/ast"
	"go/importer"
	"go/types"
	"sync"
)

// Resolve only the standard packages used by typed replay. Each source
// snapshot is checked in memory, without loading the checkout's dependencies.
var replayImports = new(standardImports{importer: importer.Default()})

type standardImports struct {
	mu       sync.Mutex
	importer types.Importer
}

func (i *standardImports) Import(path string) (*types.Package, error) {
	switch path {
	case "bytes", "context", "errors", "fmt", "go/types", "io", "io/fs", "maps", "net/http", "reflect", "slices", "sort", "strings", "sync", "sync/atomic", "testing", "time", "unsafe":
		i.mu.Lock()
		defer i.mu.Unlock()
		return i.importer.Import(path)
	default:
		return nil, fmt.Errorf("replay does not resolve import %q", path)
	}
}

func packageFunction(bindings *localBindings, expr ast.Expr, path, name string) bool {
	selector, ok := expr.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	id, ok := selector.X.(*ast.Ident)
	if !ok {
		return false
	}
	pkg, ok := bindings.info.Uses[id].(*types.PkgName)
	if !ok {
		return false
	}
	if pkg.Imported().Path() != path {
		return false
	}
	fn, ok := bindings.info.Uses[selector.Sel].(*types.Func)
	if !ok {
		return false
	}
	return fn.Name() == name
}

func samePackageQualifier(c *syntaxContext, before, after ast.Expr) bool {
	left, ok := before.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	right, ok := after.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	return c.sameNode(left.X, right.X)
}
