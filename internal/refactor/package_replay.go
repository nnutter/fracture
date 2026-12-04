package refactor

import (
	"bytes"
	"go/ast"
	"go/token"
	"go/types"
	"path"
)

type packageReplay struct {
	files map[string]*syntaxContext
}

// ReplayPackage replays supported refactors that need bindings from siblings.
// The changes must belong to one directory in the base snapshot.
func ReplayPackage(changes []FileChange) (map[string][]byte, []Refactoring) {
	pkg := loadPackageReplay(changes)
	if pkg == nil {
		return nil, nil
	}
	sources := make(map[string][]byte)
	var findings []Refactoring
	for _, change := range changes {
		c := pkg.files[change.Path]
		if c == nil || bytes.Equal(c.before, c.after) {
			continue
		}
		var edits []sourceEdit
		_, aligned := alignTokens(scanSource(c.path, c.before), scanSource(c.path, c.after))
		for _, match := range [...]structuralMatcher{unusedFunctions, inlineReturnCalls} {
			for _, rewrite := range match(c, aligned) {
				edits, findings = addRewrite(edits, findings, rewrite)
			}
		}
		if len(edits) != 0 {
			sources[c.path] = applySourceEdits(c.before, edits)
		}
	}
	sortRefactorings(findings)
	return sources, findings
}

func loadPackageReplay(changes []FileChange) *packageReplay {
	if len(changes) == 0 {
		return nil
	}
	first := changes[0]
	if first.BasePackage == nil {
		return nil
	}
	sources := first.BasePackage()
	if len(sources) < 2 {
		return nil
	}
	dir := path.Dir(first.Path)
	pkg := new(packageReplay{files: make(map[string]*syntaxContext)})
	for _, source := range sources {
		name := path.Join(dir, source.Name)
		pkg.files[name] = new(syntaxContext{path: name, before: source.Source, after: source.Source, packageReplay: pkg})
	}
	for _, change := range changes {
		c := pkg.files[change.Path]
		if c == nil {
			return nil
		}
		c.after = change.After
	}
	if !pkg.bind(newSnapshotImports(first.BaseImport)) {
		return nil
	}
	return pkg
}

func (p *packageReplay) bind(imports types.Importer) bool {
	base, target := token.NewFileSet(), token.NewFileSet()
	var beforeFiles, afterFiles []*ast.File
	for _, c := range p.files {
		if !parsePackagePair(c, base, target) {
			return false
		}
		beforeFiles = append(beforeFiles, c.file)
		afterFiles = append(afterFiles, c.afterFile)
	}
	before, err := typeCheckFiles(beforeFiles, base, imports)
	if err != nil {
		return false
	}
	after, err := typeCheckFiles(afterFiles, target, imports)
	if err != nil {
		return false
	}
	for _, c := range p.files {
		c.bindings, c.afterBindings = &before, &after
	}
	return true
}

func parsePackagePair(c *syntaxContext, base, target *token.FileSet) bool {
	if !isUnconstrainedGoFile(c.path) || isTestSource(c.path) {
		return false
	}
	left := parsePackageSources(base, []PackageFile{{Name: c.path, Source: c.before}})
	right := parsePackageSources(target, []PackageFile{{Name: c.path, Source: c.after}})
	switch {
	case len(left) != 1:
		return false
	case len(right) != 1:
		return false
	case left[0].Name.Name != right[0].Name.Name:
		return false
	}
	c.file, c.positions = left[0], base
	c.afterFile, c.afterPositions = right[0], target
	return true
}
