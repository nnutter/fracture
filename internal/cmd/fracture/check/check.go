// Package check implements the read-only fracture check command.
package check

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io"
	"strings"
	"time"

	"github.com/go-git/go-git/v6"
	"github.com/go-git/go-git/v6/plumbing/object"
	"github.com/spf13/cobra"

	"github.com/nnutter/fracture/internal/gitchange"
	"github.com/nnutter/fracture/internal/metrics"
	"github.com/nnutter/fracture/internal/split"
)

// ErrMixed indicates that the command reported a mixed change.
var ErrMixed = errors.New("refactors mixed with other edits")

type options struct {
	staged  bool
	format  string
	metrics *metrics.Run
}

func (o *options) RunE(cmd *cobra.Command, args []string) error {
	o.metrics.SetMode(metrics.ModeCheck)
	switch o.format {
	case "text", "json":
	default:
		return fmt.Errorf("invalid --format %q: use text or json", o.format)
	}
	repoPath, err := cmd.Flags().GetString("repo")
	if err != nil {
		return err
	}
	openStart := time.Now()
	repo, err := gitchange.Open(repoPath)
	if err != nil {
		return err
	}
	o.metrics.AddLoadDuration(time.Since(openStart))
	if root, rootErr := gitchange.WorktreeRoot(repo); rootErr == nil {
		o.metrics.SetRepo(metrics.RepoIdentifier(root))
	}
	ctx, out := cmd.Context(), cmd.OutOrStdout()
	var revision string
	if len(args) != 0 {
		revision = args[0]
	}
	if left, right, ok := strings.Cut(revision, "..."); ok {
		if o.staged {
			return errors.New("--staged and --cached require a single commit or no revision")
		}
		return o.checkRange(ctx, repo, out, revision, cmp.Or(left, "HEAD"), cmp.Or(right, "HEAD"))
	}
	return o.checkLocal(ctx, repo, out, revision)
}

func (o *options) checkLocal(ctx context.Context, repo *git.Repository, out io.Writer, revision string) error {
	loadStart := time.Now()
	var commit *object.Commit
	var hash string
	if revision != "" {
		var err error
		commit, err = gitchange.CommitAt(repo, revision)
		if err != nil {
			return err
		}
		hash = commit.Hash.String()
	}
	changes, err := gitchange.LocalSnapshot(ctx, repo, commit, o.staged)
	if err != nil {
		return err
	}
	o.metrics.AddLoadDuration(time.Since(loadStart))
	o.metrics.AddPackages(len(changes))
	plan, err := split.Build(ctx, changes, o.metrics)
	if err != nil {
		return err
	}
	scope := gitchange.ScopeWorktree
	if o.staged {
		scope = gitchange.ScopeStaged
	}
	if err := writeReport(out, o.format, scope, hash, plan); err != nil {
		return err
	}
	o.recordReported(plan)
	if plan.Mixed() {
		return ErrMixed
	}
	return nil
}

func (o *options) checkRange(ctx context.Context, repo *git.Repository, out io.Writer, revision, left, right string) error {
	loadStart := time.Now()
	start, err := gitchange.CommitAt(repo, left)
	if err != nil {
		return err
	}
	end, err := gitchange.CommitAt(repo, right)
	if err != nil {
		return err
	}
	commits, err := gitchange.CommitsSinceMergeBase(ctx, start, end)
	if err != nil {
		return err
	}
	o.metrics.AddLoadDuration(time.Since(loadStart))
	reports := make([]report, 0, len(commits))
	var mixed bool
	for _, commit := range commits {
		snapshotStart := time.Now()
		changes, err := gitchange.CommitSnapshot(ctx, repo, commit)
		if err != nil {
			return fmt.Errorf("inspect commit %s: %w", commit.Hash, err)
		}
		o.metrics.AddLoadDuration(time.Since(snapshotStart))
		o.metrics.AddPackages(len(changes))
		plan, err := split.Build(ctx, changes, o.metrics)
		if err != nil {
			return fmt.Errorf("inspect commit %s: %w", commit.Hash, err)
		}
		reports = append(reports, newReport(gitchange.ScopeCommit, commit.Hash.String(), plan))
		o.recordReported(plan)
		mixed = mixed || plan.Mixed()
	}
	if err := writeRangeReport(out, o.format, revision, reports); err != nil {
		return err
	}
	if mixed {
		return ErrMixed
	}
	return nil
}

func (o *options) recordReported(plan split.Plan) {
	if !plan.Mixed() {
		return
	}
	for _, edit := range plan.Findings {
		o.metrics.AddReported(string(edit.Kind()))
	}
}

// NewCommand creates the check subcommand.
func NewCommand(run *metrics.Run) *cobra.Command {
	opts := new(options)
	opts.metrics = run
	cmd := new(cobra.Command{
		Use:   "check [<commit> | <commit>...<commit>]",
		Short: "Report refactors mixed with other edits",
		Long: "Report refactors mixed with other edits. By default, check unstaged changes.\n" +
			"Pass a commit to compare it with the working directory. Pass A...B to check\n" +
			"each commit on B's side of the merge base against its first parent.",
		Args: cobra.MaximumNArgs(1),
		RunE: opts.RunE,
	})
	cmd.Flags().BoolVar(&opts.staged, "staged", false, "compare the index with HEAD or the given commit")
	cmd.Flags().BoolVar(&opts.staged, "cached", false, "alias for --staged")
	cmd.Flags().StringVar(&opts.format, "format", "text", "report format (text or json)")
	return cmd
}
