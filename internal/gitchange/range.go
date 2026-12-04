package gitchange

import (
	"context"
	"fmt"

	"github.com/go-git/go-git/v6/plumbing"
	"github.com/go-git/go-git/v6/plumbing/object"
)

// CommitsSinceMergeBase returns the commits on the right side of a three-dot
// comparison, with parents appearing before their children.
func CommitsSinceMergeBase(ctx context.Context, left, right *object.Commit) ([]*object.Commit, error) {
	bases, err := left.MergeBase(right)
	if err != nil {
		return nil, err
	}
	if len(bases) == 0 {
		return nil, fmt.Errorf("no merge base between %s and %s", left.Hash, right.Hash)
	}
	if bases[0].Hash == right.Hash {
		return nil, nil
	}

	// Mark the merge base and all its ancestors, including ancestors reached
	// through another parent on the right.
	seen := make(map[plumbing.Hash]bool)
	ancestors := object.NewCommitPreorderIter(bases[0], nil, nil)
	defer ancestors.Close()
	if err := ancestors.ForEach(func(commit *object.Commit) error {
		seen[commit.Hash] = true
		return ctx.Err()
	}); err != nil {
		return nil, err
	}

	var commits []*object.Commit
	var visit func(*object.Commit) error
	visit = func(commit *object.Commit) error {
		if seen[commit.Hash] {
			return nil
		}
		if err := ctx.Err(); err != nil {
			return err
		}
		seen[commit.Hash] = true
		parents := commit.Parents()
		defer parents.Close()
		if err := parents.ForEach(visit); err != nil {
			return err
		}
		commits = append(commits, commit)
		return nil
	}
	if err := visit(right); err != nil {
		return nil, err
	}
	return commits, nil
}
