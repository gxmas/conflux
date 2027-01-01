package cli

import (
	"flag"
	"fmt"
	"io"
	"path/filepath"

	"github.com/gxmas/conflux/internal/profile"
)

// runProfile handles `conflux profile <subcommand>`.
func runProfile(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] != "init" {
		profileUsage(stderr)
		return 2
	}
	return runProfileInit(args[1:], stdout, stderr)
}

// profileResult is the --json output of profile init. Path is the
// profile file the draft is for; Written tells whether --write created it.
type profileResult struct {
	Path    string `json:"path"`
	Written bool   `json:"written"`
	Draft   string `json:"draft"`
}

// runProfileInit handles `conflux profile init <repo-dir> [--name <name>]
// [--write] [--json]`: it prints a draft profile, or with --write creates
// <repo-dir>/.conflux.yaml, never replacing an existing file. With --json
// it prints a profileResult either way.
func runProfileInit(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("conflux profile init", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { profileUsage(stderr) }
	name := fs.String("name", "", "repo name used in comments (default: the directory's name)")
	write := fs.Bool("write", false, "write <repo-dir>/"+profile.FileName+" (only when it doesn't exist)")
	asJSON := fs.Bool("json", false, jsonFlagHelp)
	dir, err := parseOne(fs, args)
	if err != nil {
		return usageExit(err)
	}

	res := profileResult{Path: filepath.Join(dir, profile.FileName)}
	if *write {
		if res.Path, err = profile.WriteDraft(dir, *name); err != nil {
			fmt.Fprintf(stderr, "conflux: %v\n", err)
			return 1
		}
		res.Written = true
		if !*asJSON {
			fmt.Fprintf(stdout, "wrote %s; review it before committing\n", res.Path)
			return 0
		}
	}
	data, err := profile.Draft(dir, *name)
	if err != nil {
		fmt.Fprintf(stderr, "conflux: %v\n", err)
		return 1
	}
	if !*asJSON {
		stdout.Write(data)
		return 0
	}
	res.Draft = string(data)
	return printJSON(stdout, stderr, res)
}

func profileUsage(w io.Writer) {
	fmt.Fprintln(w, "usage: conflux profile init <repo-dir> [--name <name>] [--write] [--json]")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Prints a draft "+profile.FileName+" for the repo, detected from its build files.")
	fmt.Fprintln(w, "--write creates <repo-dir>/"+profile.FileName+" instead; it never replaces a file.")
}
