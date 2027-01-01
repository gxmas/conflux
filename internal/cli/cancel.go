package cli

import (
	"io"

	"github.com/gxmas/conflux/internal/engine"
	"github.com/gxmas/conflux/internal/rpc"
)

// runCancel handles `conflux cancel [--json] <run>`: every agent of the run
// stops and nothing more happens in it. Branches and worktrees are kept;
// `conflux clean` removes the worktrees.
func runCancel(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet(stderr, "usage: conflux cancel [--json] <run>")
	asJSON := fs.Bool("json", false, jsonFlagHelp)
	runID, err := parseOne(fs, args)
	if err != nil {
		return usageExit(err)
	}
	return callControl(rpc.CmdCancel, engine.RunArgs{RunID: runID}, runID, "cancelled", *asJSON, stdout, stderr)
}
