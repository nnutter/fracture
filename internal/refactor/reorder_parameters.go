package refactor

import (
	"go/ast"
	"slices"
)

func reorderedParameters(c *syntaxContext, aligned []alignedToken) []sourceRewrite {
	targets := collectFuncs(c.afterFile)
	var rewrites []sourceRewrite
	for name, fn := range collectFuncs(c.file) {
		after := targets[name]
		if after == nil || !privateFunction(c, fn) {
			continue
		}
		if rewrite, ok := reorderParameters(c, aligned, fn, after); ok {
			rewrites = append(rewrites, rewrite)
		}
	}
	return rewrites
}

func reorderParameters(c *syntaxContext, aligned []alignedToken, before, after *ast.FuncDecl) (sourceRewrite, bool) {
	base, baseOK := namedParameters(before)
	target, targetOK := namedParameters(after)
	switch {
	case !baseOK:
		return sourceRewrite{}, false
	case !targetOK:
		return sourceRewrite{}, false
	case len(base) == 0:
		return sourceRewrite{}, false
	case len(target) == 0:
		return sourceRewrite{}, false
	}
	order := parameterOrder(c, base, target)
	if len(order) == 0 {
		return sourceRewrite{}, false
	}
	params, ok := reorderParameterEdits(c, base, target, order)
	if !ok {
		return sourceRewrite{}, false
	}
	kind, description := parameterOrderFinding(order)
	finding := syntaxRewrite{c.path, posLine(c.afterPositions, after.Pos()), kind, description}
	rewrite := sourceRewrite{edits: params, finding: finding}
	if !reorderCallEdits(c, aligned, before, after, order, &rewrite) {
		return sourceRewrite{}, false
	}
	return rewrite, true
}

func parameterOrder(c *syntaxContext, base, target []namedParameter) []int {
	if len(base) != len(target) {
		return nil
	}
	order := make([]int, len(base))
	for i, param := range target {
		if param.name.Name == "_" {
			return nil
		}
		index := slices.IndexFunc(base, func(candidate namedParameter) bool {
			return sameParameter(c, candidate, param)
		})
		if index < 0 {
			return nil
		}
		order[i] = index
	}
	for i, original := range order {
		if i != original {
			return order
		}
	}
	return nil
}

func reorderParameterEdits(c *syntaxContext, base, target []namedParameter, order []int) ([]sourceEdit, bool) {
	var edits []sourceEdit
	for slot, original := range order {
		if slot == original {
			continue
		}
		a, b := base[slot].field, base[original].field
		if !singleNamedFields(a, b, target[slot].field) {
			return nil, false
		}
		edits = append(edits, replaceListSlot(c, a, b))
	}
	return edits, plainReorderedSlots(c, edits)
}

func singleNamedFields(fields ...*ast.Field) bool {
	for _, field := range fields {
		if len(field.Names) != 1 {
			return false
		}
	}
	return true
}

func reorderCallEdits(c *syntaxContext, aligned []alignedToken, before, after *ast.FuncDecl, order []int, rewrite *sourceRewrite) bool {
	calls, ok := signatureCalls(c, aligned, before, after)
	if !ok {
		return false
	}
	for _, call := range calls {
		edits, ok := reorderCallArguments(call.file, call.base, call.target, order)
		if !ok || !plainReorderedSlots(call.file, edits) {
			return false
		}
		rewrite.addEdits(c.path, call.file.path, edits...)
	}
	return true
}

func reorderCallArguments(c *syntaxContext, call, updated *ast.CallExpr, order []int) ([]sourceEdit, bool) {
	switch {
	case !fixedArity(call, len(order)) || !fixedArity(updated, len(order)):
		return nil, false
	case !matchesReorderedArguments(c, call.Args, updated.Args, order):
		return nil, false
	}
	var edits []sourceEdit
	for slot, original := range order {
		if !discardableArgument(c.localBindings(), call.Args[slot]) {
			return nil, false
		}
		if slot != original {
			edits = append(edits, replaceListSlot(c, call.Args[slot], call.Args[original]))
		}
	}
	return edits, true
}

func matchesReorderedArguments(c *syntaxContext, base, target []ast.Expr, order []int) bool {
	var inOrder, unmoved, sameSlots int
	for slot, original := range order {
		if slot == original {
			continue
		}
		sameSlots++
		if c.sameNode(base[original], target[slot]) {
			inOrder++
		}
		if c.sameNode(base[slot], target[slot]) {
			unmoved++
		}
	}
	if inOrder == sameSlots {
		return true
	}
	return inOrder > unmoved
}

func replaceListSlot(c *syntaxContext, slot, original ast.Node) sourceEdit {
	start, end := c.offset(original.Pos()), c.offset(original.End())
	return sourceEdit{c.offset(slot.Pos()), c.offset(slot.End()), string(c.before[start:end])}
}

func plainReorderedSlots(c *syntaxContext, edits []sourceEdit) bool {
	for _, edit := range edits {
		if hasComment(c.before[edit.start:edit.end]) {
			return false
		}
	}
	return true
}

func parameterOrderFinding(order []int) (Kind, string) {
	for slot, original := range order {
		if slot == original {
			continue
		}
		if isAdjacentSwap(order, slot, original) {
			return "move-parameter-left", "move parameter left"
		}
		break
	}
	return "reorder-parameters", "reorder parameters"
}

func isAdjacentSwap(order []int, slot, original int) bool {
	switch {
	case original != slot+1:
		return false
	case order[original] != slot:
		return false
	default:
		return unchangedParameterSuffix(order, original+1)
	}
}

func unchangedParameterSuffix(order []int, start int) bool {
	for i := start; i < len(order); i++ {
		if order[i] != i {
			return false
		}
	}
	return true
}
