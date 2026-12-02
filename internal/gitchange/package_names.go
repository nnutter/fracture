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
type basePackageNames struct {
	declares         func(string, string) bool
	siblingReference func(string, string, string) bool
}

func basePackageLookup(repo *git.Repository, base *object.Tree, dir string) basePackageNames {
	load := sync.OnceValues(func() (map[string]*ast.File, error) {
		tree := base
		if dir != "." {
			var err error
			tree, err = base.Tree(dir)
			if err != nil {
				return nil, err
			}
		}
		return baseGoFiles(repo, tree)
	})
	names := sync.OnceValue(func() map[string]map[string]bool {
		files, err := load()
		if err != nil {
			return nil
		}
		result := make(map[string]map[string]bool)
		for _, file := range files {
			pkg := file.Name.Name
			if result[pkg] == nil {
				result[pkg] = make(map[string]bool)
			}
			addPackageNames(result[pkg], file)
		}
		return result
	})
	return basePackageNames{
		declares: func(pkg, name string) bool {
			result := names()
			if result == nil {
				return true
			}
			return result[pkg][name]
		},
		siblingReference: func(filename, pkg, name string) bool {
			files, err := load()
			return err != nil || mentionsInSibling(files, filename, pkg, name)
		},
	}
}

func mentionsInSibling(files map[string]*ast.File, filename, pkg, name string) bool {
	for fileName, file := range files {
		switch {
		case fileName == filename:
			continue
		case file.Name.Name != pkg:
			continue
		}
		for node := range ast.Preorder(file) {
			id, ok := node.(*ast.Ident)
			if !ok {
				continue
			}
			if id.Name == name {
				return true
			}
		}
	}
	return false
}

func baseGoFiles(repo *git.Repository, tree *object.Tree) (map[string]*ast.File, error) {
	files := make(map[string]*ast.File)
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
		files[entry.Name] = file
	}
	return files, nil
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
