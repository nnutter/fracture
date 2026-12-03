package refactor

import "go/ast"

type signatureCall struct {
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
	var calls []signatureCall
	for call, updated := range alignedNodes[*ast.CallExpr](c, aligned) {
		if !identifierUses(base, call.Fun, oldFunc) {
			continue
		}
		if !identifierUses(target, updated.Fun, newFunc) {
			return nil, false
		}
		calls = append(calls, signatureCall{call, updated})
	}
	if len(calls) != countUses(base, oldFunc) {
		return nil, false
	}
	return calls, len(calls) == countUses(target, newFunc)
}
