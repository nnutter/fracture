package refactor

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
)

func sliceContainsLoops(c *syntaxContext, aligned []alignedToken) []sourceRewrite {
	var rewrites []sourceRewrite
	for base, target := range alignedBlocks(c, aligned) {
		if rewrite, ok := replaceSliceContains(c, base, target); ok {
			rewrites = append(rewrites, rewrite)
		}
	}
	return rewrites
}

func replaceSliceContains(c *syntaxContext, base, target *ast.BlockStmt) (sourceRewrite, bool) {
	if len(base.List) < 2 {
		return sourceRewrite{}, false
	}
	loop, ok := base.List[len(base.List)-2].(*ast.RangeStmt)
	if !ok {
		return sourceRewrite{}, false
	}
	ret := finalReturn(target)
	if ret == nil {
		return sourceRewrite{}, false
	}
	call := binaryCall(ret.Results[0])
	if call == nil || !packageFunction(c.targetBindings(), call.Fun, "slices", "Contains") {
		return sourceRewrite{}, false
	}
	needle := sliceContainsNeedle(c.localBindings(), loop, base.List[len(base.List)-1])
	if needle == nil {
		return sourceRewrite{}, false
	}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, ret.Pos()), "slicescontains", "analyzer slicescontains"}
	retained := []retainedSpan{retainNodes(loop.X, call.Args[0]), retainNodes(needle, call.Args[1])}
	rewrite, ok := replaceAroundSpans(c, loop.Pos(), base.List[len(base.List)-1].End(), ret, retained, finding)
	if !ok {
		return sourceRewrite{}, false
	}
	return withRequiredImport(c, rewrite, "slices", call, loop.Pos())
}

func sliceContainsNeedle(bindings *localBindings, loop *ast.RangeStmt, last ast.Stmt) *ast.Ident {
	switch {
	case loop.Tok != token.DEFINE:
		return nil
	case !identNamed(loop.Key, "_"):
		return nil
	case len(loop.Body.List) != 1:
		return nil
	case sliceType(&bindings.info, loop.X) == nil:
		return nil
	case !returnsBoolean(bindings, last, false):
		return nil
	}
	guard := sliceSearchGuard(bindings, loop.Body.List[0])
	if guard == nil {
		return nil
	}
	return sliceEqualityNeedle(bindings, loop.Value, guard.Cond)
}

func sliceSearchGuard(bindings *localBindings, stmt ast.Stmt) *ast.IfStmt {
	guard, ok := stmt.(*ast.IfStmt)
	switch {
	case !ok:
		return nil
	case guard.Init != nil:
		return nil
	case guard.Else != nil:
		return nil
	case len(guard.Body.List) != 1:
		return nil
	case !returnsBoolean(bindings, guard.Body.List[0], true):
		return nil
	}
	return guard
}

func sliceEqualityNeedle(bindings *localBindings, value, condition ast.Expr) *ast.Ident {
	element, ok := value.(*ast.Ident)
	if !ok {
		return nil
	}
	comparison, ok := ast.Unparen(condition).(*ast.BinaryExpr)
	switch {
	case !ok:
		return nil
	case comparison.Op != token.EQL:
		return nil
	}
	object := bindings.info.Defs[element]
	for _, operands := range [][2]ast.Expr{{comparison.X, comparison.Y}, {comparison.Y, comparison.X}} {
		needle, ok := ast.Unparen(operands[1]).(*ast.Ident)
		if !ok || !identifierUses(bindings, operands[0], object) {
			continue
		}
		variable := bindings.variable(needle)
		if isPriorLocal(variable, element.Pos()) {
			return needle
		}
	}
	return nil
}

func returnsBoolean(bindings *localBindings, stmt ast.Stmt, want bool) bool {
	ret, ok := stmt.(*ast.ReturnStmt)
	switch {
	case !ok:
		return false
	case len(ret.Results) != 1:
		return false
	}
	value := bindings.info.Types[ret.Results[0]].Value
	switch {
	case value == nil:
		return false
	case value.Kind() != constant.Bool:
		return false
	default:
		return constant.BoolVal(value) == want
	}
}

func isPriorLocal(variable *types.Var, pos token.Pos) bool {
	switch {
	case variable == nil:
		return false
	case variable.Pos() >= pos:
		return false
	case variable.Pkg() == nil:
		return false
	}
	return variable.Parent() != variable.Pkg().Scope()
}
