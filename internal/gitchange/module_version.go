package gitchange

import (
	"fmt"
	"path"

	"github.com/go-git/go-git/v6"
	"github.com/go-git/go-git/v6/plumbing/filemode"
	"github.com/go-git/go-git/v6/plumbing/object"
	"golang.org/x/mod/modfile"
)

func setBaseContext(repo *git.Repository, base *object.Tree, changes []Change) error {
	type packageContext struct {
		version string
		names   basePackageNames
	}
	packages := make(map[string]packageContext)
	for i := range changes {
		source := &changes[i].Source
		if len(source.Before) == 0 {
			continue
		}
		dir := path.Dir(source.Path)
		pkg, found := packages[dir]
		if !found {
			version, err := moduleGoVersion(repo, base, dir)
			if err != nil {
				return err
			}
			pkg = packageContext{version, basePackageLookup(repo, base, dir)}
			packages[dir] = pkg
		}
		source.ModuleGoVersion = pkg.version
		source.BaseDeclares = pkg.names.declares
		filename := path.Base(source.Path)
		source.BaseSiblingReference = func(packageName, name string) bool {
			return pkg.names.siblingReference(filename, packageName, name)
		}
	}
	return nil
}

func moduleGoVersion(repo *git.Repository, base *object.Tree, dir string) (string, error) {
	for {
		name := path.Join(dir, "go.mod")
		entry, err := treeEntry(base, name)
		if err != nil {
			return "", fmt.Errorf("find %q in base snapshot: %w", name, err)
		}
		if entry.Mode != filemode.Empty {
			return readModuleGoVersion(repo, entry, name)
		}
		if dir == "." {
			return "", nil
		}
		dir = path.Dir(dir)
	}
}

func readModuleGoVersion(repo *git.Repository, entry object.TreeEntry, name string) (string, error) {
	if !isStagedFile(entry.Mode) {
		return "", nil
	}
	data, err := readStagedBlob(repo, entry.Hash)
	if err != nil {
		return "", fmt.Errorf("read %q in base snapshot: %w", name, err)
	}
	module, err := modfile.ParseLax(name, data, nil)
	if err != nil {
		// Other matchers can still use the source when its version is unknown.
		return "", nil
	}
	if module.Go == nil {
		return "", nil
	}
	return "go" + module.Go.Version, nil
}
