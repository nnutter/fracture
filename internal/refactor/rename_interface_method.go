package refactor

import (
	"go/ast"
	"go/types"
)

func renamedInterfaceMethods(c *syntaxContext, aligned []alignedToken) []sourceRewrite {
	var rewrites []sourceRewrite
	for before, after := range alignedNodes[*ast.Field](c, aligned) {
		if !singleNamedFields(before, after) || !c.sameNode(before.Type, after.Type) {
			continue
		}
		if rewrite, ok := renameInterfaceMethod(c, aligned, before.Names[0], after.Names[0]); ok {
			rewrites = append(rewrites, rewrite)
		}
	}
	return rewrites
}

func renameInterfaceMethod(c *syntaxContext, aligned []alignedToken, from, to *ast.Ident) (sourceRewrite, bool) {
	switch {
	case from.Name == to.Name:
		return sourceRewrite{}, false
	case ast.IsExported(from.Name), ast.IsExported(to.Name):
		return sourceRewrite{}, false
	}
	oldMethod, oldInterface := explicitInterfaceMethod(c.localBindings(), from)
	newMethod, newInterface := explicitInterfaceMethod(c.targetBindings(), to)
	switch {
	case oldInterface == nil:
		return sourceRewrite{}, false
	case newInterface == nil:
		return sourceRewrite{}, false
	case renameInSibling(c, from.Name, to.Name):
		return sourceRewrite{}, false
	}
	edits, ok := declaredRenameEdits(c, from, to)
	if !ok {
		return sourceRewrite{}, false
	}
	methods, ok := renamedImplementations(c, aligned, oldMethod, newMethod, oldInterface, newInterface)
	if !ok {
		return sourceRewrite{}, false
	}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, to.Pos()), "rename-interface-method", "rename interface method"}
	return sourceRewrite{edits: append(edits, methods...), finding: finding}, true
}

func explicitInterfaceMethod(bindings *localBindings, id *ast.Ident) (*types.Func, *types.Interface) {
	method, ok := bindings.info.Defs[id].(*types.Func)
	if !ok {
		return nil, nil
	}
	receiver := method.Signature().Recv()
	if receiver == nil {
		return nil, nil
	}
	iface, _ := receiver.Type().Underlying().(*types.Interface)
	return method, iface
}

func renamedImplementations(c *syntaxContext, aligned []alignedToken, old, updated *types.Func, before, after *types.Interface) ([]sourceEdit, bool) {
	base, target := c.localBindings(), c.targetBindings()
	oldMethods := implementingMethods(base, old, before)
	newMethods := implementingMethods(target, updated, after)
	if len(oldMethods) != len(newMethods) {
		return nil, false
	}
	var edits []sourceEdit
	var matched int
	for from, to := range alignedNodes[*ast.FuncDecl](c, aligned) {
		if !oldMethods[base.info.Defs[from.Name]] {
			continue
		}
		if !newMethods[target.info.Defs[to.Name]] || !sameFunctionSignature(c, from, to) {
			return nil, false
		}
		next, ok := declaredRenameEdits(c, from.Name, to.Name)
		if !ok {
			return nil, false
		}
		edits = append(edits, next...)
		matched++
	}
	return edits, matched == len(oldMethods)
}

// Include methods reached through embedding and through pointer method sets.
func implementingMethods(bindings *localBindings, method *types.Func, iface *types.Interface) map[types.Object]bool {
	methods := make(map[types.Object]bool)
	scope := bindings.pkg.Scope()
	for _, name := range scope.Names() {
		decl, ok := scope.Lookup(name).(*types.TypeName)
		if !ok || types.IsInterface(decl.Type()) {
			continue
		}
		for _, receiver := range []types.Type{decl.Type(), types.NewPointer(decl.Type())} {
			if !types.Implements(receiver, iface) {
				continue
			}
			member, _, _ := types.LookupFieldOrMethod(receiver, false, method.Pkg(), method.Name())
			methods[member] = true
		}
	}
	return methods
}
