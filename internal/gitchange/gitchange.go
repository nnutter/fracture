// Package gitchange loads changed Go files via go-git without shelling out.
//
// It works with both on-disk repositories and in-memory repositories
// (memory.Storage with billy memfs), which keeps tests hermetic.
package gitchange

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"slices"
	"strings"

	"github.com/go-git/go-billy/v6/util"
	"github.com/go-git/go-git/v6"
	"github.com/go-git/go-git/v6/plumbing"
	"github.com/go-git/go-git/v6/plumbing/object"

	"github.com/nnutter/fracture/internal/refactor"
)

//constable:nonmutating
func isGoFile(path string) bool {
	return strings.HasSuffix(path, ".go")
}

// WorktreeChanges returns Go file changes between HEAD and the worktree.
// Untracked files have nil Before; deleted files have nil After.
// Unmodified or content-identical files are skipped.
//
//constable:nonmutating
func WorktreeChanges(repo *git.Repository) ([]refactor.FileChange, error) {
	if repo == nil {
		return nil, nil
	}
	wt, status, err := worktreeStatus(repo)
	if err != nil {
		return nil, err
	}
	headCommit, err := loadHead(repo)
	if err != nil {
		return nil, err
	}
	return worktreeChangesFrom(wt, status, headCommit)
}

// worktreeStatus opens the worktree and reads its status once so callers
// observing large repositories pay for a single worktree walk.
//
//constable:nonmutating
func worktreeStatus(repo *git.Repository) (*git.Worktree, git.Status, error) {
	wt, err := repo.Worktree()
	if err != nil {
		return nil, nil, err
	}
	status, err := wt.Status()
	if err != nil {
		return nil, nil, err
	}
	return wt, status, nil
}

//constable:nonmutating
func worktreeChangesFrom(
	wt *git.Worktree,
	status git.Status,
	headCommit *object.Commit,
) ([]refactor.FileChange, error) {
	var out []refactor.FileChange
	for path := range status {
		if !isGoFile(path) {
			continue
		}
		after, err := readWorktreeFile(wt, path)
		if err != nil {
			return nil, err
		}
		before, err := readHeadFileNil(headCommit, path)
		if err != nil {
			return nil, err
		}
		if missingFileContents(before, after) {
			continue
		}
		if sameNonemptyContents(before, after) {
			continue
		}
		out = append(out, refactor.FileChange{Path: path, Before: before, After: after})
	}
	slices.SortFunc(out, func(a, b refactor.FileChange) int {
		return strings.Compare(a.Path, b.Path)
	})
	return out, nil
}

