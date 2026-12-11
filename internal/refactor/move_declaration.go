package refactor

import (
	"bytes"
	"go/ast"
	"go/format"
	"go/token"
	"go/types"
	"path"
)

// DeclarationMove identifies the binding that moved between the packages.
type DeclarationMove struct {
	FileExtraction
	Name string
}

// MoveDeclaration replays an independent declaration appended to an existing
// file in another package. Both source edits belong to the same finding.
func MoveDeclaration(source, destination FileChange) DeclarationMove {
	imports := acquireImportCache()
	defer releaseImportCache(imports)
	from := new(syntaxContext{path: source.Path, before: source.Before, after: source.After, imports: imports})
	to := new(syntaxContext{path: destination.Path, before: destination.Before, after: destination.After, baseDeclares: destination.BaseDeclares, imports: imports})
	if !comparableDeclarationMove(from, to) {
		return DeclarationMove{}
	}
	target := to.afterFile.Decls[len(to.afterFile.Decls)-1]
	switch decl := target.(type) {
	case *ast.FuncDecl:
		return moveFunction(from, to, source, decl)
	case *ast.GenDecl:
		return moveType(from, to, source, decl)
	default:
		return DeclarationMove{}
	}
}

func comparableDeclarationMove(from, to *syntaxContext) bool {
	if path.Dir(from.path) == path.Dir(to.path) {
		return false
	}
	if !comparableMoveFile(from) || !comparableMoveFile(to) {
		return false
	}
	return len(to.afterFile.Decls) == len(to.file.Decls)+1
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

func moveFunction(from, to *syntaxContext, source FileChange, target *ast.FuncDecl) DeclarationMove {
	name := target.Name.Name
	base := collectFuncs(from.file)[name]
	switch {
	case base == nil:
		return DeclarationMove{}
	case collectFuncs(from.afterFile)[name] != nil:
		return DeclarationMove{}
	case collectFuncs(to.file)[name] != nil:
		return DeclarationMove{}
	case !movableFunction(from, to, base, target):
		return DeclarationMove{}
	case !movableBinding(from, to, source, base, base.Name, target):
		return DeclarationMove{}
	}
	text := from.before[from.offset(base.Pos()):from.offset(base.End())]
	return DeclarationMove{replayDeclarationMove(from, to, base, target, text, "move-declaration", "move declaration"), name}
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
	default:
		return sameMovedFunction(from, to, base, target)
	}
}

func moveType(from, to *syntaxContext, source FileChange, target *ast.GenDecl) DeclarationMove {
	spec := singleTypeSpec(target)
	if spec == nil {
		return DeclarationMove{}
	}
	name := spec.Name.Name
	base, original := namedTypeDeclaration(from.file, name)
	switch {
	case base == nil:
		return DeclarationMove{}
	case original == nil:
		return DeclarationMove{}
	}
	if !noTypeDeclaration(from.afterFile, name) || !noTypeDeclaration(to.file, name) {
		return DeclarationMove{}
	}
	if initializerShape(original.Type) != initializerShape(spec.Type) {
		return DeclarationMove{}
	}
	if original.Assign.IsValid() != spec.Assign.IsValid() || !movableBinding(from, to, source, base, original.Name, target) {
		return DeclarationMove{}
	}
	text, err := format.Source(from.before[from.offset(base.Pos()):from.offset(base.End())])
	if err != nil {
		return DeclarationMove{}
	}
	return DeclarationMove{replayDeclarationMove(from, to, base, target, text, "move-type", "move type"), name}
}

func singleTypeSpec(decl *ast.GenDecl) *ast.TypeSpec {
	switch {
	case decl.Tok != token.TYPE:
		return nil
	case len(decl.Specs) != 1:
		return nil
	case decl.Lparen.IsValid():
		return nil
	}
	spec, ok := decl.Specs[0].(*ast.TypeSpec)
	switch {
	case !ok:
		return nil
	case spec.TypeParams != nil:
		return nil
	}
	return spec
}

func namedTypeDeclaration(file *ast.File, name string) (*ast.GenDecl, *ast.TypeSpec) {
	for _, node := range file.Decls {
		if decl, ok := node.(*ast.GenDecl); ok {
			if spec := singleTypeSpec(decl); isNamedTypeSpec(spec, name) {
				return decl, spec
			}
		}
	}
	return nil, nil
}

func isNamedTypeSpec(spec *ast.TypeSpec, name string) bool {
	if spec == nil {
		return false
	}
	return spec.Name.Name == name
}

func noTypeDeclaration(file *ast.File, name string) bool {
	for _, node := range file.Decls {
		decl, ok := node.(*ast.GenDecl)
		switch {
		case !ok:
			continue
		case decl.Tok != token.TYPE:
			continue
		}
		for _, entry := range decl.Specs {
			if spec, _ := entry.(*ast.TypeSpec); isNamedTypeSpec(spec, name) {
				return false
			}
		}
	}
	return true
}

func movableBinding(from, to *syntaxContext, source FileChange, base ast.Decl, name *ast.Ident, target ast.Decl) bool {
	if to.baseDeclares != nil && to.baseDeclares(to.file.Name.Name, name.Name) {
		return false
	}
	before := from.localBindings()
	if countUses(before, before.info.Defs[name]) != 0 {
		return false
	}
	if source.BaseSiblingReference != nil && source.BaseSiblingReference(from.file.Name.Name, name.Name) {
		return false
	}
	return usesOnlyLocalNames(&before.info, base) && usesOnlyLocalNames(&to.targetBindings().info, target)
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

func replayDeclarationMove(from, to *syntaxContext, base, target ast.Decl, text []byte, kind Kind, description string) FileExtraction {
	baseStart, baseEnd := from.offset(base.Pos()), from.offset(base.End())
	sourceGap := from.offset(previousDeclEnd(from.file, base))
	addStart := to.afterOffset(target.Pos())
	addGap := to.afterOffset(previousDeclEnd(to.afterFile, target))
	destinationGap := to.offset(lastDeclEnd(to.file))
	separator := to.after[addGap:addStart]
	switch {
	case !endsSourceLine(from.before[baseEnd:]):
		return FileExtraction{}
	case !endsSourceLine(to.before[destinationGap:]):
		return FileExtraction{}
	case len(bytes.TrimSpace(from.before[sourceGap:baseStart])) != 0:
		return FileExtraction{}
	case len(bytes.TrimSpace(separator)) != 0:
		return FileExtraction{}
	case hasComment(text):
		return FileExtraction{}
	}
	finding := syntaxRewrite{to.path, posLine(to.afterPositions, target.Pos()), kind, description}
	return FileExtraction{
		Source:      applySourceEdits(from.before, []sourceEdit{{sourceGap, baseEnd, ""}}),
		Destination: applySourceEdits(to.before, []sourceEdit{{destinationGap, destinationGap, string(separator) + string(text)}}),
		Finding:     finding,
	}
}

func lastDeclEnd(file *ast.File) token.Pos {
	if len(file.Decls) == 0 {
		return file.Name.End()
	}
	return file.Decls[len(file.Decls)-1].End()
}
