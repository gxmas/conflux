package cli

import (
	"io"

	"github.com/gxmas/conflux/internal/engine"
	"github.com/gxmas/conflux/internal/rpc"
)

// runPause handles `conflux pause [--now] <run>`. Without --now, running
// items finish and nothing new starts or merges; with --now, their agents
// are stopped at once and their worktrees kept, for `conflux resume`.
func runPause(args []string, stdout, stderr io.Writer) int {
	runID, now, err := parseRunFlag(args, stderr, "usage: conflux pause [--now] <run>", "now", "stop running agents at once")
	if err != nil {
		return usageExit(err)
	}
	return callEngine(rpc.CmdPause, engine.PauseArgs{RunID: runID, Now: now}, "paused "+runID, stdout, stderr)
}
