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
)

// NewRootCmd builds the fracture command.
func NewRootCmd(version string) *cobra.Command {
	root := new(cobra.Command{
		Use:     "fracture",
		Short:   "Separate Go refactors from other edits",
		Version: version,
		Args:    cobra.NoArgs,
	})
	root.PersistentFlags().String("repo", ".", "path to the Git repository")
	root.AddCommand(check.NewCommand(), fix.NewCommand())
	return root
}

// Execute runs the command tree using Fang.
func Execute(ctx context.Context, args []string, stdout, stderr io.Writer, version string) error {
	root := NewRootCmd(version)
	root.SetArgs(args)
	root.SetOut(stdout)
	root.SetErr(stderr)
	return fang.Execute(ctx, root, fang.WithVersion(version), fang.WithErrorHandler(renderError))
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
