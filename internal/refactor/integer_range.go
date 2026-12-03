package refactor

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
)

func countedLoopRanges(c *syntaxContext, aligned []alignedToken) []sourceRewrite {
	if !c.usesGoVersion("go1.22") {
		return nil
	}
	var rewrites []sourceRewrite
	for before, after := range alignedNodes[ast.Stmt](c, aligned) {
		loop, ok := before.(*ast.ForStmt)
		if !ok {
			continue
		}
		target, ok := after.(*ast.RangeStmt)
		if !ok {
			continue
		}
		if rewrite, ok := integerRange(c, loop, target); ok {
			rewrites = append(rewrites, rewrite)
		} else if rewrite, ok := backwardSliceRange(c, loop, target); ok {
			rewrites = append(rewrites, rewrite)
		} else if rewrite, ok := tupleVariablesRange(c, loop, target); ok {
			rewrites = append(rewrites, rewrite)
		}
	}
	return rewrites
}

func integerRange(c *syntaxContext, loop *ast.ForStmt, target *ast.RangeStmt) (sourceRewrite, bool) {
	initial := scalarAssignment(loop.Init, token.DEFINE)
	switch {
	case initial == nil:
		return sourceRewrite{}, false
	case target.Tok != token.DEFINE:
		return sourceRewrite{}, false
	case target.Value != nil:
		return sourceRewrite{}, false
	}
	bound, index := integerLoopBound(c, loop, initial)
	switch {
	case bound == nil:
		return sourceRewrite{}, false
	case index == nil:
		return sourceRewrite{}, false
	case !isNamedIdentifier(target.Key, index.Name()):
		return sourceRewrite{}, false
	}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, target.Pos()), "rangeint", "analyzer rangeint"}
	retained := []retainedSpan{retainNodes(bound, target.X), retainNodes(loop.Body, target.Body)}
	return replaceAroundSpans(c, loop.Pos(), loop.End(), target, retained, finding)
}

func integerLoopBound(c *syntaxContext, loop *ast.ForStmt, initial *ast.AssignStmt) (ast.Expr, types.Object) {
	bindings := c.localBindings()
	condition, index := countedIndex(bindings, loop, initial, token.LSS, token.INC)
	switch {
	case condition == nil:
		return nil, nil
	case index == nil:
		return nil, nil
	case !startsAtIntZero(bindings, initial, index):
		return nil, nil
	case !stableIntegerBound(c, condition.Y):
		return nil, nil
	case variableMayChange(bindings, loop.Body, index):
		return nil, nil
	}
	return condition.Y, index
}

func countedIndex(bindings *localBindings, loop *ast.ForStmt, initial *ast.AssignStmt, compare, update token.Token) (*ast.BinaryExpr, types.Object) {
	id, ok := initial.Lhs[0].(*ast.Ident)
	if !ok {
		return nil, nil
	}
	index := bindings.info.Defs[id]
	condition, compared := ast.Unparen(loop.Cond).(*ast.BinaryExpr)
	post, stepped := loop.Post.(*ast.IncDecStmt)
	switch {
	case index == nil:
		return nil, nil
	case !compared:
		return nil, nil
	case !stepped:
		return nil, nil
	case condition.Op != compare:
		return nil, nil
	case post.Tok != update:
		return nil, nil
	case !identifierUses(bindings, ast.Unparen(condition.X), index):
		return nil, nil
	case !identifierUses(bindings, ast.Unparen(post.X), index):
		return nil, nil
	}
	return condition, index
}

func startsAtIntZero(bindings *localBindings, initial *ast.AssignStmt, index types.Object) bool {
	value := bindings.info.Types[initial.Rhs[0]].Value
	switch {
	case value == nil:
		return false
	case value.Kind() != constant.Int:
		return false
	case !types.Identical(index.Type(), types.Typ[types.Int]):
		return false
	}
	return constant.Sign(value) == 0
}

func stableIntegerBound(c *syntaxContext, bound ast.Expr) bool {
	bindings := c.localBindings()
	value := bindings.info.Types[bound]
	if !types.Identical(types.Default(value.Type), types.Typ[types.Int]) {
		return false
	}
	if value.Value != nil {
		return constantRangeHasIntIndex(c, bound)
	}
	id, ok := ast.Unparen(bound).(*ast.Ident)
	if !ok {
		return false
	}
	variable := bindings.variable(id)
	if variable == nil {
		return false
	}
	return !variableMayChange(bindings, c.file, variable)
}

// A comparison can convert an untyped constant to int. Range must
// infer int from the bound on its own to preserve the loop index type.
func constantRangeHasIntIndex(c *syntaxContext, bound ast.Expr) bool {
	info := types.Info{Types: make(map[ast.Expr]types.TypeAndValue)}
	if err := types.CheckExpr(c.positions, c.localBindings().pkg, bound.Pos(), bound, &info); err != nil {
		return false
	}
	return types.Identical(types.Default(info.TypeOf(bound)), types.Typ[types.Int])
}
