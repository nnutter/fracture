// Command fracture separates Go refactors from other edits.
package main

import (
	"cmp"
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/nnutter/fracture/internal/cli"
)

// version is the binary version reported by --version.
// Override it when building:
//
//	go build -ldflags "-X main.version=v1.2.3" .
var version string

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := cli.Execute(ctx, os.Args[1:], os.Stdout, os.Stderr, cmp.Or(version, "dev")); err != nil {
		os.Exit(cli.ExitCode(err))
	}
}
