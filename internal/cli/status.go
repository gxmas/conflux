package cli

import (
	"fmt"
	"io"
	"strings"
	"text/tabwriter"

	"github.com/gxmas/conflux/internal/config"
	"github.com/gxmas/conflux/internal/engine"
)

// statusUsage is the usage of status.
const statusUsage = "usage: conflux status [--json] [--follow] [<run>]\n       conflux status --report [--json] <run>"

// runStatus handles `conflux status [--json] [--follow] [<run>]` and
// `conflux status --report [--json] <run>`. It reads the runs' files
// directly and never talks to the engine, so it works while the engine is
// down. It exits 1 when a run can't be read (the others are
// still printed). With --follow it prints the status again each time an
// event is appended, until interrupted. With --report it writes the run's
// unit report (printReport) instead.
func runStatus(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet(stderr, statusUsage)
	asJSON := fs.Bool("json", false, jsonFlagHelp)
	follow := fs.Bool("follow", false, "print the status again after each new event")
	report := fs.Bool("report", false, "write the run's unit report to its report.md and print it")
	runs, err := parseFlags(fs, args)
	if err != nil {
		return usageExit(err)
	}
	if len(runs) > 1 || (*report && (*follow || len(runs) == 0)) {
		fs.Usage()
		return 2
	}
	if *report {
		return printReport(runs[0], *asJSON, stdout, stderr)
	}
	runID := ""
	if len(runs) == 1 {
		runID = runs[0]
	}

	if *follow {
		return followStatus(config.Home(), runID, *asJSON, stdout, stderr)
	}

	st, err := engine.ReadStatus(config.Home(), runID)
	if err != nil {
		fmt.Fprintf(stderr, "conflux: %v\n", err)
		return 1
	}
	if *asJSON {
		if code := printJSON(stdout, stderr, st); code != 0 {
			return code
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

// reportResult is the --json output of status --report: the run, the
// path of the report.md written and the report.
type reportResult struct {
	RunID  string `json:"run_id"`
	Path   string `json:"path"`
	Report string `json:"report"`
}

// printReport writes the unit report of runID (engine.WriteRunReport) and
// prints it, or its reportResult with asJSON. It returns the exit code.
func printReport(runID string, asJSON bool, stdout, stderr io.Writer) int {
	path, text, err := engine.WriteRunReport(config.Home(), runID)
	if err != nil {
		fmt.Fprintf(stderr, "conflux: %v\n", err)
		return 1
	}
	if asJSON {
		return printJSON(stdout, stderr, reportResult{RunID: runID, Path: path, Report: text})
	}
	fmt.Fprint(stdout, text)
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
			id := it.ID
			if it.Proposed {
				id += " (proposed)"
			}
			fmt.Fprintf(tw, "  %s\t%s\t%s\tattempt %d\t%s\n", id, it.Repo, it.State, it.Attempt, it.Worktree)
		}
		tw.Flush()
		if len(r.SourceChanged) > 0 {
			fmt.Fprintf(w, "  %s\n", sourceChangedWarning(r.SourceChanged))
		}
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

// sourceChangedWarning is the line status prints for a run whose unit folder
// was edited after it started.
func sourceChangedWarning(items []string) string {
	return "unit folder changed after start: " + strings.Join(items, ", ") +
		"; changes are not applied in this version"
}
