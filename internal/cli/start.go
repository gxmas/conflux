package cli

import (
	"errors"
	"fmt"
	"io"
	"path/filepath"

	"github.com/gxmas/conflux/internal/engine"
	"github.com/gxmas/conflux/internal/rpc"
)

// runStart handles `conflux start <unit-folder>`: the engine checks the
// unit and starts a run; the run ID is printed. A refused unit prints the
// engine's message listing every problem and exits 1.
func runStart(args []string, stdout, stderr io.Writer) int {
	if len(args) != 1 || args[0] == "" {
		fmt.Fprintln(stderr, "usage: conflux start <unit-folder>")
		return 2
	}
	// The engine runs in another directory: send an absolute path.
	dir, err := filepath.Abs(args[0])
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
		var re *rpc.RemoteError
		if errors.As(err, &re) {
			fmt.Fprintf(stderr, "conflux: %s\n", re.Msg)
		} else {
			fmt.Fprintf(stderr, "conflux start: %v\n", err)
		}
		return 1
	}
	fmt.Fprintf(stdout, "started run %s\n", out.RunID)
	return 0
}
