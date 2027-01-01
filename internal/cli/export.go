package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"path/filepath"

	"github.com/gxmas/conflux/internal/engine"
	"github.com/gxmas/conflux/internal/rpc"
)

// runExportProposed handles `conflux export-proposed <run> [--to <dir>]`:
// the engine copies the run's accepted proposals into <dir>/items (the
// run's unit folder when --to is not given) and the files written are
// printed, one per line. The engine refuses, writing nothing, when one of
// the files already exists.
func runExportProposed(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("conflux export-proposed", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { fmt.Fprintln(stderr, "usage: conflux export-proposed <run> [--to <dir>]") }
	to := fs.String("to", "", "the folder whose items/ gets the files (default: the run's unit folder)")

	// The flag may come before or after the run.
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
	if len(runs) != 1 || runs[0] == "" {
		fs.Usage()
		return 2
	}
	in := engine.ExportArgs{RunID: runs[0]}
	if *to != "" {
		// The engine runs in another directory: send an absolute path.
		dir, err := filepath.Abs(*to)
		if err != nil {
			fmt.Fprintf(stderr, "conflux export-proposed: %v\n", err)
			return 1
		}
		in.To = dir
	}
	client, err := Dial()
	if err != nil {
		fmt.Fprintf(stderr, "conflux export-proposed: %v\n", err)
		return 1
	}
	defer client.Close()
	var out engine.ExportData
	if err := client.Call(rpc.CmdExportProposed, in, &out); err != nil {
		printCallError(stderr, "export-proposed", err)
		return 1
	}
	if len(out.Files) == 0 {
		fmt.Fprintln(stdout, "no accepted proposals to export")
		return 0
	}
	for _, f := range out.Files {
		fmt.Fprintln(stdout, f)
	}
	return 0
}
