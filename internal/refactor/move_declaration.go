package refactor

import (
	"bytes"
	"go/ast"
	"go/token"
	"go/types"
	"path"
)

// MoveDeclaration replays an independent declaration appended to an existing
// file in another package. Both source edits belong to the same finding.
func MoveDeclaration(source, destination FileChange) FileExtraction {
	from := new(syntaxContext{path: source.Path, before: source.Before, after: source.After})
	to := new(syntaxContext{path: destination.Path, before: destination.Before, after: destination.After})
	if !comparableDeclarationMove(from, to) {
		return FileExtraction{}
	}
	target, ok := to.afterFile.Decls[len(to.afterFile.Decls)-1].(*ast.FuncDecl)
	if !ok {
		return FileExtraction{}
	}
	name := target.Name.Name
	base := collectFuncs(from.file)[name]
	switch {
	case base == nil:
		return FileExtraction{}
	case collectFuncs(from.afterFile)[name] != nil:
		return FileExtraction{}
	}
	if !movableFunction(from, to, base, target) || hasSiblingReference(source, from.file.Name.Name, name) {
		return FileExtraction{}
	}
	return replayDeclarationMove(from, to, base, target, "move-declaration", "move declaration")
}

func hasSiblingReference(source FileChange, pkg, name string) bool {
	return source.BaseSiblingReference != nil && source.BaseSiblingReference(pkg, name)
}

func comparableDeclarationMove(from, to *syntaxContext) bool {
	switch {
	case path.Dir(from.path) == path.Dir(to.path):
		return false
	case !comparableMoveFile(from):
		return false
	case !comparableMoveFile(to):
		return false
	default:
		return len(to.afterFile.Decls) == len(to.file.Decls)+1
	}
}

func comparableMoveFile(c *syntaxContext) bool {
	switch {
	case !isUnconstrainedGoFile(c.path):
		return false
	case isTestSource(c.path):
		return false
	case !c.parse() || !c.parseAfter():
		return false
	case c.file.Name.Name != c.afterFile.Name.Name:
		return false
	default:
		return !hasBuildConstraint(c.file) && !hasBuildConstraint(c.afterFile)
	}
}

func movableFunction(from, to *syntaxContext, base, target *ast.FuncDecl) bool {
	switch {
	case base.Recv != nil:
		return false
	case target.Recv != nil:
		return false
	case base.Body == nil:
		return false
	case target.Body == nil:
		return false
	case base.Name.Name == "init":
		return false
	case collectFuncs(to.file)[base.Name.Name] != nil:
		return false
	case !sameMovedFunction(from, to, base, target):
		return false
	}
	before := from.localBindings()
	if len(bindingUses(&before.info, before.info.Defs[base.Name])) != 0 {
		return false
	}
	return usesOnlyLocalNames(&before.info, base) && usesOnlyLocalNames(&to.targetBindings().info, target)
}

func bindingUses(info *types.Info, object types.Object) []*ast.Ident {
	var uses []*ast.Ident
	if object == nil {
		return nil
	}
	for id, binding := range info.Uses {
		if binding == object {
			uses = append(uses, id)
		}
	}
	return uses
}

func usesOnlyLocalNames(info *types.Info, decl ast.Decl) bool {
	for node := range ast.Preorder(decl) {
		id, ok := node.(*ast.Ident)
		switch {
		case !ok:
			continue
		case id.Name == "_":
			continue
		}
		switch object := info.ObjectOf(id); {
		case object == nil:
			return false
		case info.Defs[id] != nil:
			continue
		case object.Parent() == types.Universe:
			continue
		case object.Pos() <= decl.Pos():
			return false
		case object.Pos() >= decl.End():
			return false
		}
	}
	return true
}

func replayDeclarationMove(from, to *syntaxContext, base, target ast.Decl, kind Kind, description string) FileExtraction {
	baseStart, baseEnd := from.offset(base.Pos()), from.offset(base.End())
	sourceGap := from.offset(previousDeclEnd(from.file, base))
	addStart := to.afterOffset(target.Pos())
	addGap := to.afterOffset(previousDeclEnd(to.afterFile, target))
	destinationGap := to.offset(lastDeclEnd(to.file))
	separator := to.after[addGap:addStart]
	if !endsSourceLine(from.before[baseEnd:]) || !endsSourceLine(to.before[destinationGap:]) || !movableDeclarationText(from.before[sourceGap:baseStart], from.before[baseStart:baseEnd], separator) {
		return FileExtraction{}
	}
	finding := syntaxRewrite{to.path, posLine(to.afterPositions, target.Pos()), kind, description}
	return FileExtraction{
		Source:      applySourceEdits(from.before, []sourceEdit{{sourceGap, baseEnd, ""}}),
		Destination: applySourceEdits(to.before, []sourceEdit{{destinationGap, destinationGap, string(separator) + string(from.before[baseStart:baseEnd])}}),
		Finding:     finding,
	}
}

func movableDeclarationText(gap, body, separator []byte) bool {
	switch {
	case len(bytes.TrimSpace(gap)) != 0:
		return false
	case len(bytes.TrimSpace(separator)) != 0:
		return false
	default:
		return !hasComment(body)
	}
}

func lastDeclEnd(file *ast.File) token.Pos {
	if len(file.Decls) == 0 {
		return file.Name.End()
	}
	return file.Decls[len(file.Decls)-1].End()
}
