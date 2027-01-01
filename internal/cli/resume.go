package cli

import (
	"io"

	"github.com/gxmas/conflux/internal/engine"
	"github.com/gxmas/conflux/internal/rpc"
)

// runResume handles `conflux resume [--json] <run>`: a paused run starts
// and merges items again, and items stopped by `pause --now` restart in
// their worktrees.
func runResume(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet(stderr, "usage: conflux resume [--json] <run>")
	asJSON := fs.Bool("json", false, jsonFlagHelp)
	runID, err := parseOne(fs, args)
	if err != nil {
		return usageExit(err)
	}
	return callControl(rpc.CmdResume, engine.RunArgs{RunID: runID}, runID, "resumed", *asJSON, stdout, stderr)
}
