package refactor

import (
	"go/ast"
	"go/types"
)

func inlineReturnCalls(c *syntaxContext, aligned []alignedToken) []sourceRewrite {
	var rewrites []sourceRewrite
	for before, after := range alignedBlocks(c, aligned) {
		if rewrite, ok := inlineReturnCall(c, finalReturn(before), finalReturn(after)); ok {
			rewrites = append(rewrites, rewrite)
		}
	}
	return rewrites
}

func inlineReturnCall(c *syntaxContext, before, after *ast.ReturnStmt) (sourceRewrite, bool) {
	switch {
	case before == nil:
		return sourceRewrite{}, false
	case after == nil:
		return sourceRewrite{}, false
	}
	call := unaryCall(before.Results[0])
	target, ok := after.Results[0].(*ast.BinaryExpr)
	switch {
	case call == nil:
		return sourceRewrite{}, false
	case !ok:
		return sourceRewrite{}, false
	}
	donor, parameter, directive := inlineDonor(c.localBindings(), call)
	if donor == nil || !canSubstituteArgument(c.localBindings(), call, donor, parameter) {
		return sourceRewrite{}, false
	}
	use := parameterInBinary(c.localBindings(), donor, target, parameter)
	if use == nil {
		return sourceRewrite{}, false
	}
	kind, description := Kind("inline"), "analyzer inline"
	if !directive {
		if !inlineOperandsMatch(call.Args[0], donor, use, target) {
			return sourceRewrite{}, false
		}
		kind, description = "inline-call", "inline call"
	}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, target.Pos()), kind, description}
	return replayInlineExpression(c, call, donor, use, finding)
}

func inlineDonor(bindings *localBindings, call *ast.CallExpr) (*ast.BinaryExpr, *types.Var, bool) {
	name, ok := call.Fun.(*ast.Ident)
	if !ok {
		return nil, nil, false
	}
	fn := bindings.funcs[name.Name]
	if fn == nil {
		return nil, nil, false
	}
	param := inlineParameter(bindings, fn)
	if param == nil || !identifierUses(bindings, name, bindings.info.Defs[fn.Name]) {
		return nil, nil, false
	}
	ret := soleReturn(fn.Body)
	switch {
	case ret == nil:
		return nil, nil, false
	case len(ret.Results) != 1:
		return nil, nil, false
	}
	expr, _ := ret.Results[0].(*ast.BinaryExpr)
	return expr, param, hasInlineDirective(fn.Doc)
}

func inlineParameter(bindings *localBindings, fn *ast.FuncDecl) *types.Var {
	switch {
	case fn.Body == nil:
		return nil
	}
	object, ok := bindings.info.Defs[fn.Name].(*types.Func)
	if !ok {
		return nil
	}
	sig := object.Signature()
	switch {
	case sig.Variadic():
		return nil
	case sig.Params().Len() != 1:
		return nil
	default:
		return sig.Params().At(0)
	}
}

func hasInlineDirective(doc *ast.CommentGroup) bool {
	if doc == nil {
		return false
	}
	for _, comment := range doc.List {
		if comment.Text == "//go:fix inline" {
			return true
		}
	}
	return false
}

func canSubstituteArgument(bindings *localBindings, call *ast.CallExpr, donor *ast.BinaryExpr, parameter *types.Var) bool {
	arg := call.Args[0]
	id, ok := arg.(*ast.Ident)
	if !ok {
		return false
	}
	if _, ok := bindings.info.Uses[id].(*types.Var); !ok {
		// Substitution of a constant can introduce compile-time overflow
		// or division by zero where the call used runtime arithmetic.
		return false
	}
	if !types.Identical(bindings.info.TypeOf(arg), parameter.Type()) {
		return false
	}
	return types.Identical(bindings.info.TypeOf(call), bindings.info.TypeOf(donor))
}

func parameterInBinary(bindings *localBindings, donor, target *ast.BinaryExpr, parameter *types.Var) ast.Expr {
	if donor.Op != target.Op {
		return nil
	}
	if identifierUses(bindings, donor.X, parameter) && sameLiteralKind(donor.Y, target.Y) {
		return donor.X
	}
	if identifierUses(bindings, donor.Y, parameter) && sameLiteralKind(donor.X, target.X) {
		return donor.Y
	}
	return nil
}

func sameLiteralKind(left, right ast.Expr) bool {
	before, ok := left.(*ast.BasicLit)
	after, matched := right.(*ast.BasicLit)
	switch {
	case !ok:
		return false
	case !matched:
		return false
	default:
		return before.Kind == after.Kind
	}
}

// An ordinary call has no directive to anchor the match. Require one
// unchanged operand so edits to the other operand can remain in the diff.
func inlineOperandsMatch(arg ast.Expr, donor *ast.BinaryExpr, use ast.Expr, target *ast.BinaryExpr) bool {
	donorLiteral, targetLiteral, targetArg := donor.Y, target.Y, target.X
	if use == donor.Y {
		donorLiteral, targetLiteral, targetArg = donor.X, target.X, target.Y
	}
	if hashExprOf(arg, nil) == hashExprOf(targetArg, nil) {
		return true
	}
	return hashExprOf(donorLiteral, nil) == hashExprOf(targetLiteral, nil)
}

func replayInlineExpression(c *syntaxContext, call *ast.CallExpr, donor, use ast.Expr, finding syntaxRewrite) (sourceRewrite, bool) {
	start, end := c.offset(call.Pos()), c.offset(call.End())
	donorSource := c.before
	if c.packageReplay != nil {
		donorPath := c.positions.File(donor.Pos()).Name()
		if donorPath == c.path {
			return sourceRewrite{}, false
		}
		donorFile := c.packageReplay.files[donorPath]
		if donorFile == nil {
			return sourceRewrite{}, false
		}
		donorSource = donorFile.before
	}
	prefix := donorSource[c.offset(donor.Pos()):c.offset(use.Pos())]
	suffix := donorSource[c.offset(use.End()):c.offset(donor.End())]
	return replaceOperandWrapper(c, start, end, call.Args, prefix, suffix, finding)
}
