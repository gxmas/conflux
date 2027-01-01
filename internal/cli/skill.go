package cli

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/gxmas/conflux/skill"
)

// defaultSkillDir is where `conflux skill install` puts SKILL.md without
// --dir, relative to the home directory: Claude Code's user skills.
var defaultSkillDir = filepath.Join(".claude", "skills", "conflux")

const skillUsage = "usage: conflux skill install [--dir <path>] [--force] [--json]"

// skillResult is the --json output of skill install. Written is false when
// the file was already there with the same content.
type skillResult struct {
	Path    string `json:"path"`
	Written bool   `json:"written"`
}

// runSkill handles `conflux skill <subcommand>`.
func runSkill(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] != "install" {
		fmt.Fprintln(stderr, skillUsage)
		return 2
	}
	return runSkillInstall(args[1:], stdout, stderr)
}

// runSkillInstall handles `conflux skill install [--dir <path>] [--force]
// [--json]`: it writes the embedded SKILL.md into <path>
// (~/.claude/skills/conflux by default), creating the folder. A file
// already there with other content is left alone and the command exits 1,
// unless --force is given.
func runSkillInstall(args []string, stdout, stderr io.Writer) int {
	flags := newFlagSet(stderr, skillUsage)
	dir := flags.String("dir", "", "folder to write "+skill.FileName+" into (default: ~/"+defaultSkillDir+")")
	force := flags.Bool("force", false, "replace a different "+skill.FileName+" already there")
	asJSON := flags.Bool("json", false, jsonFlagHelp)
	if err := parseNone(flags, args); err != nil {
		return usageExit(err)
	}
	if *dir == "" {
		home, err := os.UserHomeDir()
		if err != nil {
			fmt.Fprintf(stderr, "conflux skill install: %v\n", err)
			return 1
		}
		*dir = filepath.Join(home, defaultSkillDir)
	}
	res, err := installSkill(*dir, *force)
	if err != nil {
		fmt.Fprintf(stderr, "conflux skill install: %v\n", err)
		return 1
	}
	if *asJSON {
		return printJSON(stdout, stderr, res)
	}
	if res.Written {
		fmt.Fprintf(stdout, "installed %s\n", res.Path)
	} else {
		fmt.Fprintf(stdout, "%s is already up to date\n", res.Path)
	}
	return 0
}

// installSkill writes skill.Content to dir/SKILL.md, creating dir. It
// writes nothing when the file already holds that content, and returns an
// error without writing when the file holds other content and force is
// false.
func installSkill(dir string, force bool) (skillResult, error) {
	res := skillResult{Path: filepath.Join(dir, skill.FileName)}
	old, err := os.ReadFile(res.Path)
	switch {
	case err == nil && bytes.Equal(old, skill.Content):
		return res, nil
	case err == nil && !force:
		return res, fmt.Errorf("%s exists with other content; use --force to replace it", res.Path)
	case err != nil && !errors.Is(err, fs.ErrNotExist):
		return res, err
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return res, err
	}
	if err := os.WriteFile(res.Path, skill.Content, 0o644); err != nil {
		return res, err
	}
	res.Written = true
	return res, nil
}
