package cli

import (
	"fmt"
	"io"
	"path/filepath"

	"github.com/gxmas/conflux/internal/engine"
	"github.com/gxmas/conflux/internal/rpc"
)

// runStart handles `conflux start [--json] <unit-folder>`: the engine
// checks the unit and starts a run; the run ID is printed, with each of
// the engine's warnings on stderr, or with --json the engine's reply
// ({"run_id": ..., "warnings": [...]}). A refused unit prints the engine's
// message listing every problem and exits 1.
func runStart(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet(stderr, "usage: conflux start [--json] <unit-folder>")
	asJSON := fs.Bool("json", false, jsonFlagHelp)
	folder, err := parseOne(fs, args)
	if err != nil {
		return usageExit(err)
	}
	// The engine runs in another directory: send an absolute path.
	dir, err := filepath.Abs(folder)
	if err != nil {
		fmt.Fprintf(stderr, "conflux start: %v\n", err)
		return 1
	}
	client, err := Dial()
	if err != nil {
		fmt.Fprintf(stderr, "conflux start: %v\n", err)
		return 1
	}
	defer client.Close()
	var out engine.StartData
	if err := client.Call(rpc.CmdStart, engine.StartArgs{Folder: dir}, &out); err != nil {
		printCallError(stderr, "start", err)
		return 1
	}
	if *asJSON {
		return printJSON(stdout, stderr, out)
	}
	fmt.Fprintf(stdout, "started run %s\n", out.RunID)
	for _, w := range out.Warnings {
		fmt.Fprintf(stderr, "warning: %s\n", w)
	}
	return 0
}
