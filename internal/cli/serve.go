package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/gxmas/conflux/internal/config"
	"github.com/gxmas/conflux/internal/engine"
)

// runServe handles `conflux serve`: it runs the engine until SIGINT or
// SIGTERM. A second engine for the same home exits 1 with "engine already
// running (pid N)".
func runServe(args []string, stdout, stderr io.Writer) int {
	if len(args) != 0 {
		fmt.Fprintln(stderr, "usage: conflux serve")
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	e := engine.New(config.Home(), stderr)
	if err := e.ListenAndServe(ctx); err != nil {
		if errors.Is(err, engine.ErrAlreadyRunning) {
			fmt.Fprintf(stderr, "conflux: %v\n", err)
		} else {
			fmt.Fprintf(stderr, "conflux serve: %v\n", err)
		}
		return 1
	}
	return 0
}
