package refactor

import (
	"go/ast"
	"go/types"
)

type signatureCall struct {
	file         *syntaxContext
	base, target *ast.CallExpr
}

// Match direct uses on both sides before replaying a signature change. A
// function value or an unmatched call can keep the old signature in use.
func signatureCalls(c *syntaxContext, aligned []alignedToken, before, after *ast.FuncDecl) ([]signatureCall, bool) {
	base, target := c.localBindings(), c.targetBindings()
	oldFunc, newFunc := base.info.Defs[before.Name], target.info.Defs[after.Name]
	switch {
	case oldFunc == nil:
		return nil, false
	case newFunc == nil:
		return nil, false
	}
	calls, ok := callsInFile(c, aligned, oldFunc, newFunc)
	if !ok {
		return nil, false
	}
	if c.packageReplay != nil {
		for name, file := range c.packageReplay.files {
			if name == c.path {
				continue
			}
			sibling, ok := callsInFile(file, file.tokenAlignment(), oldFunc, newFunc)
			if !ok {
				return nil, false
			}
			calls = append(calls, sibling...)
		}
	}
	if len(calls) != countUses(base, oldFunc) {
		return nil, false
	}
	return calls, len(calls) == countUses(target, newFunc)
}

func callsInFile(c *syntaxContext, aligned []alignedToken, oldFunc, newFunc types.Object) ([]signatureCall, bool) {
	var calls []signatureCall
	for call, updated := range alignedNodes[*ast.CallExpr](c, aligned) {
		if !identifierUses(c.localBindings(), call.Fun, oldFunc) {
			continue
		}
		if !identifierUses(c.targetBindings(), updated.Fun, newFunc) {
			return nil, false
		}
		calls = append(calls, signatureCall{c, call, updated})
	}
	return calls, true
}
