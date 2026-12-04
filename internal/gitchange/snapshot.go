package gitchange

import (
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"slices"

	"github.com/go-git/go-git/v6"
	"github.com/go-git/go-git/v6/plumbing/filemode"
	"github.com/go-git/go-git/v6/plumbing/format/index"
	"github.com/go-git/go-git/v6/plumbing/object"

	"github.com/nnutter/fracture/internal/refactor"
)

// Change records a changed path, with source bytes for comparable Go files.
// Other is set when the change includes edits outside those source bytes.
type Change struct {
	Source           refactor.FileChange
	Other            bool
	AddedGo          bool
	DeletedGo        bool
	CanMovePackageTo func(string) bool
	ImportPath       string
	BaseImporters    func() ([]refactor.PackageFile, bool)
}

// CommitSnapshot describes all changes in commit relative to its first parent.
func CommitSnapshot(ctx context.Context, repo *git.Repository, commit *object.Commit) ([]Change, error) {
	parent, err := firstParent(commit)
	if err != nil {
		return nil, err
	}
	base := new(object.Tree)
	if parent != nil {
		base, err = parent.Tree()
		if err != nil {
			return nil, err
		}
	}
	target, err := commit.Tree()
	if err != nil {
		return nil, err
	}
	diff, err := object.DiffTreeWithOptions(ctx, base, target, nil)
	if err != nil {
		return nil, err
	}
	var changes []Change
	for _, item := range diff {
		from, to := item.From, item.To
		path := cmp.Or(to.Name, from.Name)
		change, err := snapshotChange(repo, path, from.TreeEntry, to.TreeEntry)
		if err != nil {
			return nil, err
		}
		changes = append(changes, change)
	}
	sortChanges(changes)
	if err := setBaseContext(repo, base, changes); err != nil {
		return nil, err
	}
	return changes, nil
}

// LocalSnapshot describes all changes from HEAD to the selected local scope.
// An empty scope prefers staged changes when any are present.
func LocalSnapshot(ctx context.Context, repo *git.Repository, scope Scope) ([]Change, Scope, error) {
	repo, err := withActiveIndex(repo)
	if err != nil {
		return nil, "", err
	}
	wt, status, err := worktreeStatus(repo)
	if err != nil {
		return nil, "", err
	}
	if err := checkUnmerged(status); err != nil {
		return nil, "", err
	}
	idx, err := repo.Storer.Index()
	if err != nil {
		return nil, "", err
	}
	entries, err := stagedEntriesByName(idx)
	if err != nil {
		return nil, "", err
	}
	if scope == "" {
		scope = ScopeWorktree
		if HasStagedChanges(status) {
			scope = ScopeStaged
		}
	}
	base, err := headTree(repo)
	if err != nil {
		return nil, "", err
	}

	changes, err := localChanges(ctx, repo, wt, base, scope, status, entries)
	return changes, scope, err
}

