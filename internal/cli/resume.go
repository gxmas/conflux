package cli

import (
	"fmt"
	"io"

	"github.com/gxmas/conflux/internal/engine"
	"github.com/gxmas/conflux/internal/rpc"
)

// runResume handles `conflux resume <run>`: a paused run starts and merges
// items again, and items stopped by `pause --now` restart in their
// worktrees.
func runResume(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 || args[0] == "" {
		fmt.Fprintln(stderr, "usage: conflux resume <run>")
		return 2
	}
	return callEngine(rpc.CmdResume, engine.RunArgs{RunID: args[0]}, "resumed "+args[0], stdout, stderr)
}
