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
	"github.com/gxmas/conflux/internal/notify"
)

// runServe handles `conflux serve`: it runs the engine, with the configured
// notifiers, until SIGINT or SIGTERM. A second engine for the same home
// exits 1 with "engine already running (pid N)".
func runServe(args []string, stdout, stderr io.Writer) int {
	if len(args) != 0 {
		fmt.Fprintln(stderr, "usage: conflux serve")
		return 2
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	e := engine.New(config.Home(), stderr)
	e.SetNotifiers(configuredNotifiers(stderr)...)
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

// configuredNotifiers returns the notifiers the engine config names (the
// desktop notifier when it names none). A config that can't be read, or
// unknown names, are reported on stderr and the engine goes on: notifiers
// are never fatal.
func configuredNotifiers(stderr io.Writer) []notify.Notifier {
	var names []string
	if cfg, err := config.Load(); err != nil {
		fmt.Fprintf(stderr, "conflux serve: %v; using the default notifiers\n", err)
	} else {
		names = cfg.Notifiers
	}
	ns, err := notify.ByName(names)
	if err != nil {
		fmt.Fprintf(stderr, "conflux serve: %v\n", err)
	}
	return ns
}