func localChanges(ctx context.Context, repo *git.Repository, wt *git.Worktree, base *object.Tree, scope Scope, status git.Status, entries map[string]*index.Entry) ([]Change, error) {
	var changes []Change
	for path, state := range status {
		if err := ctx.Err(); err != nil {
			return nil, err
		}
		entry := entries[path]
		if scope == ScopeStaged && !hasStagedPath(state, entry) {
			continue
		}
		change, err := localChange(repo, wt, base, path, scope, state, entry)
		if err != nil {
			return nil, fmt.Errorf("read %q: %w", path, err)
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

func headTree(repo *git.Repository) (*object.Tree, error) {
	head, err := loadHead(repo)
	if err != nil {
		return nil, err
	}
	if head == nil {
		return new(object.Tree), nil
	}
	return head.Tree()
}

func hasStagedPath(state *git.FileStatus, entry *index.Entry) bool {
	switch state.Staging {
	case git.Unmodified, git.Untracked:
		return false
	}
	if entry == nil {
		return true
	}
	return !entry.IntentToAdd
}

func hasWorktreeChange(state *git.FileStatus) bool {
	return state.Worktree != git.Unmodified
}

func localChange(repo *git.Repository, wt *git.Worktree, base *object.Tree, path string, scope Scope, state *git.FileStatus, entry *index.Entry) (Change, error) {
	before, err := treeEntry(base, path)
	if err != nil {
		return Change{}, err
	}
	if scope == ScopeWorktree && hasWorktreeChange(state) {
		return worktreeChange(repo, wt, path, before, state)
	}
	var after object.TreeEntry
	if entry != nil {
		after = object.TreeEntry{Mode: entry.Mode, Hash: entry.Hash}
	}
	return snapshotChange(repo, path, before, after)
}

func sortChanges(changes []Change) {
	slices.SortFunc(changes, func(a, b Change) int { return cmp.Compare(a.Source.Path, b.Source.Path) })
}

func treeEntry(tree *object.Tree, path string) (object.TreeEntry, error) {
	entry, err := tree.FindEntry(path)
	if errors.Is(err, object.ErrEntryNotFound) || errors.Is(err, object.ErrDirectoryNotFound) {
		return object.TreeEntry{}, nil
	}
	if err != nil {
		return object.TreeEntry{}, err
	}
	return *entry, nil
}

func equalEntry(before, after object.TreeEntry) bool {
	return before.Mode == after.Mode && equalContent(before, after)
}

func equalContent(before, after object.TreeEntry) bool {
	return before.Hash == after.Hash
}

func snapshotChange(repo *git.Repository, path string, before, after object.TreeEntry) (Change, error) {
	if equalEntry(before, after) {
		return Change{}, nil
	}
	change := Change{Source: refactor.FileChange{Path: path}, Other: true}
	if isRegularGoAddition(path, before.Mode, after.Mode) {
		source, err := readStagedBlob(repo, after.Hash)
		change.Source.After, change.AddedGo = source, true
		return change, err
	}
	if isRegularGoAddition(path, after.Mode, before.Mode) {
		return readGoDeletion(repo, before, change)
	}
	if !isGoFile(path) || !isStagedFile(before.Mode) || !isStagedFile(after.Mode) || equalContent(before, after) {
		return change, nil
	}
	from, err := readStagedBlob(repo, before.Hash)
	if err != nil {
		return Change{}, fmt.Errorf("read base %q: %w", path, err)
	}
	to, err := readStagedBlob(repo, after.Hash)
	if err != nil {
		return Change{}, fmt.Errorf("read target %q: %w", path, err)
	}
	change.Source.Before = from
	change.Source.After = to
	change.Other = before.Mode != after.Mode
	return change, nil
}

func worktreeChange(repo *git.Repository, wt *git.Worktree, path string, before object.TreeEntry, status *git.FileStatus) (Change, error) {
	change := Change{Source: refactor.FileChange{Path: path}, Other: true}
	info, err := wt.Filesystem().Lstat(path)
	if errors.Is(err, fs.ErrNotExist) {
		if before.Mode == filemode.Empty {
			return Change{}, nil
		}
		if isRegularGoAddition(path, filemode.Empty, before.Mode) {
			return readGoDeletion(repo, before, change)
		}
		return change, nil
	}
	if err != nil {
		return Change{}, err
	}
	mode, err := filemode.NewFromOSFileMode(info.Mode())
	if err != nil {
		return change, nil
	}
	return readWorktreeChange(repo, wt, before, mode, status, change)
}

func readGoDeletion(repo *git.Repository, before object.TreeEntry, change Change) (Change, error) {
	source, err := readStagedBlob(repo, before.Hash)
	change.Source.Before, change.DeletedGo = source, true
	return change, err
}

func readWorktreeChange(repo *git.Repository, wt *git.Worktree, before object.TreeEntry, mode filemode.FileMode, status *git.FileStatus, change Change) (Change, error) {
	path := change.Source.Path
	if isRegularGoAddition(path, before.Mode, mode) {
		source, err := readWorktreeFile(wt, path)
		change.Source.After, change.AddedGo = source, true
		return change, err
	}
	if mode == filemode.Symlink && sameMode(before, mode) {
		return symlinkChange(repo, wt, before, change)
	}
	if !isStagedFile(before.Mode) || !isStagedFile(mode) {
		return change, nil
	}
	if !isGoFile(path) && !hasStagedPath(status, nil) {
		return change, nil
	}
	return readRegularWorktreeChange(repo, wt, before, mode, change)
}

func readRegularWorktreeChange(repo *git.Repository, wt *git.Worktree, before object.TreeEntry, mode filemode.FileMode, change Change) (Change, error) {
	path := change.Source.Path
	from, err := readStagedBlob(repo, before.Hash)
	if err != nil {
		return Change{}, err
	}
	to, err := readWorktreeFile(wt, path)
	if err != nil {
		return Change{}, err
	}
	if sameMode(before, mode) && bytes.Equal(from, to) {
		return Change{}, nil
	}
	if isGoFile(path) && !bytes.Equal(from, to) {
		change.Source.Before = from
		change.Source.After = to
		change.Other = !sameMode(before, mode)
	}
	return change, nil
}

func isRegularGoAddition(path string, before, after filemode.FileMode) bool {
	switch {
	case before != filemode.Empty:
		return false
	case after != filemode.Regular:
		return false
	default:
		return isGoFile(path)
	}
}

func sameMode(entry object.TreeEntry, mode filemode.FileMode) bool {
	return entry.Mode == mode
}

func symlinkChange(repo *git.Repository, wt *git.Worktree, before object.TreeEntry, change Change) (Change, error) {
	beforeLink, err := readStagedBlob(repo, before.Hash)
	if err != nil {
		return Change{}, err
	}
	afterLink, err := wt.Filesystem().Readlink(change.Source.Path)
	if err != nil {
		return Change{}, err
	}
	if string(beforeLink) == afterLink {
		return Change{}, nil
	}
	return change, nil
}

// CommitAt resolves rev and loads the corresponding commit.
func CommitAt(repo *git.Repository, rev string) (*object.Commit, error) {
	hash, err := ResolveCommit(repo, rev)
	if err != nil {
		return nil, err
	}
	return repo.CommitObject(hash)
}

// Open opens the Git repository containing path, including linked worktrees.
func Open(path string) (*git.Repository, error) {
	repo, err := git.PlainOpenWithOptions(path, new(git.PlainOpenOptions{DetectDotGit: true}))
	if err != nil {
		return nil, fmt.Errorf("open repository at %q: %w", path, err)
	}
	return repo, nil
}
