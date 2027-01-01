// Package gitx wraps the git command for the branch, ref and worktree
// operations the engine needs. It shells out to git (os/exec); it never
// touches a remote, and every call runs with GIT_TERMINAL_PROMPT=0 so git
// cannot stop to ask for credentials.
//
// The behaviour it relies on was measured in docs/experiments/e2-git.md.
package gitx

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strconv"
	"strings"
)

// MinVersion is the oldest git release gitx supports, as major, minor.
var MinVersion = [2]int{2, 38}

// ErrRefMoved is returned (wrapped) by UpdateRefCAS when the ref is no
// longer at the expected old value.
var ErrRefMoved = errors.New("ref moved")

// Repo is a git repository, or one of its worktrees, at Dir.
type Repo struct {
	Dir string
}

// Worktree is one record of `git worktree list`.
type Worktree struct {
	Path     string // as git reports it (a resolved real path)
	Head     string // commit SHA; empty for a worktree with no commit yet
	Branch   string // short branch name, without refs/heads/; empty when detached
	Detached bool
}

// Error is a failed git command.
type Error struct {
	Args     []string
	ExitCode int // -1 when git did not run or did not exit normally
	Stderr   string
	Err      error
}

func (e *Error) Error() string {
	msg := strings.TrimSpace(e.Stderr)
	if msg == "" {
		msg = e.Err.Error()
	}
	return fmt.Sprintf("git %s: %s", strings.Join(e.Args, " "), msg)
}

func (e *Error) Unwrap() error { return e.Err }

// run runs git with args in dir and returns its stdout.
func run(dir string, args ...string) ([]byte, error) {
	return runEnv(dir, nil, args...)
}

// runEnv is run with extra environment entries, appended after
// GIT_TERMINAL_PROMPT=0.
func runEnv(dir string, env []string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "GIT_TERMINAL_PROMPT=0")
	cmd.Env = append(cmd.Env, env...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		code := -1
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			code = ee.ExitCode()
		}
		return stdout.Bytes(), &Error{Args: args, ExitCode: code, Stderr: stderr.String(), Err: err}
	}
	return stdout.Bytes(), nil
}

func exitCode(err error) int {
	var ge *Error
	if errors.As(err, &ge) {
		return ge.ExitCode
	}
	return -1
}

// CheckVersion returns an error when git is missing or older than
// MinVersion.
func CheckVersion() error {
	out, err := run("", "version")
	if err != nil {
		return fmt.Errorf("gitx: cannot run git: %w", err)
	}
	major, minor, err := parseVersion(string(out))
	if err != nil {
		return fmt.Errorf("gitx: %w", err)
	}
	if major < MinVersion[0] || (major == MinVersion[0] && minor < MinVersion[1]) {
		return fmt.Errorf("gitx: git %d.%d is too old; need %d.%d or newer",
			major, minor, MinVersion[0], MinVersion[1])
	}
	return nil
}

// parseVersion reads major and minor from `git version` output such as
// "git version 2.50.1 (Apple Git-155)" or "git version 2.39.2.windows.1".
func parseVersion(s string) (major, minor int, err error) {
	fields := strings.Fields(s)
	if len(fields) < 3 || fields[0] != "git" || fields[1] != "version" {
		return 0, 0, fmt.Errorf("unrecognised git version output %q", strings.TrimSpace(s))
	}
	parts := strings.SplitN(fields[2], ".", 3)
	if len(parts) < 2 {
		return 0, 0, fmt.Errorf("unrecognised git version %q", fields[2])
	}
	if major, err = strconv.Atoi(parts[0]); err != nil {
		return 0, 0, fmt.Errorf("unrecognised git version %q", fields[2])
	}
	if minor, err = strconv.Atoi(parts[1]); err != nil {
		return 0, 0, fmt.Errorf("unrecognised git version %q", fields[2])
	}
	return major, minor, nil
}

// checkArg rejects values git would read as an option.
func checkArg(what, value string) error {
	if value == "" {
		return fmt.Errorf("gitx: empty %s", what)
	}
	if strings.HasPrefix(value, "-") {
		return fmt.Errorf("gitx: %s %q starts with '-'", what, value)
	}
	return nil
}

// RevParse resolves ref to a full object SHA.
func (r Repo) RevParse(ref string) (string, error) {
	if err := checkArg("ref", ref); err != nil {
		return "", err
	}
	out, err := run(r.Dir, "rev-parse", "--verify", "--quiet", "--end-of-options", ref)
	if err != nil {
		return "", fmt.Errorf("gitx: cannot resolve %q: %w", ref, err)
	}
	return strings.TrimSpace(string(out)), nil
}

// CommonDir returns the absolute path of the repo's common git directory:
// the folder that holds the objects and refs shared by all its worktrees.
func (r Repo) CommonDir() (string, error) {
	out, err := run(r.Dir, "rev-parse", "--path-format=absolute", "--git-common-dir")
	if err != nil {
		return "", fmt.Errorf("gitx: cannot find the common git dir: %w", err)
	}
	return strings.TrimSpace(string(out)), nil
}

