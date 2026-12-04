package gitchange

import (
	"fmt"
	"path"
	"sync"

	"github.com/go-git/go-git/v6"
	"github.com/go-git/go-git/v6/plumbing/filemode"
	"github.com/go-git/go-git/v6/plumbing/object"
	"golang.org/x/mod/modfile"

	"github.com/nnutter/fracture/internal/refactor"
)

func setBaseContext(repo *git.Repository, base *object.Tree, changes []Change) error {
	type packageContext struct {
		module baseModule
		names  basePackageNames
		load   func() []refactor.PackageFile
	}
	packages := make(map[string]packageContext)
	for i := range changes {
		change := &changes[i]
		source := &change.Source
		if len(source.Before) == 0 {
			continue
		}
		dir := path.Dir(source.Path)
		pkg, found := packages[dir]
		if !found {
			module, err := baseModuleForDir(repo, base, dir)
			if err != nil {
				return err
			}
			pkg = packageContext{module, basePackageLookup(repo, base, dir), sync.OnceValue(func() []refactor.PackageFile {
				return baseDirectorySources(repo, base, dir, isGoFile)
			})}
			packages[dir] = pkg
		}
		if change.DeletedGo {
			change.CanMovePackageTo = func(destination string) bool {
				return canMovePackage(repo, base, source.Path, destination, pkg.module)
			}
		}
		source.ModuleGoVersion = pkg.module.version
		source.BaseImport = func(importPath string) []refactor.PackageFile {
			return baseImportFiles(repo, base, pkg.module, importPath)
		}
		source.BasePackage = pkg.load
		source.BaseDeclares = pkg.names.declares
		filename := path.Base(source.Path)
		source.BaseSiblingReference = func(packageName, name string) bool {
			return pkg.names.siblingReference(filename, packageName, name)
		}
	}
	return nil
}

type baseModule struct {
	dir, path, version string
}

func baseModuleForDir(repo *git.Repository, base *object.Tree, dir string) (baseModule, error) {
	for {
		name := path.Join(dir, "go.mod")
		entry, err := treeEntry(base, name)
		if err != nil {
			return baseModule{}, fmt.Errorf("find %q in base snapshot: %w", name, err)
		}
		if entry.Mode != filemode.Empty {
			return readBaseModule(repo, entry, name)
		}
		if dir == "." {
			return baseModule{}, nil
		}
		dir = path.Dir(dir)
	}
}

func readBaseModule(repo *git.Repository, entry object.TreeEntry, name string) (baseModule, error) {
	if !isStagedFile(entry.Mode) {
		return baseModule{}, nil
	}
	data, err := readStagedBlob(repo, entry.Hash)
	if err != nil {
		return baseModule{}, fmt.Errorf("read %q in base snapshot: %w", name, err)
	}
	module, err := modfile.ParseLax(name, data, nil)
	if err != nil {
		// Other matchers can still use the source when its version is unknown.
		return baseModule{}, nil
	}
	context := baseModule{dir: path.Dir(name)}
	if module.Module != nil {
		context.path = module.Module.Mod.Path
	}
	if module.Go != nil {
		context.version = "go" + module.Go.Version
	}
	return context, nil
}
