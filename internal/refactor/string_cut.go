package refactor

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
)

func replaceStringIndexGuard(c *syntaxContext, before, after *ast.IfStmt) (sourceRewrite, bool) {
	init, call := cutAssignment(c, after, "Cut", 3)
	switch {
	case init == nil:
		return sourceRewrite{}, false
	case call == nil:
		return sourceRewrite{}, false
	}
	original := scalarAssignment(before.Init, token.DEFINE)
	if original == nil {
		return sourceRewrite{}, false
	}
	index := binaryCall(original.Rhs[0])
	if index == nil || !packageFunction(c.localBindings(), index.Fun, "strings", "Index") {
		return sourceRewrite{}, false
	}
	if !validStringIndexGuard(c.localBindings(), before, original, index) {
		return sourceRewrite{}, false
	}
	if !returnsCutBindings(c.targetBindings(), after.Body, init.Lhs[:2]) {
		return sourceRewrite{}, false
	}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, after.Pos()), "stringscut", "analyzer stringscut"}
	return replayStringCut(c, before, after, index, call, finding)
}

func cutAssignment(c *syntaxContext, guard *ast.IfStmt, name string, count int) (*ast.AssignStmt, *ast.CallExpr) {
	init, ok := guard.Init.(*ast.AssignStmt)
	switch {
	case !ok:
		return nil, nil
	case init.Tok != token.DEFINE:
		return nil, nil
	case len(init.Lhs) != count:
		return nil, nil
	}
	call := binaryCall(singleValue(init.Rhs))
	if call == nil || !packageFunction(c.targetBindings(), call.Fun, "strings", name) {
		return nil, nil
	}
	bindings := c.targetBindings()
	last, ok := init.Lhs[count-1].(*ast.Ident)
	if !ok || !identifierUses(bindings, ast.Unparen(guard.Cond), bindings.info.Defs[last]) {
		return nil, nil
	}
	return init, call
}

func validStringIndexGuard(bindings *localBindings, guard *ast.IfStmt, init *ast.AssignStmt, call *ast.CallExpr) bool {
	condition, ok := ast.Unparen(guard.Cond).(*ast.BinaryExpr)
	switch {
	case !ok:
		return false
	case condition.Op != token.GEQ:
		return false
	case !isZeroInteger(bindings, condition.Y):
		return false
	}
	index := bindings.info.Defs[init.Lhs[0].(*ast.Ident)]
	if index == nil || !identifierUses(bindings, ast.Unparen(condition.X), index) {
		return false
	}
	ret := finalReturnWithArity(guard.Body, 2)
	if ret == nil {
		return false
	}
	return hasCutSlices(bindings, ret, index, call)
}

func finalReturnWithArity(body *ast.BlockStmt, arity int) *ast.ReturnStmt {
	if len(body.List) != 1 {
		return nil
	}
	ret, ok := body.List[0].(*ast.ReturnStmt)
	if !ok {
		return nil
	}
	if len(ret.Results) != arity {
		return nil
	}
	return ret
}

func hasCutSlices(bindings *localBindings, ret *ast.ReturnStmt, index types.Object, call *ast.CallExpr) bool {
	first, firstOK := ast.Unparen(ret.Results[0]).(*ast.SliceExpr)
	second, secondOK := ast.Unparen(ret.Results[1]).(*ast.SliceExpr)
	switch {
	case !firstOK:
		return false
	case !secondOK:
		return false
	case first.Low != nil:
		return false
	case second.High != nil:
		return false
	case !sameStableValue(&bindings.info, first.X, call.Args[0]):
		return false
	case !sameStableValue(&bindings.info, second.X, call.Args[0]):
		return false
	}
	return identifierUses(bindings, first.High, index) && cutsAfterSeparator(bindings, second.Low, index, call.Args[1])
}

func cutsAfterSeparator(bindings *localBindings, start ast.Expr, index types.Object, sep ast.Expr) bool {
	sum, ok := ast.Unparen(start).(*ast.BinaryExpr)
	switch {
	case !ok:
		return false
	case sum.Op != token.ADD:
		return false
	case !identifierUses(bindings, sum.X, index):
		return false
	}
	size, delimiter := bindings.info.Types[sum.Y].Value, bindings.info.Types[sep].Value
	switch {
	case size == nil:
		return false
	case delimiter == nil:
		return false
	case delimiter.Kind() != constant.String:
		return false
	}
	return constant.Compare(size, token.EQL, constant.MakeInt64(int64(len(constant.StringVal(delimiter)))))
}

func returnsCutBindings(bindings *localBindings, body *ast.BlockStmt, names []ast.Expr) bool {
	ret := finalReturnWithArity(body, len(names))
	if ret == nil {
		return false
	}
	for i, name := range names {
		id, ok := name.(*ast.Ident)
		if !ok || !identifierUses(bindings, ret.Results[i], bindings.info.Defs[id]) {
			return false
		}
	}
	return true
}

func replayStringCut(c *syntaxContext, before, after *ast.IfStmt, original, target *ast.CallExpr, finding syntaxRewrite) (sourceRewrite, bool) {
	targetBody := new(ast.IfStmt{If: after.Pos(), Body: after.Body})
	if !samePackageQualifier(c, original.Fun, target.Fun) {
		return sourceRewrite{}, false
	}
	kept := []retainedSpan{retainNodes(original.Args[0], target.Args[0]), retainNodes(original.Args[1], target.Args[1])}
	return replaceAroundSpans(c, before.Pos(), before.Body.End(), targetBody, kept, finding)
}

func replaceStringPrefixGuard(c *syntaxContext, before, after *ast.IfStmt) (sourceRewrite, bool) {
	init, call := cutAssignment(c, after, "CutPrefix", 2)
	switch {
	case init == nil:
		return sourceRewrite{}, false
	case call == nil:
		return sourceRewrite{}, false
	case before.Init != nil:
		return sourceRewrite{}, false
	case !returnsCutBindings(c.targetBindings(), after.Body, init.Lhs[:1]):
		return sourceRewrite{}, false
	}
	guard := binaryCall(before.Cond)
	if guard == nil || !isPrefixGuard(c.localBindings(), before.Body, guard) {
		return sourceRewrite{}, false
	}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, after.Pos()), "stringscutprefix", "analyzer stringscutprefix"}
	return replayStringCut(c, before, after, guard, call, finding)
}

func isPrefixGuard(bindings *localBindings, body *ast.BlockStmt, guard *ast.CallExpr) bool {
	ret := finalReturnWithArity(body, 1)
	switch {
	case ret == nil:
		return false
	case !packageFunction(bindings, guard.Fun, "strings", "HasPrefix"):
		return false
	}
	trim := binaryCall(ret.Results[0])
	if trim == nil || !packageFunction(bindings, trim.Fun, "strings", "TrimPrefix") {
		return false
	}
	return sameStableValue(&bindings.info, guard.Args[0], trim.Args[0]) &&
		sameStableValue(&bindings.info, guard.Args[1], trim.Args[1])
}
