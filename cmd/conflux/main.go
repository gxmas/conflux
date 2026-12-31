// Command conflux runs a work unit the workflow 1 way.
package main

import (
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/gxmas/conflux/internal/agentcli"
)

// version is set at build time with -ldflags "-X main.version=...".
var version = "dev"

func main() {
	os.Exit(dispatch(os.Args, os.Stdout, os.Stderr))
}

// dispatch picks the command from the program name: run as conflux-agent
// (through a symlink the engine puts on the agent's PATH) it is the agent
// command, otherwise the conflux CLI.
func dispatch(argv []string, stdout, stderr io.Writer) int {
	if len(argv) == 0 {
		return run(nil, stdout, stderr)
	}
	switch strings.TrimSuffix(filepath.Base(argv[0]), ".exe") {
	case "conflux-agent":
		return agentcli.Run(argv[1:], stdout, stderr)
	default:
		return run(argv[1:], stdout, stderr)
	}
}

// run dispatches a subcommand and returns the process exit code.
func run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		usage(stderr)
		return 2
	}
	switch args[0] {
	case "version":
		fmt.Fprintf(stdout, "conflux %s\n", version)
		return 0
	case "profile":
		return runProfile(args[1:], stdout, stderr)
	default:
		fmt.Fprintf(stderr, "conflux: unknown command %q\n", args[0])
		usage(stderr)
		return 2
	}
}

func usage(w io.Writer) {
	fmt.Fprintln(w, "usage: conflux <command>")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "commands:")
	fmt.Fprintln(w, "  profile   draft a repo profile (profile init <repo-dir>)")
	fmt.Fprintln(w, "  version   print the version")
}
