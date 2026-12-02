package gitchange

import (
	"path"
	"strings"

	"github.com/go-git/go-git/v6"
	"github.com/go-git/go-git/v6/plumbing/object"
	"golang.org/x/mod/module"

	"github.com/nnutter/fracture/internal/refactor"
)

func baseImportFiles(repo *git.Repository, base *object.Tree, context baseModule, importPath string) []refactor.PackageFile {
	dir, ok := moduleImportDir(context, importPath)
	if !ok {
		return nil
	}
	owner, err := baseModuleForDir(repo, base, dir)
	switch {
	case err != nil:
		return nil
	case owner != context:
		return nil
	}
	tree := base
	if dir != "." {
		tree, err = base.Tree(dir)
		if err != nil {
			return nil
		}
	}
	return packageSources(repo, tree)
}

func moduleImportDir(context baseModule, importPath string) (string, bool) {
	switch {
	case context.path == "":
		return "", false
	case module.CheckImportPath(importPath) != nil:
		return "", false
	}
	if importPath == context.path {
		return context.dir, true
	}
	relative, ok := strings.CutPrefix(importPath, context.path+"/")
	if !ok {
		return "", false
	}
	return path.Join(context.dir, relative), true
}

func packageSources(repo *git.Repository, tree *object.Tree) []refactor.PackageFile {
	var files []refactor.PackageFile
	for _, entry := range tree.Entries {
		if !packageSource(entry.Name) {
			continue
		}
		if !isStagedFile(entry.Mode) {
			return nil
		}
		source, err := readStagedBlob(repo, entry.Hash)
		if err != nil {
			return nil
		}
		files = append(files, refactor.PackageFile{Name: entry.Name, Source: source})
	}
	return files
}

func packageSource(name string) bool {
	return isGoFile(name) && !strings.HasSuffix(name, "_test.go") && !strings.HasPrefix(name, "_") && !strings.HasPrefix(name, ".")
}
