// Package cli wires the fracture command tree to Fang.
package cli

import (
	"context"
	"errors"
	"io"

	"charm.land/fang/v2"
	"github.com/spf13/cobra"

	"github.com/nnutter/fracture/internal/cmd/fracture/check"
	"github.com/nnutter/fracture/internal/cmd/fracture/fix"
	"github.com/nnutter/fracture/internal/metrics"
)

// NewRootCmd builds the fracture command.
func NewRootCmd(version string, run *metrics.Run) *cobra.Command {
	root := new(cobra.Command{
		Use:     "fracture",
		Short:   "Separate Go refactors from other edits",
		Version: version,
		Args:    cobra.NoArgs,
		PersistentPreRunE: func(cmd *cobra.Command, _ []string) error {
			noMetrics, err := cmd.Flags().GetBool("no-metrics")
			if err != nil {
				return err
			}
			run.SetNoMetrics(noMetrics)
			return nil
		},
	})
	root.PersistentFlags().Bool("no-metrics", false, "disable writing run metrics to the local JSONL log")
	root.PersistentFlags().String("repo", ".", "path to the Git repository")
	root.AddCommand(check.NewCommand(run), fix.NewCommand(run))
	return root
}

// Execute runs the command tree using Fang.
func Execute(ctx context.Context, args []string, stdout, stderr io.Writer, version string) error {
	run := metrics.NewRun(version)
	root := NewRootCmd(version, run)
	root.SetArgs(args)
	root.SetOut(stdout)
	root.SetErr(stderr)
	err := fang.Execute(ctx, root, fang.WithVersion(version), fang.WithErrorHandler(renderError))
	run.Finish(ExitCode(err), stderr)
	return err
}

// ExitCode maps command outcomes to the process exit status.
func ExitCode(err error) int {
	switch {
	case err == nil:
		return 0
	case errors.Is(err, check.ErrMixed):
		return 1
	default:
		return 2
	}
}

func renderError(w io.Writer, styles fang.Styles, err error) {
	if !errors.Is(err, check.ErrMixed) {
		fang.DefaultErrorHandler(w, styles, err)
	}
}
