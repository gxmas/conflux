// Package cli is the conflux command line: one table of subcommands, each
// a function of its arguments and output streams that returns the exit
// code. Commands that need the engine get a client from Dial, which starts
// the engine in the background when it isn't running.
package cli

import (
	"errors"
	"flag"
	"fmt"
	"io"

	"github.com/gxmas/conflux/internal/config"
	"github.com/gxmas/conflux/internal/rpc"
)

// Version is printed by `conflux version`. The main package sets it.
var Version = "dev"

// command is one subcommand. To add one, write its function (usually in
// its own file) and add one entry to commands.
type command struct {
	name    string
	summary string // one line for the usage text
	run     func(args []string, stdout, stderr io.Writer) int
}

// commands is the subcommand table, in the order usage lists them. It is
// filled in init because the entries refer to usage, which reads it.
var commands []command

func init() {
	commands = []command{
		{"answer", "answer a question (answer <run> <question-id> <answer>)", runAnswer},
		{"cancel", "stop a run, keeping branches and worktrees (cancel <run>)", runCancel},
		{"clean", "remove a finished or cancelled run's worktrees and state (clean [--yes] <run>)", runClean},
		{"export-proposed", "copy accepted proposals into a unit folder (export-proposed <run> [--to <dir>])", runExportProposed},
		{"pause", "pause a run; --now stops running agents (pause [--now] <run>)", runPause},
		{"profile", "draft a repo profile (profile init <repo-dir>)", runProfile},
		{"resume", "resume a paused run (resume <run>)", runResume},
		{"serve", "run the engine in the foreground", runServe},
		{"start", "start a run of a unit (start <unit-folder>)", runStart},
		{"status", "show runs, items and questions (status [--json] [--follow] [<run>])", runStatus},
		{"version", "print the version", runVersion},
		{"watch", "follow an item's agent transcript (watch <run> <item>)", runWatch},
	}
}

// Run runs the subcommand named by args[0] and returns the exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		usage(stderr)
		return 2
	}
	for _, c := range commands {
		if c.name == args[0] {
			return c.run(args[1:], stdout, stderr)
		}
	}
	fmt.Fprintf(stderr, "conflux: unknown command %q\n", args[0])
	usage(stderr)
	return 2
}

func usage(w io.Writer) {
	fmt.Fprintln(w, "usage: conflux <command>")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "commands:")
	for _, c := range commands {
		fmt.Fprintf(w, "  %-15s %s\n", c.name, c.summary)
	}
}

func runVersion(args []string, stdout, stderr io.Writer) int {
	fmt.Fprintf(stdout, "conflux %s\n", Version)
	return 0
}

// Dial connects to the engine of the Conflux home, starting it in the
// background when its socket is absent. Every command that talks to the
// engine goes through it.
func Dial() (*rpc.Client, error) {
	return rpc.Dial(config.Home(), true)
}

// printCallError prints the error of an engine call made by command cmd:
// the engine's own message when the engine refused, else the call error.
func printCallError(stderr io.Writer, cmd string, err error) {
	var re *rpc.RemoteError
	if errors.As(err, &re) {
		fmt.Fprintf(stderr, "conflux: %s\n", re.Msg)
		return
	}
	fmt.Fprintf(stderr, "conflux %s: %v\n", cmd, err)
}

// errUsage is returned by parseRunFlag for arguments that don't fit the
// command; the usage line is already printed.
var errUsage = errors.New("bad usage")

// parseRunFlag parses the arguments of a command that takes one run and
// one boolean flag, in either order. It prints usage and returns
// flag.ErrHelp for -h, or errUsage for anything else that doesn't fit.
func parseRunFlag(args []string, stderr io.Writer, usage, name, help string) (runID string, set bool, err error) {
	fs := flag.NewFlagSet("conflux", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { fmt.Fprintln(stderr, usage) }
	f := fs.Bool(name, false, help)
	var runs []string
	for {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return "", false, err
			}
			return "", false, errUsage
		}
		if fs.NArg() == 0 {
			break
		}
		runs = append(runs, fs.Arg(0))
		args = fs.Args()[1:]
	}
	if len(runs) != 1 || runs[0] == "" {
		fs.Usage()
		return "", false, errUsage
	}
	return runs[0], *f, nil
}

// usageExit is the exit code for an error of parseRunFlag: 0 for -h, else
// 2.
func usageExit(err error) int {
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	return 2
}

// callEngine sends cmd with args to the engine and prints done when it
// succeeds. It returns the exit code: 0, or 1 when the engine can't be
// reached or refuses (its message is printed).
func callEngine(cmd string, args any, done string, stdout, stderr io.Writer) int {
	client, err := Dial()
	if err != nil {
		fmt.Fprintf(stderr, "conflux %s: %v\n", cmd, err)
		return 1
	}
	defer client.Close()
	if err := client.Call(cmd, args, nil); err != nil {
		printCallError(stderr, cmd, err)
		return 1
	}
	fmt.Fprintln(stdout, done)
	return 0
}