// loadHead returns the HEAD commit, or nil when the repository has no
// commits yet. Unexpected lookup failures are returned so callers fail
// closed instead of silently observing against an empty base.
//
//constable:nonmutating
func loadHead(repo *git.Repository) (*object.Commit, error) {
	ref, err := repo.Head()
	if err != nil {
		if errors.Is(err, plumbing.ErrReferenceNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return repo.CommitObject(ref.Hash())
}

//constable:nonmutating
func readWorktreeFile(wt *git.Worktree, path string) ([]byte, error) {
	data, err := util.ReadFile(wt.Filesystem(), path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	return data, nil
}

//constable:nonmutating
func readHeadFile(commit *object.Commit, path string) ([]byte, error) {
	f, err := commit.File(path)
	if err != nil {
		if errors.Is(err, object.ErrFileNotFound) {
			return nil, nil
		}
		return nil, err
	}
	content, err := f.Contents()
	if err != nil {
		return nil, err
	}
	return []byte(content), nil
}

// ResolveCommit turns a git revision (hash, HEAD, tag, HEAD~1, …) into a
// commit hash. It does not observe staged or worktree changes.
//
//constable:nonmutating
func ResolveCommit(repo *git.Repository, rev string) (plumbing.Hash, error) {
	if repo == nil {
		return plumbing.ZeroHash, fmt.Errorf("nil repository")
	}
	if rev == "" {
		return plumbing.ZeroHash, fmt.Errorf("empty revision")
	}
	h, err := repo.ResolveRevision(plumbing.Revision(rev))
	if err != nil {
		return plumbing.ZeroHash, fmt.Errorf("resolve revision %q: %w", rev, err)
	}
	if h == nil || h.IsZero() {
		return plumbing.ZeroHash, fmt.Errorf("resolve revision %q: empty hash", rev)
	}
	return *h, nil
}

// CommitChanges returns Go file changes in one commit versus its first
// parent. A root commit reports all its Go files as added.
//
//constable:nonmutating
func CommitChanges(repo *git.Repository, hash plumbing.Hash) ([]refactor.FileChange, error) {
	if repo == nil {
		return nil, nil
	}
	commit, err := repo.CommitObject(hash)
	if err != nil {
		return nil, err
	}
	parent, err := firstParent(commit)
	if err != nil {
		return nil, err
	}
	if parent == nil {
		return rootCommitChanges(commit)
	}
	parentTree, err := parent.Tree()
	if err != nil {
		return nil, err
	}
	commitTree, err := commit.Tree()
	if err != nil {
		return nil, err
	}
	changes, err := parentTree.Diff(commitTree)
	if err != nil {
		return nil, err
	}
	return fileChangesFromDiff(changes)
}

//constable:nonmutating
func fileChangesFromDiff(changes object.Changes) ([]refactor.FileChange, error) {
	var out []refactor.FileChange
	for _, ch := range changes {
		fc, ok, err := fileChangeFromDiff(ch)
		if err != nil {
			return nil, err
		}
		if !ok {
			continue
		}
		out = append(out, fc)
	}
	slices.SortFunc(out, func(a, b refactor.FileChange) int {
		return strings.Compare(a.Path, b.Path)
	})
	return out, nil
}

//constable:nonmutating
func firstParent(commit *object.Commit) (*object.Commit, error) {
	iter := commit.Parents()
	defer iter.Close()
	parent, err := iter.Next()
	if err != nil {
		if errors.Is(err, io.EOF) {
			return nil, nil
		}
		return nil, err
	}
	return parent, nil
}

//constable:nonmutating
func rootCommitChanges(commit *object.Commit) ([]refactor.FileChange, error) {
	tree, err := commit.Tree()
	if err != nil {
		return nil, err
	}
	iter := tree.Files()
	defer iter.Close()
	var out []refactor.FileChange
	for {
		f, err := iter.Next()
		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return nil, err
		}
		if !isGoFile(f.Name) {
			continue
		}
		content, err := f.Contents()
		if err != nil {
			return nil, err
		}
		out = append(out, refactor.FileChange{Path: f.Name, After: []byte(content)})
	}
	slices.SortFunc(out, func(a, b refactor.FileChange) int {
		return strings.Compare(a.Path, b.Path)
	})
	return out, nil
}

//constable:nonmutating
func fileChangeFromDiff(ch *object.Change) (refactor.FileChange, bool, error) {
	from, to, err := ch.Files()
	if err != nil {
		return refactor.FileChange{}, false, err
	}
	path, ok := diffGoPath(ch, from, to)
	if !ok {
		return refactor.FileChange{}, false, nil
	}
	fc := refactor.FileChange{Path: path}
	if to != nil {
		content, err := to.Contents()
		if err != nil {
			return refactor.FileChange{}, false, err
		}
		fc.After = []byte(content)
	}
	if from != nil {
		content, err := from.Contents()
		if err != nil {
			return refactor.FileChange{}, false, err
		}
		fc.Before = []byte(content)
	}
	if sameNonemptyContents(fc.Before, fc.After) {
		return refactor.FileChange{}, false, nil
	}
	return fc, true, nil
}

//constable:nonmutating
func diffGoPath(ch *object.Change, from, to *object.File) (string, bool) {
	if to != nil {
		return ch.To.Name, isGoFile(ch.To.Name)
	}
	if from != nil {
		return ch.From.Name, isGoFile(ch.From.Name)
	}
	return "", false
}

//constable:nonmutating
func missingFileContents(before, after []byte) bool {
	if before != nil {
		return false
	}
	return after == nil
}

//constable:nonmutating
func sameNonemptyContents(before, after []byte) bool {
	if len(before) == 0 {
		return false
	}
	if len(after) == 0 {
		return false
	}
	return bytes.Equal(before, after)
}
