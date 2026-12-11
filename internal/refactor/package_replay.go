package refactor

import (
	"bytes"
	"go/ast"
	"go/token"
	"go/types"
	"maps"
	"path"
	"slices"
)

type packageReplay struct {
	files map[string]*syntaxContext
}

// ReplayPackage replays supported refactors that need bindings from siblings.
// The changes must belong to one directory in the base snapshot.
func ReplayPackage(changes []FileChange) (map[string][]byte, []Refactoring) {
	imports := acquireImportCache()
	defer releaseImportCache(imports)
	pkg := loadPackageReplay(changes, imports)
	if pkg == nil {
		return nil, nil
	}
	edits := make(map[string][]sourceEdit)
	var findings []Refactoring
	for _, change := range changes {
		c := pkg.files[change.Path]
		if c == nil || bytes.Equal(c.before, c.after) {
			continue
		}
		for _, match := range [...]structuralMatcher{unusedFunctions, unusedParameters, reorderedParameters, renamedInterfaceMethods, renamedFunctions, inlineReturnCalls} {
			for _, rewrite := range match(c, c.tokenAlignment()) {
				if acceptPackageRewrite(edits, rewrite) {
					findings = append(findings, rewrite.finding)
				}
			}
		}
	}
	sources := make(map[string][]byte, len(edits))
	for name, file := range pkg.files {
		if fileEdits := edits[name]; len(fileEdits) != 0 {
			sources[name] = applySourceEdits(file.before, fileEdits)
		}
	}
	sortRefactorings(findings)
	return sources, findings
}

func acceptPackageRewrite(edits map[string][]sourceEdit, rewrite sourceRewrite) bool {
	files := maps.Clone(rewrite.siblingEdits)
	if files == nil {
		files = make(map[string][]sourceEdit)
	}
	files[rewrite.finding.file] = rewrite.edits
	for path, candidates := range files {
		for _, candidate := range candidates {
			if slices.ContainsFunc(edits[path], candidate.overlaps) {
				return false
			}
		}
	}
	for path, candidates := range files {
		edits[path] = append(edits[path], candidates...)
	}
	return true
}

func loadPackageReplay(changes []FileChange, imports *importCache) *packageReplay {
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
		pkg.files[name] = new(syntaxContext{path: name, before: source.Source, after: source.Source, packageReplay: pkg, imports: imports})
	}
	for _, change := range changes {
		c := pkg.files[change.Path]
		if c == nil {
			return nil
		}
		c.after = change.After
	}
	if !pkg.bind(newSnapshotImports(imports, first.BaseImport)) {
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
