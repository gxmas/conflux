package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/signal"
	"syscall"

	"github.com/gxmas/conflux/internal/agent/noop"
	"github.com/gxmas/conflux/internal/config"
	"github.com/gxmas/conflux/internal/engine"
	"github.com/gxmas/conflux/internal/notify"
)

// runServe handles `conflux serve [--json]`: it runs the engine, with the
// configured notifiers and the fake-noop adapter available to dry runs
// (`agent: fake-noop` in the config), until SIGINT or SIGTERM. A second engine for the
// same home exits 1 with "engine already running (pid N)". It prints
// nothing on stdout, so --json is accepted and changes nothing; the engine
// logs to stderr.
func runServe(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet(stderr, "usage: conflux serve [--json]")
	fs.Bool("json", false, "accepted for uniformity; serve prints nothing on stdout")
	if err := parseNone(fs, args); err != nil {
		return usageExit(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	e := engine.New(config.Home(), stderr)
	e.SetNotifiers(configuredNotifiers(stderr)...)
	e.RegisterAdapter(noop.Name, noop.New())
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
