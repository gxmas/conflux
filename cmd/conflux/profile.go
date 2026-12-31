package main

import (
	"errors"
	"flag"
	"fmt"
	"io"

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

// runProfileInit handles `conflux profile init <repo-dir> [--name <name>]
// [--write]`: it prints a draft profile, or with --write creates
// <repo-dir>/.conflux.yaml, never replacing an existing file.
func runProfileInit(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("conflux profile init", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { profileUsage(stderr) }
	name := fs.String("name", "", "repo name used in comments (default: the directory's name)")
	write := fs.Bool("write", false, "write <repo-dir>/"+profile.FileName+" (only when it doesn't exist)")

	// Flags may come before or after the directory.
	var dirs []string
	for {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return 0
			}
			return 2
		}
		args = fs.Args()
		if len(args) == 0 {
			break
		}
		dirs = append(dirs, args[0])
		args = args[1:]
	}
	if len(dirs) != 1 {
		fmt.Fprintln(stderr, "conflux profile init: want exactly one <repo-dir>")
		profileUsage(stderr)
		return 2
	}

	if *write {
		path, err := profile.WriteDraft(dirs[0], *name)
		if err != nil {
			fmt.Fprintf(stderr, "conflux: %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "wrote %s; review it before committing\n", path)
		return 0
	}
	data, err := profile.Draft(dirs[0], *name)
	if err != nil {
		fmt.Fprintf(stderr, "conflux: %v\n", err)
		return 1
	}
	stdout.Write(data)
	return 0
}

func profileUsage(w io.Writer) {
	fmt.Fprintln(w, "usage: conflux profile init <repo-dir> [--name <name>] [--write]")
	fmt.Fprintln(w, "")
	fmt.Fprintln(w, "Prints a draft "+profile.FileName+" for the repo, detected from its build files.")
	fmt.Fprintln(w, "--write creates <repo-dir>/"+profile.FileName+" instead; it never replaces a file.")
}
