package refactor

import (
	"go/ast"
	"go/token"
	"go/types"
)

func typedAtomics(c *syntaxContext, aligned []alignedToken) []sourceRewrite {
	if !c.usesGoVersion("go1.19") {
		return nil
	}
	var rewrites []sourceRewrite
	for before, after := range alignedNodes[*ast.ValueSpec](c, aligned) {
		migration := matchAtomicStorage(c, before, after)
		if migration == nil {
			continue
		}
		if rewrite, ok := replayAtomicStorage(c, aligned, before, after, migration); ok {
			rewrites = append(rewrites, rewrite)
		}
	}
	return rewrites
}

type atomicStorage struct {
	before, after *types.Var
	typeName      string
}

func matchAtomicStorage(c *syntaxContext, before, after *ast.ValueSpec) *atomicStorage {
	id, target := uninitializedVariable(before), uninitializedVariable(after)
	switch {
	case id == nil:
		return nil
	case target == nil:
		return nil
	case id.Name != target.Name:
		return nil
	}
	old, _ := c.localBindings().info.Defs[id].(*types.Var)
	updated, _ := c.targetBindings().info.Defs[target].(*types.Var)
	switch {
	case old == nil:
		return nil
	case updated == nil:
		return nil
	}
	name := atomicTypeName(old.Type())
	if name == "" || !isNamedType(updated.Type(), "sync/atomic", name) {
		return nil
	}
	if c.atomicStorageMayEscape(old) {
		return nil
	}
	return new(atomicStorage{old, updated, name})
}

func uninitializedVariable(spec *ast.ValueSpec) *ast.Ident {
	switch {
	case len(spec.Names) != 1:
		return nil
	case len(spec.Values) != 0:
		return nil
	case spec.Type == nil:
		return nil
	default:
		return spec.Names[0]
	}
}

func atomicTypeName(typ types.Type) string {
	switch typ {
	case types.Typ[types.Int32]:
		return "Int32"
	case types.Typ[types.Int64]:
		return "Int64"
	case types.Typ[types.Uint32]:
		return "Uint32"
	case types.Typ[types.Uint64]:
		return "Uint64"
	case types.Typ[types.Uintptr]:
		return "Uintptr"
	default:
		return ""
	}
}

func replayAtomicStorage(c *syntaxContext, aligned []alignedToken, before, after *ast.ValueSpec, storage *atomicStorage) (sourceRewrite, bool) {
	typeEdit, ok := replaceSyntax(c, before.Type, after.Type)
	if !ok {
		return sourceRewrite{}, false
	}
	edits := []sourceEdit{typeEdit}
	var matched int
	for call, target := range alignedNodes[*ast.CallExpr](c, aligned) {
		if callEdits := atomicCallEdits(c, call, target, storage); len(callEdits) != 0 {
			edits = append(edits, callEdits...)
			matched++
		}
	}
	switch {
	case matched == 0:
		return sourceRewrite{}, false
	case matched != countUses(c.localBindings(), storage.before):
		return sourceRewrite{}, false
	}
	line := posLine(c.afterPositions, after.Pos())
	return sourceRewrite{edits: edits, finding: syntaxRewrite{c.path, line, "atomictypes", "analyzer atomictypes"}}, true
}

func atomicCallEdits(c *syntaxContext, before, after *ast.CallExpr, storage *atomicStorage) []sourceEdit {
	receiver := atomicAddress(before)
	method, ok := after.Fun.(*ast.SelectorExpr)
	switch {
	case receiver == nil:
		return nil
	case !ok:
		return nil
	case c.localBindings().info.Uses[receiver] != storage.before:
		return nil
	case !identifierUses(c.targetBindings(), method.X, storage.after):
		return nil
	case len(before.Args)-1 != len(after.Args):
		return nil
	case !packageFunction(c.localBindings(), before.Fun, "sync/atomic", method.Sel.Name+storage.typeName):
		return nil
	}
	return atomicReceiverEdits(c, before, after, receiver)
}

func atomicAddress(call *ast.CallExpr) *ast.Ident {
	if len(call.Args) == 0 {
		return nil
	}
	addr, ok := call.Args[0].(*ast.UnaryExpr)
	switch {
	case !ok:
		return nil
	case addr.Op != token.AND:
		return nil
	}
	id, _ := addr.X.(*ast.Ident)
	return id
}

func atomicReceiverEdits(c *syntaxContext, before, after *ast.CallExpr, receiver *ast.Ident) []sourceEdit {
	start, recvStart := c.offset(before.Pos()), c.offset(receiver.Pos())
	recvEnd, end := c.offset(receiver.End()), c.offset(before.End())
	if len(before.Args) > 1 {
		end = c.offset(before.Args[1].Pos())
	}
	suffix := c.after[c.afterOffset(after.Fun.(*ast.SelectorExpr).X.End()):callOperandOffset(c, after)]
	if hasComment(c.before[start:recvStart]) || hasComment(c.before[recvEnd:end]) {
		return nil
	}
	if hasComment(suffix) {
		return nil
	}
	return []sourceEdit{{start: start, end: recvStart}, {recvEnd, end, string(suffix)}}
}

func callOperandOffset(c *syntaxContext, call *ast.CallExpr) int {
	if len(call.Args) == 0 {
		return c.afterOffset(call.End())
	}
	return c.afterOffset(call.Args[0].Pos())
}

func isNamedType(typ types.Type, path, name string) bool {
	named, ok := types.Unalias(typ).(*types.Named)
	if !ok {
		return false
	}
	obj := named.Obj()
	switch {
	case obj.Name() != name:
		return false
	case obj.Pkg() == nil:
		return false
	default:
		return obj.Pkg().Path() == path
	}
}

func identifierUses(bindings *localBindings, expr ast.Expr, object types.Object) bool {
	id, ok := expr.(*ast.Ident)
	if !ok {
		return false
	}
	return bindings.info.Uses[id] == object
}

func countUses(bindings *localBindings, object types.Object) int {
	var count int
	for _, used := range bindings.info.Uses {
		if used == object {
			count++
		}
	}
	return count
}