// CreateBranch creates branch name at from. It fails if the branch exists.
func (r Repo) CreateBranch(name, from string) error {
	if err := checkArg("branch name", name); err != nil {
		return err
	}
	if err := checkArg("start point", from); err != nil {
		return err
	}
	if _, err := run(r.Dir, "branch", "--no-track", name, from); err != nil {
		return fmt.Errorf("gitx: create branch %q at %q: %w", name, from, err)
	}
	return nil
}

// BranchExists reports whether refs/heads/<name> exists.
func (r Repo) BranchExists(name string) (bool, error) {
	if err := checkArg("branch name", name); err != nil {
		return false, err
	}
	_, err := run(r.Dir, "show-ref", "--verify", "--quiet", "refs/heads/"+name)
	if err == nil {
		return true, nil
	}
	if exitCode(err) == 1 {
		return false, nil
	}
	return false, fmt.Errorf("gitx: check branch %q: %w", name, err)
}

// AddWorktree creates branch at from and checks it out in a new worktree at
// path. It fails if the branch already exists.
func (r Repo) AddWorktree(path, branch, from string) error {
	if err := checkArg("worktree path", path); err != nil {
		return err
	}
	if err := checkArg("branch name", branch); err != nil {
		return err
	}
	if err := checkArg("start point", from); err != nil {
		return err
	}
	if _, err := run(r.Dir, "worktree", "add", "--no-track", "-b", branch, path, from); err != nil {
		return fmt.Errorf("gitx: add worktree %q on new branch %q at %q: %w", path, branch, from, err)
	}
	return nil
}

// RecreateWorktree moves the existing branch to from and checks it out in
// a new worktree at path, discarding the branch's commits. It first prunes
// the records of worktrees whose folder is gone, so a branch left checked
// out in a deleted worktree can be checked out again.
func (r Repo) RecreateWorktree(path, branch, from string) error {
	if err := checkArg("worktree path", path); err != nil {
		return err
	}
	if err := checkArg("branch name", branch); err != nil {
		return err
	}
	if err := checkArg("start point", from); err != nil {
		return err
	}
	if err := r.PruneWorktrees(); err != nil {
		return err
	}
	if _, err := run(r.Dir, "worktree", "add", "--no-track", "-B", branch, path, from); err != nil {
		return fmt.Errorf("gitx: add worktree %q on branch %q reset to %q: %w", path, branch, from, err)
	}
	return nil
}

// MergeBase returns the best common ancestor of commits a and b.
func (r Repo) MergeBase(a, b string) (string, error) {
	if err := checkArg("commit", a); err != nil {
		return "", err
	}
	if err := checkArg("commit", b); err != nil {
		return "", err
	}
	out, err := run(r.Dir, "merge-base", "--end-of-options", a, b)
	if err != nil {
		return "", fmt.Errorf("gitx: merge base of %q and %q: %w", a, b, err)
	}
	return strings.TrimSpace(string(out)), nil
}

// PruneWorktrees removes the records of worktrees whose folder is gone,
// so their path can hold a new worktree.
func (r Repo) PruneWorktrees() error {
	if _, err := run(r.Dir, "worktree", "prune"); err != nil {
		return fmt.Errorf("gitx: prune worktrees: %w", err)
	}
	return nil
}

// AddDetachedWorktree creates a worktree at path with a detached HEAD at
// commit.
func (r Repo) AddDetachedWorktree(path, commit string) error {
	if err := checkArg("worktree path", path); err != nil {
		return err
	}
	if err := checkArg("commit", commit); err != nil {
		return err
	}
	if _, err := run(r.Dir, "worktree", "add", "--detach", path, commit); err != nil {
		return fmt.Errorf("gitx: add detached worktree %q at %q: %w", path, commit, err)
	}
	return nil
}

// RemoveWorktree removes the worktree at path. Like `git worktree remove`
// without --force, it fails when the worktree has tracked changes or
// untracked (not ignored) files.
func (r Repo) RemoveWorktree(path string) error {
	if err := checkArg("worktree path", path); err != nil {
		return err
	}
	if _, err := run(r.Dir, "worktree", "remove", path); err != nil {
		return fmt.Errorf("gitx: remove worktree %q: %w", path, err)
	}
	return nil
}

// ForceRemoveWorktree removes the worktree at path even when it has
// changes, like `git worktree remove --force`. A worktree whose directory
// is already gone is unregistered.
func (r Repo) ForceRemoveWorktree(path string) error {
	if err := checkArg("worktree path", path); err != nil {
		return err
	}
	if _, err := run(r.Dir, "worktree", "remove", "--force", path); err != nil {
		return fmt.Errorf("gitx: force remove worktree %q: %w", path, err)
	}
	return nil
}

// Worktrees lists the repository's worktrees in git's order: the main
// worktree first, then the linked ones (sorted by path in git 2.50).
func (r Repo) Worktrees() ([]Worktree, error) {
	out, err := run(r.Dir, "worktree", "list", "--porcelain", "-z")
	if err != nil {
		return nil, fmt.Errorf("gitx: list worktrees: %w", err)
	}
	return parseWorktrees(out), nil
}

