package cli

import (
	"fmt"
	"io"
	"path/filepath"

	"github.com/gxmas/conflux/internal/engine"
	"github.com/gxmas/conflux/internal/rpc"
)

// runExportProposed handles `conflux export-proposed [--json] <run> [--to
// <dir>]`: the engine copies the run's accepted proposals into <dir>/items
// (the run's unit folder when --to is not given) and the files written are
// printed, one per line, or with --json as {"files": [...]}. The engine
// refuses, writing nothing, when one of the files already exists.
func runExportProposed(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet(stderr, "usage: conflux export-proposed [--json] <run> [--to <dir>]")
	to := fs.String("to", "", "the folder whose items/ gets the files (default: the run's unit folder)")
	asJSON := fs.Bool("json", false, jsonFlagHelp)
	runID, err := parseOne(fs, args)
	if err != nil {
		return usageExit(err)
	}
	in := engine.ExportArgs{RunID: runID}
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
	if *asJSON {
		if out.Files == nil {
			out.Files = []string{} // "files" is a list, never null
		}
		return printJSON(stdout, stderr, out)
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
