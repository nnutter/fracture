package split

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/go-git/go-git/v6"
	"github.com/go-git/go-git/v6/plumbing"
	"github.com/go-git/go-git/v6/plumbing/object"
	"github.com/go-git/go-git/v6/plumbing/storer"

	"github.com/nnutter/fracture/internal/gitchange"
	"github.com/nnutter/fracture/internal/refactor"
)

// FixResult describes the plan and, when applied, the new commits.
type FixResult struct {
	Plan     Plan
	Original plumbing.Hash
	Refactor plumbing.Hash
	Tip      plumbing.Hash
}

// Fix separates supported refactors from the rest of HEAD.
func Fix(ctx context.Context, repo *git.Repository, dryRun bool, timing Timing) (FixResult, error) {
	loadStart := time.Now()
	branch, err := gitchange.CleanBranch(repo)
	if err != nil {
		return FixResult{}, err
	}
	original, err := repo.CommitObject(branch.Hash())
	if err != nil {
		return FixResult{}, err
	}
	if len(original.ParentHashes) != 1 {
		return FixResult{}, errors.New("fix requires HEAD to have exactly one parent")
	}
	changes, err := gitchange.CommitSnapshot(ctx, repo, original)
	if err != nil {
		return FixResult{}, err
	}
	recordLoad(timing, loadStart)
	plan, err := Build(ctx, changes, timing)
	if err != nil {
		return FixResult{}, err
	}
	recordFixPass(timing)
	result := FixResult{Original: original.Hash, Plan: plan}
	if !plan.Mixed() {
		return result, nil
	}
	if err := validateRewrite(original); err != nil {
		return FixResult{}, err
	}
	if dryRun {
		return result, nil
	}
	return apply(ctx, repo, branch, original, result)
}

func recordLoad(timing Timing, start time.Time) {
	if timing != nil {
		timing.AddLoadDuration(time.Since(start))
	}
}

func recordFixPass(timing Timing) {
	if timing != nil {
		timing.AddFixPass()
	}
}

func validateRewrite(original *object.Commit) error {
	switch {
	case original.Signature != "":
		return errors.New("fix cannot preserve the signature on HEAD")
	case original.SignatureSHA256 != "":
		return errors.New("fix cannot preserve the signature on HEAD")
	}
	return nil
}

func apply(ctx context.Context, repo *git.Repository, branch *plumbing.Reference, original *object.Commit, result FixResult) (FixResult, error) {
	parent, err := original.Parent(0)
	if err != nil {
		return FixResult{}, err
	}
	base, err := parent.Tree()
	if err != nil {
		return FixResult{}, err
	}
	intermediate, err := gitchange.RewriteTree(repo.Storer, base, result.Plan.Sources)
	if err != nil {
		return FixResult{}, fmt.Errorf("write refactor tree: %w", err)
	}
	if !isIntermediate(intermediate, base.Hash, original.TreeHash) {
		return FixResult{}, errors.New("the split would create an empty commit")
	}

	refactor, tip, err := writeCommits(repo, original, intermediate, refactorMessage(result.Plan.Findings))
	if err != nil {
		return FixResult{}, err
	}
	if err := gitchange.UpdateBranch(ctx, repo, branch, tip); err != nil {
		return FixResult{}, err
	}
	result.Refactor = refactor
	result.Tip = tip
	return result, nil
}

func isIntermediate(tree, base, target plumbing.Hash) bool {
	if tree == base {
		return false
	}
	return tree != target
}

func refactorMessage(findings []refactor.Refactoring) string {
	for _, finding := range findings {
		if finding.Kind() != refactor.KindRenameVariable {
			return "Refactor: Separate Go refactors\n"
		}
	}
	return "Refactor: Rename local variables\n"
}

func writeCommits(repo *git.Repository, original *object.Commit, intermediate plumbing.Hash, message string) (plumbing.Hash, plumbing.Hash, error) {
	refactor, err := writeCommit(repo.Storer, new(object.Commit{
		Author:       original.Author,
		Committer:    original.Committer,
		TreeHash:     intermediate,
		ParentHashes: original.ParentHashes,
		Message:      message,
	}))
	if err != nil {
		return plumbing.ZeroHash, plumbing.ZeroHash, fmt.Errorf("write refactor commit: %w", err)
	}
	remainder := *original
	remainder.ParentHashes = []plumbing.Hash{refactor}
	tip, err := writeCommit(repo.Storer, &remainder)
	if err != nil {
		return plumbing.ZeroHash, plumbing.ZeroHash, fmt.Errorf("write remainder commit: %w", err)
	}
	written, err := repo.CommitObject(tip)
	if err != nil {
		return plumbing.ZeroHash, plumbing.ZeroHash, err
	}
	if written.TreeHash != original.TreeHash {
		return plumbing.ZeroHash, plumbing.ZeroHash, errors.New("the new tip does not match the original tree")
	}
	return refactor, tip, nil
}

func writeCommit(store storer.EncodedObjectStorer, commit *object.Commit) (plumbing.Hash, error) {
	encoded := store.NewEncodedObject()
	if err := commit.Encode(encoded); err != nil {
		return plumbing.ZeroHash, err
	}
	return store.SetEncodedObject(encoded)
}
