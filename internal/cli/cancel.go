package cli

import (
	"fmt"
	"io"

	"github.com/gxmas/conflux/internal/engine"
	"github.com/gxmas/conflux/internal/rpc"
)

// runCancel handles `conflux cancel <run>`: every agent of the run stops
// and nothing more happens in it. Branches and worktrees are kept;
// `conflux clean` removes the worktrees.
func runCancel(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 || args[0] == "" {
		fmt.Fprintln(stderr, "usage: conflux cancel <run>")
		return 2
	}
	return callEngine(rpc.CmdCancel, engine.RunArgs{RunID: args[0]}, "cancelled "+args[0], stdout, stderr)
}
