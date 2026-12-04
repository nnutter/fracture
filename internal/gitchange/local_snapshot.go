package gitchange

import (
	"cmp"
	"context"
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/go-git/go-git/v6"
	"github.com/go-git/go-git/v6/plumbing"
	"github.com/go-git/go-git/v6/plumbing/filemode"
	"github.com/go-git/go-git/v6/plumbing/format/config"
	"github.com/go-git/go-git/v6/plumbing/format/index"
	"github.com/go-git/go-git/v6/plumbing/object"
	"github.com/go-git/go-git/v6/storage/memory"
)

// LocalSnapshot compares the index or working directory with the selected base.
// A nil commit means HEAD for staged changes and the index for unstaged changes.
func LocalSnapshot(ctx context.Context, repo *git.Repository, commit *object.Commit, staged bool) ([]Change, error) {
	repo, err := withActiveIndex(repo)
	if err != nil {
		return nil, err
	}
	idx, err := repo.Storer.Index()
	if err != nil {
		return nil, err
	}
	entries, err := stagedEntriesByName(idx)
	if err != nil {
		return nil, err
	}
	cfg, err := repo.Config()
	if err != nil {
		return nil, err
	}
	indexTree, err := snapshotIndexTree(entries, cfg.Extensions.ObjectFormat)
	if err != nil {
		return nil, err
	}
	base, err := localBase(repo, indexTree, commit, staged)
	if err != nil {
		return nil, err
	}
	if staged {
		return treeSnapshot(ctx, repo, base, indexTree)
	}
	return worktreeSnapshot(ctx, repo, base, indexTree, entries, cfg.Core.FileMode)
}

func localBase(repo *git.Repository, indexTree *object.Tree, commit *object.Commit, staged bool) (*object.Tree, error) {
	switch {
	case commit != nil:
		return commit.Tree()
	case staged:
		head, err := loadHead(repo)
		if err != nil {
			return nil, err
		}
		return commitTree(head)
	default:
		return indexTree, nil
	}
}

func worktreeSnapshot(ctx context.Context, repo *git.Repository, base, indexTree *object.Tree, entries map[string]*index.Entry, trackExecBit bool) ([]Change, error) {
	wt, status, err := worktreeStatus(repo)
	if err != nil {
		return nil, err
	}
	paths, err := worktreePaths(ctx, base, indexTree, entries, status)
	if err != nil {
		return nil, err
	}

	var changes []Change
	for name, state := range paths {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		change, err := trackedPathChange(repo, wt, base, name, entries[name], state, trackExecBit)
		if err != nil {
			return nil, fmt.Errorf("read %q: %w", name, err)
		}
		if change.Source.Path != "" {
			changes = append(changes, change)
		}
	}
	sortChanges(changes)
	if err := setBaseContext(repo, base, changes); err != nil {
		return nil, err
	}
	return changes, nil
}

func worktreePaths(ctx context.Context, base, indexTree *object.Tree, entries map[string]*index.Entry, status git.Status) (map[string]git.StatusCode, error) {
	paths := make(map[string]git.StatusCode)
	// A commit may differ from the index even on paths that are clean on disk.
	if base != indexTree {
		diff, err := object.DiffTreeWithOptions(ctx, base, indexTree, nil)
		if err != nil {
			return nil, err
		}
		for _, item := range diff {
			paths[cmp.Or(item.To.Name, item.From.Name)] = git.Unmodified
		}
	}
	for name, entry := range entries {
		switch {
		case entry.SkipWorktree:
			continue
		case entry.IntentToAdd:
			paths[name] = git.Modified
		case status[name] != nil:
			paths[name] = status[name].Worktree
		}
	}
	return paths, nil
}

func trackedPathChange(repo *git.Repository, wt *git.Worktree, base *object.Tree, name string, entry *index.Entry, state git.StatusCode, trackExecBit bool) (Change, error) {
	before, err := treeEntry(base, name)
	if err != nil {
		return Change{}, err
	}
	if before.Mode == filemode.Dir {
		before = object.TreeEntry{}
	}
	var staged object.TreeEntry
	if entry != nil {
		staged = object.TreeEntry{Mode: entry.Mode, Hash: entry.Hash}
	}
	switch state {
	case git.Unmodified:
		return snapshotChange(repo, name, before, staged)
	case git.Deleted:
		return snapshotChange(repo, name, before, object.TreeEntry{})
	default:
		return worktreeChange(repo, wt, name, before, staged.Mode, trackExecBit)
	}
}

// Build the index tree in memory so package context can use the same tree
// lookups as commit snapshots without writing objects into the repository.
func snapshotIndexTree(entries map[string]*index.Entry, objectFormat config.ObjectFormat) (*object.Tree, error) {
	store := memory.NewStorage(memory.WithObjectFormat(objectFormat))
	dirs := make(map[string][]object.TreeEntry)
	for name, entry := range entries {
		if entry.IntentToAdd {
			continue
		}
		dir, base := path.Split(name)
		dirs[dir] = append(dirs[dir], object.TreeEntry{Name: base, Mode: entry.Mode, Hash: entry.Hash})
		for dir != "" {
			parent, _ := path.Split(strings.TrimSuffix(dir, "/"))
			if _, exists := dirs[parent]; exists {
				break
			}
			dirs[parent] = nil
			dir = parent
		}
	}

	names := make([]string, 0, len(dirs))
	for dir := range dirs {
		if dir != "" {
			names = append(names, dir)
		}
	}
	// Reverse lexicographic order places children before their parent.
	sort.Sort(sort.Reverse(sort.StringSlice(names)))
	for _, dir := range names {
		hash, err := storeIndexTree(store, dirs[dir])
		if err != nil {
			return nil, err
		}
		parent, base := path.Split(strings.TrimSuffix(dir, "/"))
		dirs[parent] = append(dirs[parent], object.TreeEntry{Name: base, Mode: filemode.Dir, Hash: hash})
	}
	root, err := storeIndexTree(store, dirs[""])
	if err != nil {
		return nil, err
	}
	return object.GetTree(store, root)
}

func storeIndexTree(store *memory.Storage, entries []object.TreeEntry) (plumbing.Hash, error) {
	sort.Sort(object.TreeEntrySorter(entries))
	tree := object.Tree{Entries: entries}
	encoded := store.NewEncodedObject()
	if err := tree.Encode(encoded); err != nil {
		return plumbing.ZeroHash, err
	}
	return store.SetEncodedObject(encoded)
}
