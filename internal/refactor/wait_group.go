package refactor

import (
	"go/ast"
	"go/constant"
	"go/token"
	"go/types"
)

func waitGroupLaunches(c *syntaxContext, aligned []alignedToken) []sourceRewrite {
	if !c.usesGoVersion("go1.25") {
		return nil
	}
	var rewrites []sourceRewrite
	for before, after := range alignedBlocks(c, aligned) {
		if len(before.List) != len(after.List)+1 {
			continue
		}
		for i, target := range after.List {
			if rewrite, ok := replaceWaitGroupLaunch(c, before.List[i], before.List[i+1], target); ok {
				rewrites = append(rewrites, rewrite)
			}
		}
	}
	return rewrites
}

func replaceWaitGroupLaunch(c *syntaxContext, add, launch, target ast.Stmt) (sourceRewrite, bool) {
	original := statementCall(add)
	updated := statementCall(target)
	switch {
	case original == nil:
		return sourceRewrite{}, false
	case updated == nil:
		return sourceRewrite{}, false
	case !fixedArity(original, 1):
		return sourceRewrite{}, false
	case !fixedArity(updated, 1):
		return sourceRewrite{}, false
	}
	return replayWaitGroup(c, original, updated, launch)
}

func statementCall(stmt ast.Stmt) *ast.CallExpr {
	expr, ok := stmt.(*ast.ExprStmt)
	if !ok {
		return nil
	}
	call, _ := expr.X.(*ast.CallExpr)
	return call
}

func replayWaitGroup(c *syntaxContext, base, target *ast.CallExpr, launch ast.Stmt) (sourceRewrite, bool) {
	group, variable := waitGroupIncrement(c, base)
	receiver := methodCall(c.targetBindings(), target, "sync", "WaitGroup", "Go", 1)
	switch {
	case group == nil:
		return sourceRewrite{}, false
	case receiver == nil:
		return sourceRewrite{}, false
	case !c.sameNode(group, receiver):
		return sourceRewrite{}, false
	}
	worker, ok := target.Args[0].(*ast.FuncLit)
	if !ok || !isPlainWorker(worker) {
		return sourceRewrite{}, false
	}
	work := waitGroupWork(c.localBindings(), launch, variable)
	if !work.start.IsValid() {
		return sourceRewrite{}, false
	}
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, target.Pos()), "waitgroupgo", "analyzer waitgroupgo"}
	spans := []retainedSpan{
		retainNodes(group, receiver),
		{work, syntaxSpan{worker.Body.Lbrace + 1, worker.Body.End()}},
	}
	return replaceAroundSpans(c, base.Pos(), launch.End(), target, spans, finding)
}

func waitGroupIncrement(c *syntaxContext, base *ast.CallExpr) (*ast.Ident, types.Object) {
	bindings := c.localBindings()
	group, ok := methodCall(bindings, base, "sync", "WaitGroup", "Add", 1).(*ast.Ident)
	if !ok {
		return nil, nil
	}
	value := bindings.info.Types[base.Args[0]].Value
	switch {
	case value == nil:
		return nil, nil
	case !constant.Compare(value, token.EQL, constant.MakeInt64(1)):
		return nil, nil
	}
	variable := bindings.variable(group)
	if variable == nil || variableMayChange(bindings, c.file, variable) {
		return nil, nil
	}
	return group, variable
}

func isPlainWorker(worker *ast.FuncLit) bool {
	if worker.Type.Results != nil {
		return false
	}
	return len(worker.Type.Params.List) == 0
}

func waitGroupWork(bindings *localBindings, launch ast.Stmt, group types.Object) syntaxSpan {
	stmt, ok := launch.(*ast.GoStmt)
	if !ok || !fixedArity(stmt.Call, 0) {
		return syntaxSpan{}
	}
	worker, ok := stmt.Call.Fun.(*ast.FuncLit)
	switch {
	case !ok:
		return syntaxSpan{}
	case !isPlainWorker(worker):
		return syntaxSpan{}
	case len(worker.Body.List) == 0:
		return syntaxSpan{}
	}
	deferStmt, ok := worker.Body.List[0].(*ast.DeferStmt)
	if !ok {
		return syntaxSpan{}
	}
	receiver := methodCall(bindings, deferStmt.Call, "sync", "WaitGroup", "Done", 0)
	if !identifierUses(bindings, receiver, group) {
		return syntaxSpan{}
	}
	return syntaxSpan{deferStmt.End(), worker.Body.End()}
}
