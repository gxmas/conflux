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

// runClean handles `conflux clean [--yes] [--json] <run>`: after the human
// confirms (--yes skips the question), the engine removes the worktrees
// and saved state of a complete or cancelled run. Branches are kept.
// Anything but "y" or "yes" cleans nothing and exits 1. --json needs
// --yes, so the question never mixes with the JSON on stdout.
func runClean(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet(stderr, "usage: conflux clean [--yes] [--json] <run>")
	yes := fs.Bool("yes", false, "do not ask for confirmation")
	asJSON := fs.Bool("json", false, jsonFlagHelp)
	runID, err := parseOne(fs, args)
	if err != nil {
		return usageExit(err)
	}
	if *asJSON && !*yes {
		fmt.Fprintln(stderr, "conflux clean: --json needs --yes")
		return 2
	}
	if !*yes {
		fmt.Fprintf(stdout, "Remove the worktrees and saved state of run %s? Branches are kept. [y/N] ", runID)
		line, _ := bufio.NewReader(stdin).ReadString('\n')
		if answer := strings.ToLower(strings.TrimSpace(line)); answer != "y" && answer != "yes" {
			fmt.Fprintln(stderr, "conflux: not cleaned")
			return 1
		}
	}
	return callControl(rpc.CmdClean, engine.RunArgs{RunID: runID}, runID, "cleaned", *asJSON, stdout, stderr)
}
