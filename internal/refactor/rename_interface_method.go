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
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, to.Pos()), "rename-interface-method", "rename interface method"}
	rewrite := sourceRewrite{finding: finding}
	if !addDeclarationRename(c, from, to, &rewrite) {
		return sourceRewrite{}, false
	}
	oldMethods := implementingMethods(c.localBindings(), oldMethod, oldInterface)
	newMethods := implementingMethods(c.targetBindings(), newMethod, newInterface)
	if !addImplementationRenames(c, aligned, oldMethods, newMethods, &rewrite) {
		return sourceRewrite{}, false
	}
	return rewrite, true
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

func addImplementationRenames(c *syntaxContext, aligned []alignedToken, before, after map[types.Object]bool, rewrite *sourceRewrite) bool {
	if len(before) != len(after) {
		return false
	}
	var matched int
	for file, alignment := range c.replayFiles(aligned) {
		count, ok := addFileMethodRenames(file, alignment, before, after, rewrite)
		if !ok {
			return false
		}
		matched += count
	}
	return matched == len(before)
}

func addFileMethodRenames(c *syntaxContext, aligned []alignedToken, before, after map[types.Object]bool, rewrite *sourceRewrite) (int, bool) {
	base, target := c.localBindings(), c.targetBindings()
	var matched int
	for from, to := range alignedNodes[*ast.FuncDecl](c, aligned) {
		if !before[base.info.Defs[from.Name]] {
			continue
		}
		if !after[target.info.Defs[to.Name]] || !sameFunctionSignature(c, from, to) {
			return 0, false
		}
		if !addDeclarationRename(c, from.Name, to.Name, rewrite) {
			return 0, false
		}
		matched++
	}
	return matched, true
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
