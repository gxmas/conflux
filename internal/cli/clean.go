package cli

import (
	"bufio"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/gxmas/conflux/internal/engine"
	"github.com/gxmas/conflux/internal/rpc"
)

// stdin is where clean reads its confirmation. Tests replace it.
var stdin io.Reader = os.Stdin

// runClean handles `conflux clean [--yes] <run>`: after the human confirms
// (--yes skips the question), the engine removes the worktrees and saved
// state of a complete or cancelled run. Branches are kept. Anything but
// "y" or "yes" cleans nothing and exits 1.
func runClean(args []string, stdout, stderr io.Writer) int {
	runID, yes, err := parseRunFlag(args, stderr, "usage: conflux clean [--yes] <run>", "yes", "do not ask for confirmation")
	if err != nil {
		return usageExit(err)
	}
	if !yes {
		fmt.Fprintf(stdout, "Remove the worktrees and saved state of run %s? Branches are kept. [y/N] ", runID)
		line, _ := bufio.NewReader(stdin).ReadString('\n')
		if answer := strings.ToLower(strings.TrimSpace(line)); answer != "y" && answer != "yes" {
			fmt.Fprintln(stderr, "conflux: not cleaned")
			return 1
		}
	}
	return callEngine(rpc.CmdClean, engine.RunArgs{RunID: runID}, "cleaned "+runID, stdout, stderr)
}
