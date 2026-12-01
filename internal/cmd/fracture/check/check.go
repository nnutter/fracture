// Package check implements the read-only fracture check command.
package check

import (
	"context"
	"errors"
	"fmt"
	"io"

	"github.com/go-git/go-git/v6"
	"github.com/spf13/cobra"

	"github.com/nnutter/fracture/internal/gitchange"
	"github.com/nnutter/fracture/internal/split"
)

// ErrMixed indicates that the command reported a mixed change.
var ErrMixed = errors.New("refactors mixed with other edits")

type options struct {
	scope  string
	commit string
	format string
}

func (o *options) RunE(cmd *cobra.Command, _ []string) error {
	flags := cmd.Flags()
	repoPath, err := flags.GetString("repo")
	if err != nil {
		return err
	}
	o.scope, err = flags.GetString("scope")
	if err != nil {
		return err
	}
	o.commit, err = flags.GetString("commit")
	if err != nil {
		return err
	}
	o.format, err = flags.GetString("format")
	if err != nil {
		return err
	}
	if err := o.validate(); err != nil {
		return err
	}
	repo, err := gitchange.Open(repoPath)
	if err != nil {
		return err
	}
	return o.run(cmd.Context(), repo, cmd.OutOrStdout())
}

func (o *options) automaticScope() bool {
	return o.scope == "auto"
}

func (o *options) observe(ctx context.Context, repo *git.Repository) ([]gitchange.Change, gitchange.Scope, string, error) {
	if o.commit != "" {
		commit, err := gitchange.CommitAt(repo, o.commit)
		if err != nil {
			return nil, "", "", err
		}
		changes, err := gitchange.CommitSnapshot(ctx, repo, commit)
		return changes, gitchange.ScopeCommit, commit.Hash.String(), err
	}
	scope := gitchange.Scope(o.scope)
	if o.automaticScope() {
		scope = ""
	}
	changes, actualScope, err := gitchange.LocalSnapshot(ctx, repo, scope)
	return changes, actualScope, "", err
}

func (o *options) run(ctx context.Context, repo *git.Repository, out io.Writer) error {
	changes, scope, commit, err := o.observe(ctx, repo)
	if err != nil {
		return err
	}
	plan, err := split.Build(ctx, changes)
	if err != nil {
		return err
	}
	if err := writeReport(out, o.format, scope, commit, plan); err != nil {
		return err
	}
	if plan.Mixed() {
		return ErrMixed
	}
	return nil
}

func (o *options) validate() error {
	switch o.scope {
	case "auto", string(gitchange.ScopeStaged), string(gitchange.ScopeWorktree):
	default:
		return fmt.Errorf("invalid --scope %q: use auto, staged, or worktree", o.scope)
	}
	if o.commit != "" && !o.automaticScope() {
		return fmt.Errorf("--commit cannot be combined with --scope %s", o.scope)
	}
	switch o.format {
	case "text", "json":
		return nil
	default:
		return fmt.Errorf("invalid --format %q: use text or json", o.format)
	}
}

// NewCommand creates the check subcommand.
func NewCommand() *cobra.Command {
	opts := new(options)
	cmd := new(cobra.Command{
		Use:   "check",
		Short: "Report refactors mixed with other edits",
		Args:  cobra.NoArgs,
		RunE:  opts.RunE,
	})
	cmd.Flags().String("scope", "auto", "observed changes (auto, staged, or worktree)")
	cmd.Flags().String("commit", "", "inspect this commit against its first parent")
	cmd.Flags().String("format", "text", "report format (text or json)")
	return cmd
}
