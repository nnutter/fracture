package gitchange

import (
	"go/ast"
	"go/parser"
	"go/token"
	"sync"

	"github.com/go-git/go-git/v6"
	"github.com/go-git/go-git/v6/plumbing/object"
)

// basePackageLookup loads package declarations on demand, once per directory.
// Include build-tagged files so a name shadowed in any build stays unsafe.
func basePackageLookup(repo *git.Repository, base *object.Tree, dir string) func(string, string) bool {
	load := sync.OnceValues(func() (map[string]map[string]bool, error) {
		tree := base
		if dir != "." {
			var err error
			tree, err = base.Tree(dir)
			if err != nil {
				return nil, err
			}
		}
		return packageNames(repo, tree)
	})
	return func(packageName, name string) bool {
		names, err := load()
		if err != nil {
			return true
		}
		return names[packageName][name]
	}
}

func packageNames(repo *git.Repository, tree *object.Tree) (map[string]map[string]bool, error) {
	names := make(map[string]map[string]bool)
	fset := token.NewFileSet()
	for _, entry := range tree.Entries {
		if !isGoFile(entry.Name) {
			continue
		}
		if !isStagedFile(entry.Mode) {
			continue
		}
		source, err := readStagedBlob(repo, entry.Hash)
		if err != nil {
			return nil, err
		}
		file, err := parser.ParseFile(fset, entry.Name, source, parser.SkipObjectResolution)
		if err != nil {
			return nil, err
		}
		pkg := file.Name.Name
		if names[pkg] == nil {
			names[pkg] = make(map[string]bool)
		}
		addPackageNames(names[pkg], file)
	}
	return names, nil
}

func addPackageNames(names map[string]bool, file *ast.File) {
	for _, decl := range file.Decls {
		switch d := decl.(type) {
		case *ast.FuncDecl:
			if d.Recv == nil {
				names[d.Name.Name] = true
			}
		case *ast.GenDecl:
			for _, spec := range d.Specs {
				switch s := spec.(type) {
				case *ast.TypeSpec:
					names[s.Name.Name] = true
				case *ast.ValueSpec:
					for _, id := range s.Names {
						names[id.Name] = true
					}
				}
			}
		}
	}
}
