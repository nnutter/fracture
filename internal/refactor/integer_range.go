package refactor

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
	"slices"
)

func integerRanges(c *syntaxContext, aligned []alignedToken) []sourceRewrite {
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
	case !isNamedIdentifier(target.Key, initial.Lhs[0].(*ast.Ident).Name):
		return sourceRewrite{}, false
	}
	bound := integerLoopBound(c, loop, initial)
	if bound == nil {
		return sourceRewrite{}, false
	}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, target.Pos()), "rangeint", "analyzer rangeint"}
	retained := []retainedSpan{retainNodes(bound, target.X), retainNodes(loop.Body, target.Body)}
	return replaceAroundSpans(c, loop.Pos(), loop.End(), target, retained, finding)
}

func integerLoopBound(c *syntaxContext, loop *ast.ForStmt, initial *ast.AssignStmt) ast.Expr {
	condition, index := countedIndex(c.localBindings(), loop, initial)
	if condition == nil {
		return nil
	}
	if !stableIntegerBound(c, condition.Y) || loopVariableMayChange(c.localBindings(), loop.Body, index) {
		return nil
	}
	return condition.Y
}

func countedIndex(bindings *localBindings, loop *ast.ForStmt, initial *ast.AssignStmt) (*ast.BinaryExpr, types.Object) {
	index := bindings.info.Defs[initial.Lhs[0].(*ast.Ident)]
	condition, compared := ast.Unparen(loop.Cond).(*ast.BinaryExpr)
	post, incremented := loop.Post.(*ast.IncDecStmt)
	switch {
	case index == nil:
		return nil, nil
	case !compared:
		return nil, nil
	case !incremented:
		return nil, nil
	case !startsAtIntZero(bindings, initial, index):
		return nil, nil
	case condition.Op != token.LSS:
		return nil, nil
	case post.Tok != token.INC:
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
	return !loopVariableMayChange(bindings, c.file, variable)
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

// An integer range evaluates its bound once and controls the next index
// independently of assignments made by the loop body.
func loopVariableMayChange(bindings *localBindings, tree ast.Node, variable types.Object) bool {
	uses := func(expr ast.Expr) bool { return identifierUses(bindings, ast.Unparen(expr), variable) }
	for node := range ast.Preorder(tree) {
		if loopMutation(node, uses) {
			return true
		}
	}
	return false
}

func loopMutation(node ast.Node, uses func(ast.Expr) bool) bool {
	switch expr := node.(type) {
	case *ast.AssignStmt:
		return slices.ContainsFunc(expr.Lhs, uses)
	case *ast.IncDecStmt:
		return uses(expr.X)
	case *ast.UnaryExpr:
		return expr.Op == token.AND && uses(expr.X)
	case *ast.RangeStmt:
		return uses(expr.Key) || uses(expr.Value)
	default:
		return false
	}
}
