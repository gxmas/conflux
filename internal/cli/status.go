package cli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"text/tabwriter"

	"github.com/gxmas/conflux/internal/config"
	"github.com/gxmas/conflux/internal/engine"
)

// runStatus handles `conflux status [--json] [<run>]`. It reads the runs'
// files directly and never talks to the engine, so it works while the
// engine is down. It exits 1 when a run can't be read (the others are still
// printed).
func runStatus(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("conflux status", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { fmt.Fprintln(stderr, "usage: conflux status [--json] [<run>]") }
	asJSON := fs.Bool("json", false, "print JSON")

	// Flags may come before or after the run.
	var runs []string
	for {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return 0
			}
			return 2
		}
		args = fs.Args()
		if len(args) == 0 {
			break
		}
		runs = append(runs, args[0])
		args = args[1:]
	}
	if len(runs) > 1 {
		fs.Usage()
		return 2
	}
	runID := ""
	if len(runs) == 1 {
		runID = runs[0]
	}

	st, err := engine.ReadStatus(config.Home(), runID)
	if err != nil {
		fmt.Fprintf(stderr, "conflux: %v\n", err)
		return 1
	}
	if *asJSON {
		enc := json.NewEncoder(stdout)
		enc.SetIndent("", "  ")
		if err := enc.Encode(st); err != nil {
			fmt.Fprintf(stderr, "conflux: %v\n", err)
			return 1
		}
	} else {
		printStatus(stdout, st)
	}
	for _, r := range st.Runs {
		if r.Error != "" {
			return 1
		}
	}
	return 0
}

func printStatus(w io.Writer, st *engine.Status) {
	if len(st.Runs) == 0 {
		fmt.Fprintln(w, "no runs")
		return
	}
	for i, r := range st.Runs {
		if i > 0 {
			fmt.Fprintln(w)
		}
		fmt.Fprintf(w, "%s  %s  %s\n", r.RunID, r.Unit, r.State)
		if r.Error != "" {
			fmt.Fprintf(w, "  error: %s\n", r.Error)
		}
		tw := tabwriter.NewWriter(w, 0, 4, 2, ' ', 0)
		for _, it := range r.Items {
			fmt.Fprintf(tw, "  %s\t%s\t%s\tattempt %d\t%s\n", it.ID, it.Repo, it.State, it.Attempt, it.Worktree)
		}
		tw.Flush()
		for _, q := range r.Questions {
			if q.Answered {
				continue
			}
			about := "unit"
			if q.Item != "" {
				about = q.Item
			}
			fmt.Fprintf(w, "  question %s (%s): %s\n", q.ID, about, q.Text)
			for _, o := range q.Options {
				fmt.Fprintf(w, "    - %s\n", o)
			}
			if q.Recommendation != "" {
				fmt.Fprintf(w, "    recommended: %s\n", q.Recommendation)
			}
		}
	}
}
