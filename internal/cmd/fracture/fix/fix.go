// Package fix implements the fracture fix command.
package fix

import (
	"fmt"
	"io"
	"time"

	"github.com/spf13/cobra"

	"github.com/nnutter/fracture/internal/gitchange"
	"github.com/nnutter/fracture/internal/metrics"
	"github.com/nnutter/fracture/internal/split"
)

type options struct {
	dryRun  bool
	metrics *metrics.Run
}

func (o *options) RunE(cmd *cobra.Command, _ []string) error {
	flags := cmd.Flags()
	path, err := flags.GetString("repo")
	if err != nil {
		return err
	}
	o.dryRun, err = flags.GetBool("dry-run")
	if err != nil {
		return err
	}
	if o.dryRun {
		o.metrics.SetMode(metrics.ModeFixDiff)
	} else {
		o.metrics.SetMode(metrics.ModeFixCommits)
	}
	openStart := time.Now()
	repo, err := gitchange.Open(path)
	if err != nil {
		return err
	}
	o.metrics.AddLoadDuration(time.Since(openStart))
	if root, rootErr := gitchange.WorktreeRoot(repo); rootErr == nil {
		o.metrics.SetRepo(metrics.RepoIdentifier(root))
	}
	result, err := split.Fix(cmd.Context(), repo, o.dryRun, o.metrics)
	if err != nil {
		return err
	}
	o.recordResult(result)
	return report(cmd.OutOrStdout(), result)
}

func (o *options) recordResult(result split.FixResult) {
	if o.dryRun {
		if !result.Plan.Mixed() {
			return
		}
		for _, edit := range result.Plan.Findings {
			o.metrics.AddReported(string(edit.Kind()))
		}
		return
	}
	if result.Tip.IsZero() {
		return
	}
	o.metrics.SetFilesFixed(len(result.Plan.Sources))
	for _, edit := range result.Plan.Findings {
		o.metrics.AddFixed(string(edit.Kind()))
	}
}

// NewCommand creates the fix subcommand.
func NewCommand(run *metrics.Run) *cobra.Command {
	opts := new(options)
	opts.metrics = run
	cmd := new(cobra.Command{
		Use:   "fix",
		Short: "Split Go refactors out of HEAD",
		Args:  cobra.NoArgs,
		RunE:  opts.RunE,
	})
	cmd.Flags().Bool("dry-run", false, "show the proposed split without creating commits")
	return cmd
}

func report(out io.Writer, result split.FixResult) error {
	if !result.Plan.Mixed() {
		_, err := fmt.Fprintln(out, "No supported refactors mixed with other edits in HEAD.")
		return err
	}
	if result.Tip.IsZero() {
		return reportPlan(out, result)
	}
	_, err := fmt.Fprintf(out, "Split %s into %s (refactor) and %s (remaining edits).\n",
		result.Original, result.Refactor, result.Tip)
	return err
}

func reportPlan(out io.Writer, result split.FixResult) error {
	if _, err := fmt.Fprintf(out, "Would split %s into a refactor commit and a commit for the remaining edits.\n", result.Original); err != nil {
		return err
	}
	for _, edit := range result.Plan.Findings {
		if _, err := fmt.Fprintf(out, "%s:%d: %s\n", edit.Path(), edit.Line(), edit.Describe()); err != nil {
			return err
		}
	}
	for _, path := range result.Plan.Remaining {
		if _, err := fmt.Fprintf(out, "Other edits in %s\n", path); err != nil {
			return err
		}
	}
	return nil
}
