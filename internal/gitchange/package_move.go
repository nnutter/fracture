package gitchange

import (
	"errors"
	"go/parser"
	"go/token"
	"io"
	"path"
	"strconv"
	"strings"

	"github.com/go-git/go-git/v6"
	"github.com/go-git/go-git/v6/plumbing/filemode"
	"github.com/go-git/go-git/v6/plumbing/object"

	"github.com/nnutter/fracture/internal/refactor"
)

// A package rename moves a directory containing only the relocated file.
func canMovePackage(base *object.Tree, source, destination string) bool {
	dir := path.Dir(source)
	target, err := treeEntry(base, path.Dir(destination))
	switch {
	case err != nil:
		return false
	case target.Mode != filemode.Empty:
		return false
	}
	tree, err := base.Tree(dir)
	switch {
	case err != nil:
		return false
	case len(tree.Entries) != 1:
		return false
	case tree.Entries[0].Name != path.Base(source):
		return false
	}
	return true
}

func repositoryRelativePath(root, dir string) (string, bool) {
	if root == "." {
		return dir, dir != "."
	}
	return strings.CutPrefix(dir, root+"/")
}

func baseImporters(repo *git.Repository, base *object.Tree, importPath string) ([]refactor.PackageFile, bool) {
	files := base.Files()
	defer files.Close()
	var importers []refactor.PackageFile
	for {
		file, err := files.Next()
		switch {
		case errors.Is(err, io.EOF):
			return importers, true
		case err != nil:
			return nil, false
		case !isGoFile(file.Name):
			continue
		case !isStagedFile(file.Mode):
			continue
		}
		source, err := readStagedBlob(repo, file.Hash)
		if err != nil {
			return nil, false
		}
		imports, ok := importsPath(file.Name, source, importPath)
		if !ok {
			return nil, false
		}
		if imports {
			importers = append(importers, refactor.PackageFile{Name: file.Name, Source: source})
		}
	}
}

func importsPath(name string, source []byte, importPath string) (bool, bool) {
	file, err := parser.ParseFile(token.NewFileSet(), name, source, parser.ImportsOnly|parser.SkipObjectResolution)
	if err != nil {
		return false, false
	}
	for _, spec := range file.Imports {
		actual, err := strconv.Unquote(spec.Path.Value)
		switch {
		case err != nil:
			return false, false
		case actual == importPath:
			return true, true
		}
	}
	return false, true
}
