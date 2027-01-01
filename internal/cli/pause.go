package cli

import (
	"io"

	"github.com/gxmas/conflux/internal/engine"
	"github.com/gxmas/conflux/internal/rpc"
)

// runPause handles `conflux pause [--now] [--json] <run>`. Without --now,
// running items finish and nothing new starts or merges; with --now, their
// agents are stopped at once and their worktrees kept, for `conflux
// resume`.
func runPause(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet(stderr, "usage: conflux pause [--now] [--json] <run>")
	now := fs.Bool("now", false, "stop running agents at once")
	asJSON := fs.Bool("json", false, jsonFlagHelp)
	runID, err := parseOne(fs, args)
	if err != nil {
		return usageExit(err)
	}
	return callControl(rpc.CmdPause, engine.PauseArgs{RunID: runID, Now: *now}, runID, "paused", *asJSON, stdout, stderr)
}
