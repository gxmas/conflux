// Command conflux runs a work unit the workflow 1 way.
package main

import (
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/gxmas/conflux/internal/agentcli"
	"github.com/gxmas/conflux/internal/cli"
	"github.com/gxmas/conflux/internal/runcli"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	os.Exit(dispatch(os.Args, os.Stdout, os.Stderr))
}

// dispatch picks the command from the program name: run as conflux-agent
// or conflux-run (through the symlinks the engine puts on the agent's PATH)
// it is that command, otherwise the conflux CLI.
func dispatch(argv []string, stdout, stderr io.Writer) int {
	if len(argv) == 0 {
		return run(nil, stdout, stderr)
	}
	switch strings.TrimSuffix(filepath.Base(argv[0]), ".exe") {
	case "conflux-agent":
		return agentcli.Run(argv[1:], stdout, stderr)
	case "conflux-run":
		return runcli.Run(argv[1:], stdout, stderr)
	default:
		return run(argv[1:], stdout, stderr)
	}
}

// run runs a conflux subcommand (see internal/cli) and returns the process
// exit code.
func run(args []string, stdout, stderr io.Writer) int {
	cli.Version = version
	return cli.Run(args, stdout, stderr)
}
