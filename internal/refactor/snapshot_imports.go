package refactor

import (
	"fmt"
	"go/ast"
	"go/build/constraint"
	"go/parser"
	"go/token"
	"go/types"
)

type snapshotImports struct {
	load     func(string) []PackageFile
	packages map[string]*types.Package
}

func newSnapshotImports(load func(string) []PackageFile) types.Importer {
	if load == nil {
		return replayImports
	}
	return new(snapshotImports{load, make(map[string]*types.Package)})
}

func (i *snapshotImports) Import(path string) (*types.Package, error) {
	if pkg, err := replayImports.Import(path); err == nil {
		return pkg, nil
	}
	if pkg, known := i.packages[path]; known {
		if pkg == nil {
			return nil, fmt.Errorf("cannot resolve base import %q", path)
		}
		return pkg, nil
	}
	// Mark the package unresolved while checking it to break import cycles.
	i.packages[path] = nil
	set := token.NewFileSet()
	files := parsePackageSources(set, i.load(path))
	if len(files) == 0 {
		return nil, fmt.Errorf("no usable base sources for %q", path)
	}
	config := types.Config{Importer: i, IgnoreFuncBodies: true, DisableUnusedImportCheck: true}
	pkg, err := config.Check(path, set, files, nil)
	if err != nil {
		return nil, err
	}
	i.packages[path] = pkg
	return pkg, nil
}

func parsePackageSources(set *token.FileSet, sources []PackageFile) []*ast.File {
	var files []*ast.File
	for _, source := range sources {
		file, err := parser.ParseFile(set, source.Name, source.Source, parser.ParseComments|parser.SkipObjectResolution)
		if err != nil || hasBuildConstraint(file) {
			return nil
		}
		files = append(files, file)
	}
	return files
}

func hasBuildConstraint(file *ast.File) bool {
	for _, group := range file.Comments {
		if group.Pos() >= file.Package {
			break
		}
		for _, comment := range group.List {
			if constraint.IsGoBuild(comment.Text) || constraint.IsPlusBuild(comment.Text) {
				return true
			}
		}
	}
	return false
}
