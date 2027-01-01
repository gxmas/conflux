// Package cli is the conflux command line: one table of subcommands, each
// a function of its arguments and output streams that returns the exit
// code. Commands that need the engine get a client from Dial, which starts
// the engine in the background when it isn't running.
package cli

import (
	"encoding/json"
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
		{"skill", "install the agent skill (skill install [--dir <path>] [--force])", runSkill},
		{"start", "start a run of a unit (start <unit-folder>)", runStart},
		{"status", "show runs, items and questions (status [--follow] [<run>]), or write a run's report (status --report <run>)", runStatus},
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
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Every command takes --json to print JSON (see docs/cli-json.md).")
}

// versionResult is the --json output of version.
type versionResult struct {
	Version string `json:"version"`
}

// runVersion handles `conflux version [--json]`.
func runVersion(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet(stderr, "usage: conflux version [--json]")
	asJSON := fs.Bool("json", false, jsonFlagHelp)
	if err := parseNone(fs, args); err != nil {
		return usageExit(err)
	}
	if *asJSON {
		return printJSON(stdout, stderr, versionResult{Version: Version})
	}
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

// errUsage is returned by the parse helpers below for arguments that
// don't fit the command; the reason or the usage line is already printed.
var errUsage = errors.New("bad usage")

// jsonFlagHelp is the help text of every command's --json flag.
const jsonFlagHelp = "print JSON (see docs/cli-json.md)"

// newFlagSet returns a flag set for a command whose usage line is usage,
// printing to stderr.
func newFlagSet(stderr io.Writer, usage string) *flag.FlagSet {
	fs := flag.NewFlagSet("conflux", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { fmt.Fprintln(stderr, usage) }
	return fs
}

// parseFlags parses args with fs, flags before, between or after the
// positional arguments, and returns the positional arguments. It returns
// flag.ErrHelp for -h, or errUsage for a flag fs rejects.
func parseFlags(fs *flag.FlagSet, args []string) ([]string, error) {
	var pos []string
	for {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return nil, err
			}
			return nil, errUsage
		}
		if fs.NArg() == 0 {
			return pos, nil
		}
		pos = append(pos, fs.Arg(0))
		args = fs.Args()[1:]
	}
}

// parseOne parses the arguments of a command that takes exactly one
// positional argument (a run, a unit folder, a repo) and the flags defined
// on fs, in any order. It prints the usage and returns errUsage when there
// isn't exactly one non-empty positional argument.
func parseOne(fs *flag.FlagSet, args []string) (string, error) {
	pos, err := parseFlags(fs, args)
	if err != nil {
		return "", err
	}
	if len(pos) != 1 || pos[0] == "" {
		fs.Usage()
		return "", errUsage
	}
	return pos[0], nil
}

// parseNone parses the arguments of a command that takes only the flags
// defined on fs. It prints the usage and returns errUsage for any
// positional argument.
func parseNone(fs *flag.FlagSet, args []string) error {
	pos, err := parseFlags(fs, args)
	if err != nil {
		return err
	}
	if len(pos) != 0 {
		fs.Usage()
		return errUsage
	}
	return nil
}

// usageExit is the exit code for an error of parseFlags, parseOne or
// parseNone: 0 for -h, else 2.
func usageExit(err error) int {
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	return 2
}

// printJSON writes v to stdout as indented JSON, the form every --json
// output but the followed ones takes. It returns the exit code: 0, or 1
// when v can't be encoded.
func printJSON(stdout, stderr io.Writer, v any) int {
	enc := json.NewEncoder(stdout)
	enc.SetIndent("", "  ")
	if err := enc.Encode(v); err != nil {
		fmt.Fprintf(stderr, "conflux: %v\n", err)
		return 1
	}
	return 0
}

// controlResult is the --json output of pause, resume, cancel and clean.
// Result is the word the text output starts with: "paused", "resumed",
// "cancelled" or "cleaned".
type controlResult struct {
	RunID  string `json:"run_id"`
	Result string `json:"result"`
}

// callControl sends the control command cmd for run runID to the engine
// and, when it succeeds, prints "<result> <run>", or a controlResult when
// asJSON is set. It returns the exit code: 0, or 1 when the engine can't
// be reached or refuses (its message is printed).
func callControl(cmd string, args any, runID, result string, asJSON bool, stdout, stderr io.Writer) int {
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
	if asJSON {
		return printJSON(stdout, stderr, controlResult{RunID: runID, Result: result})
	}
	fmt.Fprintln(stdout, result, runID)
	return 0
}
