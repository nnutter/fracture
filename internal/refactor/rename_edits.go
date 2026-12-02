package refactor

import (
	"go/ast"
	"go/token"
	"go/types"
	"slices"
	"strings"
)

// ApplyLocalRenames replays supported local renames on the before source.
// It preserves bytes outside the renamed identifiers.
func ApplyLocalRenames(change FileChange) ([]byte, []RenameVariable, error) {
	findings, err := Detect(change.Path, change.Before, change.After)
	if err != nil {
		return nil, nil, err
	}
	var candidates []RenameVariable
	for _, finding := range findings {
		if rename, ok := finding.(RenameVariable); ok {
			candidates = append(candidates, rename)
		}
	}
	if len(candidates) == 0 {
		return change.Before, nil, nil
	}

	before, err := bindLocals(change.Path, change.Before)
	if err != nil {
		return nil, nil, err
	}
	after, err := bindLocals(change.Path, change.After)
	if err != nil {
		return nil, nil, err
	}
	var applied []RenameVariable
	var edits []sourceEdit
	for _, rename := range candidates {
		offsets := before.renameOffsets(rename.Function, rename.BeforeName, rename.AfterName, 0)
		target := after.renameOffsets(rename.Function, rename.AfterName, rename.BeforeName, rename.AfterLine)
		if !sameOccurrences(offsets, target) {
			continue
		}
		applied = append(applied, rename)
		for _, offset := range offsets {
			edits = append(edits, sourceEdit{offset, offset + len(rename.BeforeName), rename.AfterName})
		}
	}
	return applySourceEdits(change.Before, edits), applied, nil
}

func sameOccurrences(before, after []int) bool {
	if len(before) == 0 {
		return false
	}
	return len(before) == len(after)
}

func applySourceEdits(source []byte, edits []sourceEdit) []byte {
	if len(edits) == 0 {
		return source
	}
	slices.SortFunc(edits, func(a, b sourceEdit) int { return a.start - b.start })
	var result strings.Builder
	start := 0
	for _, edit := range edits {
		result.Write(source[start:edit.start])
		result.WriteString(edit.replacement)
		start = edit.end
	}
	result.Write(source[start:])
	return []byte(result.String())
}

type sourceEdit struct {
	start, end  int
	replacement string
}

type localBindings struct {
	fset  *token.FileSet
	funcs map[string]*ast.FuncDecl
	info  types.Info
	pkg   *types.Package
}

func (b localBindings) isDeclaration(binding *types.Var, fn *ast.FuncDecl, line int) bool {
	if binding == nil {
		return false
	}
	switch pos := binding.Pos(); {
	case pos < fn.Pos():
		return false
	case pos >= fn.End():
		return false
	case line == 0:
		return true
	default:
		return posLine(b.fset, pos) == line
	}
}

func (b localBindings) renameOffsets(function, name, other string, line int) []int {
	fn := b.funcs[function]
	if fn == nil {
		return nil
	}

	var binding *types.Var
	var offsets []int
	for node := range ast.Preorder(fn) {
		id, ok := node.(*ast.Ident)
		if !ok {
			continue
		}
		if id.Name == other {
			// A rename could capture a reference to this name or be shadowed
			// by a declaration. Leave that case for a more precise analysis.
			return nil
		}
		if id.Name != name {
			continue
		}
		variable := b.variable(id)
		if variable == nil {
			return nil
		}
		switch binding {
		case nil, variable:
		default:
			return nil
		}
		binding = variable
		offsets = append(offsets, b.fset.PositionFor(id.Pos(), false).Offset)
	}

	if !b.isDeclaration(binding, fn, line) {
		return nil
	}
	return offsets
}

func (b localBindings) variable(id *ast.Ident) *types.Var {
	variable, ok := b.info.ObjectOf(id).(*types.Var)
	if !ok {
		return nil
	}
	if variable.IsField() {
		return nil
	}
	parent := variable.Parent()
	if parent == nil {
		return nil
	}
	if b.pkg == nil {
		return nil
	}
	if parent == b.pkg.Scope() {
		return nil
	}
	return variable
}

func bindLocals(path string, source []byte) (localBindings, error) {
	file, fset, err := parseGoFile(path, source)
	if err != nil {
		return localBindings{}, err
	}
	return typeCheckLocals(file, fset), nil
}

func typeCheckLocals(file *ast.File, fset *token.FileSet) localBindings {
	info := types.Info{
		Defs: make(map[*ast.Ident]types.Object),
		Uses: make(map[*ast.Ident]types.Object),
	}
	// This file may reference imports or other files in its package. Retain
	// partial type information and require every edited name to resolve.
	config := types.Config{Error: func(error) {}}
	pkg, _ := config.Check(file.Name.Name, fset, []*ast.File{file}, &info)
	return localBindings{fset: fset, funcs: collectFuncs(file), info: info, pkg: pkg}
}
