package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/engine"
	"github.com/gxmas/conflux/internal/eventlog"
)

// interruptContext returns the context that follow commands run under: it
// ends on SIGINT or SIGTERM. Tests replace it.
var interruptContext = func() (context.Context, context.CancelFunc) {
	return signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
}

// followSettle is how long followStatus waits for more events after one
// arrives before it reprints, so a burst of events gives one table.
var followSettle = 50 * time.Millisecond

// followStatus prints the status of runID (every run when empty) and
// prints it again after each batch of new events, until interrupted (exit
// 0). Runs created after it starts are not picked up. A log that can't be
// followed any more (corrupt, newer format) ends it with exit 1.
func followStatus(home, runID string, asJSON bool, stdout, stderr io.Writer) int {
	ctx, stop := interruptContext()
	defer stop()

	var ids []string
	if runID != "" {
		ids = []string{runID}
	} else {
		all, err := engine.ListRuns(home)
		if err != nil {
			fmt.Fprintf(stderr, "conflux: %v\n", err)
			return 1
		}
		ids = all
	}

	type update struct {
		run string
		ok  bool // false: the run's channel closed
	}
	updates := make(chan update)
	for _, id := range ids {
		path := filepath.Join(engine.RunDir(home, id), core.EventsFile)
		var from int64 = 1
		if events, err := eventlog.ReadAll(path); err == nil && len(events) > 0 {
			from = events[len(events)-1].Seq + 1
		}
		ch, err := eventlog.Follow(ctx, path, from)
		if err != nil {
			fmt.Fprintf(stderr, "conflux: run %s: %v\n", id, err)
			return 1
		}
		go func(id string) {
			for range ch {
				select {
				case updates <- update{run: id, ok: true}:
				case <-ctx.Done():
					return
				}
			}
			select {
			case updates <- update{run: id}:
			case <-ctx.Done():
			}
		}(id)
	}

	show := func() bool {
		st, err := engine.ReadStatus(home, runID)
		if err != nil {
			fmt.Fprintf(stderr, "conflux: %v\n", err)
			return false
		}
		if asJSON {
			if err := json.NewEncoder(stdout).Encode(st); err != nil {
				fmt.Fprintf(stderr, "conflux: %v\n", err)
				return false
			}
			return true
		}
		fmt.Fprintf(stdout, "-- %s\n", time.Now().Format("15:04:05"))
		printStatus(stdout, st)
		return true
	}
	if !show() {
		return 1
	}

	for {
		var u update
		select {
		case <-ctx.Done():
			return 0
		case u = <-updates:
		}
		// Collect the rest of a burst.
		settle := time.After(followSettle)
	burst:
		for u.ok {
			select {
			case <-ctx.Done():
				return 0
			case u = <-updates:
			case <-settle:
				break burst
			}
		}
		if !u.ok {
			if ctx.Err() != nil {
				return 0
			}
			fmt.Fprintf(stderr, "conflux: run %s: event log can't be followed (corrupt or written by a newer version)\n", u.run)
			return 1
		}
		if !show() {
			return 1
		}
	}
}
