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
)

// A package rename can move the whole directory only if the old directory
// contains just the moved file and no base imports point at it.
func canMovePackage(repo *git.Repository, base *object.Tree, source, destination string, module baseModule) bool {
	dir := path.Dir(source)
	relative, ok := repositoryRelativePath(module.dir, dir)
	switch {
	case module.path == "":
		return false
	case !ok:
		return false
	}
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
	return !importsPackage(repo, base, path.Join(module.path, relative))
}

func repositoryRelativePath(root, dir string) (string, bool) {
	if root == "." {
		return dir, dir != "."
	}
	return strings.CutPrefix(dir, root+"/")
}

func importsPackage(repo *git.Repository, base *object.Tree, importPath string) bool {
	files := base.Files()
	defer files.Close()
	for {
		file, err := files.Next()
		switch {
		case errors.Is(err, io.EOF):
			return false
		case err != nil:
			return true
		case !isGoFile(file.Name):
			continue
		case !isStagedFile(file.Mode):
			continue
		}
		source, err := readStagedBlob(repo, file.Hash)
		switch {
		case err != nil:
			return true
		case importsPath(file.Name, source, importPath):
			return true
		}
	}
}

func importsPath(name string, source []byte, importPath string) bool {
	file, err := parser.ParseFile(token.NewFileSet(), name, source, parser.ImportsOnly|parser.SkipObjectResolution)
	if err != nil {
		return true
	}
	for _, spec := range file.Imports {
		actual, err := strconv.Unquote(spec.Path.Value)
		switch {
		case err != nil:
			return true
		case actual == importPath:
			return true
		}
	}
	return false
}