// parseWorktrees parses `git worktree list --porcelain -z`: each line ends
// in NUL and each record in an extra NUL. Unknown lines (bare, locked,
// prunable, ...) are ignored.
func parseWorktrees(out []byte) []Worktree {
	var list []Worktree
	var cur *Worktree
	for _, line := range strings.Split(string(out), "\x00") {
		if line == "" {
			if cur != nil {
				list = append(list, *cur)
				cur = nil
			}
			continue
		}
		key, val, _ := strings.Cut(line, " ")
		if key == "worktree" {
			if cur != nil {
				list = append(list, *cur)
			}
			cur = &Worktree{Path: val}
			continue
		}
		if cur == nil {
			continue
		}
		switch key {
		case "HEAD":
			cur.Head = val
		case "branch":
			cur.Branch = strings.TrimPrefix(val, "refs/heads/")
		case "detached":
			cur.Detached = true
		}
	}
	if cur != nil {
		list = append(list, *cur)
	}
	return list
}

// UpdateRefCAS sets ref to newSHA only if it is currently at oldSHA. An
// all-zero oldSHA means the ref must not exist yet. It returns an error
// wrapping ErrRefMoved when the ref is elsewhere (or, for a zero oldSHA,
// already exists).
func (r Repo) UpdateRefCAS(ref, newSHA, oldSHA string) error {
	if err := checkArg("ref", ref); err != nil {
		return err
	}
	if err := checkArg("new SHA", newSHA); err != nil {
		return err
	}
	if err := checkArg("old SHA", oldSHA); err != nil {
		return err
	}
	// LC_ALL=C keeps the stderr wording we match on in English.
	_, err := runEnv(r.Dir, []string{"LC_ALL=C"}, "update-ref", ref, newSHA, oldSHA)
	if err == nil {
		return nil
	}
	var ge *Error
	if errors.As(err, &ge) &&
		(strings.Contains(ge.Stderr, "but expected") || strings.Contains(ge.Stderr, "reference already exists")) {
		return fmt.Errorf("gitx: update %s from %s to %s: %w (%s)",
			ref, oldSHA, newSHA, ErrRefMoved, strings.TrimSpace(ge.Stderr))
	}
	return fmt.Errorf("gitx: update %s from %s to %s: %w", ref, oldSHA, newSHA, err)
}

// ChangedFiles lists the paths that differ between the trees of from and
// to, in git's order. Renames are reported as a deletion and an addition,
// so both paths appear.
func (r Repo) ChangedFiles(from, to string) ([]string, error) {
	if err := checkArg("from", from); err != nil {
		return nil, err
	}
	if err := checkArg("to", to); err != nil {
		return nil, err
	}
	out, err := run(r.Dir, "diff-tree", "-r", "-z", "--name-only", "--no-renames", "--no-commit-id", from, to, "--")
	if err != nil {
		return nil, fmt.Errorf("gitx: changed files %s..%s: %w", from, to, err)
	}
	var files []string
	for _, p := range strings.Split(string(out), "\x00") {
		if p != "" {
			files = append(files, p)
		}
	}
	return files, nil
}

// Diff returns the patch from the tree of from to the tree of to, without
// colour or external diff drivers.
func (r Repo) Diff(from, to string) (string, error) {
	if err := checkArg("from", from); err != nil {
		return "", err
	}
	if err := checkArg("to", to); err != nil {
		return "", err
	}
	out, err := run(r.Dir, "diff", "--no-color", "--no-ext-diff", from, to, "--")
	if err != nil {
		return "", fmt.Errorf("gitx: diff %s..%s: %w", from, to, err)
	}
	return string(out), nil
}

// HunkDiff returns the patch of path, relative to r.Dir, with no context
// lines (-U0) and without colour or external diff drivers: from the tree of
// revs[0] to the tree of revs[1], or to the working tree of r.Dir when
// only revs[0] is given.
func (r Repo) HunkDiff(path string, revs ...string) (string, error) {
	for _, rev := range revs {
		if err := checkArg("revision", rev); err != nil {
			return "", err
		}
	}
	args := append([]string{"diff", "--no-color", "--no-ext-diff", "--no-renames", "-U0"}, revs...)
	out, err := run(r.Dir, append(args, "--", path)...)
	if err != nil {
		return "", fmt.Errorf("gitx: diff of %s from %v: %w", path, revs, err)
	}
	return string(out), nil
}

// StatusClean reports whether the worktree at worktree has no changes to
// tracked files, staged or not. Untracked files are not counted.
func (r Repo) StatusClean(worktree string) (bool, error) {
	if worktree == "" {
		return false, errors.New("gitx: empty worktree path")
	}
	out, err := run(worktree, "status", "--porcelain=v1", "-z", "--untracked-files=no", "--ignore-submodules=none")
	if err != nil {
		return false, fmt.Errorf("gitx: status of %q: %w", worktree, err)
	}
	return len(out) == 0, nil
}
