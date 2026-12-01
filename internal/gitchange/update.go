package gitchange

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"slices"
	"strings"

	"github.com/go-git/go-git/v6"
	"github.com/go-git/go-git/v6/plumbing"
	"github.com/go-git/go-git/v6/storage/filesystem"
)

// CleanBranch returns the checked-out branch tip when history can be rewritten.
func CleanBranch(repo *git.Repository) (*plumbing.Reference, error) {
	storage, ok := repo.Storer.(*filesystem.Storage)
	if !ok {
		return nil, errors.New("fix requires an on-disk Git repository")
	}
	if err := checkInProgress(storage); err != nil {
		return nil, err
	}
	branch, err := currentBranch(repo)
	if err != nil {
		return nil, err
	}
	wt, err := repo.Worktree()
	if err != nil {
		return nil, err
	}
	status, err := wt.StatusWithOptions(git.StatusOptions{Strategy: git.Preload})
	if err != nil {
		return nil, err
	}
	if !status.IsClean() {
		return nil, errors.New("fix requires a clean index and worktree")
	}
	return branch, nil
}

func currentBranch(repo *git.Repository) (*plumbing.Reference, error) {
	head, err := repo.Reference(plumbing.HEAD, false)
	if err != nil {
		return nil, err
	}
	if !head.Target().IsBranch() {
		return nil, errors.New("fix requires a checked-out branch")
	}
	branch, err := repo.Reference(head.Target(), false)
	if err != nil {
		return nil, err
	}
	if branch.Type() != plumbing.HashReference {
		return nil, fmt.Errorf("expected %s to point to a commit", branch.Name())
	}
	return branch, nil
}

func checkInProgress(storage *filesystem.Storage) error {
	for _, marker := range []string{"MERGE_HEAD", "CHERRY_PICK_HEAD", "REVERT_HEAD", "rebase-apply", "rebase-merge", "sequencer", "BISECT_START"} {
		_, err := storage.Filesystem().Lstat(marker)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		return fmt.Errorf("finish the Git operation (%s) before running fix", marker)
	}
	return nil
}

// UpdateBranch replaces the original tip and records it in the reflog.
// Native Git locks the ref and compares its old value before publishing it.
func UpdateBranch(ctx context.Context, repo *git.Repository, original *plumbing.Reference, next plumbing.Hash) error {
	current, err := CleanBranch(repo)
	if err != nil {
		return err
	}
	if !sameReference(current, original) {
		return errors.New("the checked-out branch changed while planning the split")
	}
	if err := ctx.Err(); err != nil {
		return err
	}

	// Finish the atomic ref update once it has started.
	storage := repo.Storer.(*filesystem.Storage)
	cmd := exec.CommandContext(context.WithoutCancel(ctx), "git",
		"--git-dir", storage.Filesystem().Root(),
		"update-ref", "--no-deref", "--create-reflog", "-m", "fracture fix: split HEAD",
		original.Name().String(), next.String(), original.Hash().String(),
	)
	cmd.Env = slices.DeleteFunc(os.Environ(), func(entry string) bool { return strings.HasPrefix(entry, "GIT_") })
	output, err := cmd.CombinedOutput()
	if err != nil {
		return fmt.Errorf("update %s from %s: %w (%s)", original.Name(), original.Hash(), err, strings.TrimSpace(string(output)))
	}
	return nil
}

func sameReference(a, b *plumbing.Reference) bool {
	if a.Name() != b.Name() {
		return false
	}
	return a.Hash() == b.Hash()
}
