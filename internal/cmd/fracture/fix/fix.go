// Package fix implements the fracture fix command.
package fix

import (
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"github.com/nnutter/fracture/internal/gitchange"
	"github.com/nnutter/fracture/internal/split"
)

type options struct {
	dryRun bool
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
	repo, err := gitchange.Open(path)
	if err != nil {
		return err
	}
	result, err := split.Fix(cmd.Context(), repo, o.dryRun)
	if err != nil {
		return err
	}
	return report(cmd.OutOrStdout(), result)
}

// NewCommand creates the fix subcommand.
func NewCommand() *cobra.Command {
	opts := new(options)
	cmd := new(cobra.Command{
		Use:   "fix",
		Short: "Split local renames out of HEAD",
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
	for _, rename := range result.Plan.Renames {
		if _, err := fmt.Fprintf(out, "%s:%d: %s\n", rename.Path(), rename.Line(), rename.Describe()); err != nil {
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
