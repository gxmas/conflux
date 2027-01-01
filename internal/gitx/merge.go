package gitx

import (
	"errors"
	"fmt"
	"strings"
)

// ErrUpToDate is returned (wrapped) by MergeNoFF when the branch is already
// part of HEAD, so there is nothing to merge.
var ErrUpToDate = errors.New("already up to date")

// MergeTreeResult is the outcome of a test merge.
type MergeTreeResult struct {
	Clean     bool
	Tree      string   // tree OID of the merge result; with conflicts it holds conflict markers
	Conflicts []string // conflicted paths, in git's order; empty when Clean
}

// MergeTree merges other into base in memory with
// `git merge-tree --write-tree` and reports whether it is clean. It writes
// the result tree to the object store but touches no ref, index or
// working tree.
func (r Repo) MergeTree(base, other string) (MergeTreeResult, error) {
	if err := checkArg("base", base); err != nil {
		return MergeTreeResult{}, err
	}
	if err := checkArg("other", other); err != nil {
		return MergeTreeResult{}, err
	}
	out, err := run(r.Dir, "merge-tree", "--write-tree", "-z", "--name-only", "--no-messages",
		"--end-of-options", base, other)
	// Exit 0 = clean, exit 1 with a tree OID first = conflicts. Exit 1 with
	// no tree (a bad ref, say) or any other failure is an error.
	if err != nil && exitCode(err) != 1 {
		return MergeTreeResult{}, fmt.Errorf("gitx: merge-tree %s %s: %w", base, other, err)
	}
	fields := strings.Split(string(out), "\x00")
	tree := fields[0]
	if !isOID(tree) {
		if err == nil {
			err = fmt.Errorf("unexpected output %q", out)
		}
		return MergeTreeResult{}, fmt.Errorf("gitx: merge-tree %s %s: %w", base, other, err)
	}
	if err == nil {
		return MergeTreeResult{Clean: true, Tree: tree}, nil
	}
	conflicts := uniqueNonEmpty(fields[1:])
	if len(conflicts) == 0 {
		return MergeTreeResult{}, fmt.Errorf("gitx: merge-tree %s %s: exit 1 without conflicts: %w", base, other, err)
	}
	return MergeTreeResult{Tree: tree, Conflicts: conflicts}, nil
}

// MergeResult is the outcome of MergeNoFF.
type MergeResult struct {
	Commit    string   // the merge commit; empty when there are conflicts
	Conflicts []string // unmerged paths; the merge is left in progress when non-empty
}

// MergeNoFF merges branch into the branch checked out in worktree and
// records a merge commit with message. It runs
// `git merge --no-ff --no-commit` then `git commit -m`, so the repo's
// pre-commit and commit-msg hooks run (`git merge -m` skips pre-commit, see
// docs/experiments/e2-git.md). On conflicts it returns the unmerged paths
// and leaves the merge in progress (MERGE_HEAD set): resolve, stage and
// call CommitMerge, or call AbortMerge. When branch is already merged it
// returns an error wrapping ErrUpToDate. The worktree should be clean.
func MergeNoFF(worktree, branch, message string) (MergeResult, error) {
	if err := checkArg("worktree path", worktree); err != nil {
		return MergeResult{}, err
	}
	if err := checkArg("branch", branch); err != nil {
		return MergeResult{}, err
	}
	if message == "" {
		return MergeResult{}, errors.New("gitx: empty merge message")
	}
	_, mergeErr := run(worktree, "merge", "--no-ff", "--no-commit", "--end-of-options", branch)
	inProgress, err := mergeInProgress(worktree)
	if err != nil {
		return MergeResult{}, err
	}
	if mergeErr != nil {
		if inProgress {
			conflicts, err := unmergedFiles(worktree)
			if err != nil {
				return MergeResult{}, err
			}
			if len(conflicts) > 0 {
				return MergeResult{Conflicts: conflicts}, nil
			}
		}
		return MergeResult{}, fmt.Errorf("gitx: merge %q in %q: %w", branch, worktree, mergeErr)
	}
	if !inProgress {
		return MergeResult{}, fmt.Errorf("gitx: merge %q in %q: %w", branch, worktree, ErrUpToDate)
	}
	commit, err := CommitMerge(worktree, message)
	if err != nil {
		return MergeResult{}, err
	}
	return MergeResult{Commit: commit}, nil
}

// CommitMerge records the merge in progress in worktree with message, once
// its conflicts are resolved and staged, and returns the new commit. Hooks
// run as for any `git commit`. If a hook rejects the commit, the merge is
// left in progress.
func CommitMerge(worktree, message string) (string, error) {
	if err := checkArg("worktree path", worktree); err != nil {
		return "", err
	}
	if message == "" {
		return "", errors.New("gitx: empty merge message")
	}
	inProgress, err := mergeInProgress(worktree)
	if err != nil {
		return "", err
	}
	if !inProgress {
		return "", fmt.Errorf("gitx: commit merge in %q: no merge in progress", worktree)
	}
	if _, err := run(worktree, "commit", "--quiet", "-m", message); err != nil {
		return "", fmt.Errorf("gitx: commit merge in %q: %w", worktree, err)
	}
	return Repo{Dir: worktree}.RevParse("HEAD")
}

// AbortMerge abandons the merge in progress in worktree (`git merge --abort`).
func AbortMerge(worktree string) error {
	if err := checkArg("worktree path", worktree); err != nil {
		return err
	}
	if _, err := run(worktree, "merge", "--abort"); err != nil {
		return fmt.Errorf("gitx: abort merge in %q: %w", worktree, err)
	}
	return nil
}

// ResetHard moves the branch checked out in worktree to commit and makes
// the index and working tree match it (`git reset --hard`). Untracked files
// are kept. It also ends a merge in progress.
func ResetHard(worktree, commit string) error {
	if err := checkArg("worktree path", worktree); err != nil {
		return err
	}
	if err := checkArg("commit", commit); err != nil {
		return err
	}
	// No --end-of-options here: git 2.43 rejects it in reset. checkArg
	// already refuses a leading '-', and "--" marks commit as a revision.
	if _, err := run(worktree, "reset", "--quiet", "--hard", commit, "--"); err != nil {
		return fmt.Errorf("gitx: reset %q to %s: %w", worktree, commit, err)
	}
	return nil
}

// mergeInProgress reports whether worktree has MERGE_HEAD.
func mergeInProgress(worktree string) (bool, error) {
	_, err := run(worktree, "rev-parse", "--quiet", "--verify", "MERGE_HEAD")
	if err == nil {
		return true, nil
	}
	if exitCode(err) == 1 {
		return false, nil
	}
	return false, fmt.Errorf("gitx: check for a merge in %q: %w", worktree, err)
}

// unmergedFiles lists the paths in worktree's index with conflict stages.
func unmergedFiles(worktree string) ([]string, error) {
	out, err := run(worktree, "diff", "--name-only", "-z", "--diff-filter=U")
	if err != nil {
		return nil, fmt.Errorf("gitx: list conflicts in %q: %w", worktree, err)
	}
	return uniqueNonEmpty(strings.Split(string(out), "\x00")), nil
}

func uniqueNonEmpty(list []string) []string {
	var res []string
	seen := map[string]bool{}
	for _, s := range list {
		if s != "" && !seen[s] {
			seen[s] = true
			res = append(res, s)
		}
	}
	return res
}

// isOID reports whether s looks like a full SHA-1 or SHA-256 object name.
func isOID(s string) bool {
	if len(s) != 40 && len(s) != 64 {
		return false
	}
	for _, c := range s {
		if !(c >= '0' && c <= '9' || c >= 'a' && c <= 'f') {
			return false
		}
	}
	return true
}

// RestorePaths makes paths in worktree's index and working tree match
// commit (`git restore --source`): a path commit doesn't have is deleted.
func RestorePaths(worktree, commit string, paths []string) error {
	if err := checkArg("worktree path", worktree); err != nil {
		return err
	}
	if err := checkArg("commit", commit); err != nil {
		return err
	}
	args := append([]string{"restore", "--source=" + commit, "--staged", "--worktree", "--"}, paths...)
	if _, err := run(worktree, args...); err != nil {
		return fmt.Errorf("gitx: restore %v in %q from %s: %w", paths, worktree, commit, err)
	}
	return nil
}

// TrackedChanges lists the tracked paths of worktree that differ from HEAD,
// staged or not. Untracked files are not listed.
func TrackedChanges(worktree string) ([]string, error) {
	if err := checkArg("worktree path", worktree); err != nil {
		return nil, err
	}
	out, err := run(worktree, "diff", "--name-only", "-z", "--no-renames", "HEAD", "--")
	if err != nil {
		return nil, fmt.Errorf("gitx: list changes in %q: %w", worktree, err)
	}
	return uniqueNonEmpty(strings.Split(string(out), "\x00")), nil
}

// TrackedDiff returns the binary diff of worktree's tracked files against
// HEAD, staged or not. Untracked files are not in it.
func TrackedDiff(worktree string) (string, error) {
	if err := checkArg("worktree path", worktree); err != nil {
		return "", err
	}
	out, err := run(worktree, "diff", "--binary", "--no-color", "--no-ext-diff", "HEAD", "--")
	if err != nil {
		return "", fmt.Errorf("gitx: diff of %q: %w", worktree, err)
	}
	return string(out), nil
}

// UntrackedFiles lists the untracked paths of worktree that no ignore rule
// covers.
func UntrackedFiles(worktree string) ([]string, error) {
	if err := checkArg("worktree path", worktree); err != nil {
		return nil, err
	}
	out, err := run(worktree, "ls-files", "--others", "--exclude-standard", "-z")
	if err != nil {
		return nil, fmt.Errorf("gitx: list untracked files in %q: %w", worktree, err)
	}
	return uniqueNonEmpty(strings.Split(string(out), "\x00")), nil
}

// Amend stages paths in worktree, additions and deletions alike, amends
// HEAD with them, keeping its message and parents, and returns the new
// commit. Hooks run as for any `git commit`.
func Amend(worktree string, paths []string) (string, error) {
	if err := checkArg("worktree path", worktree); err != nil {
		return "", err
	}
	if err := Stage(worktree, paths); err != nil {
		return "", err
	}
	if _, err := run(worktree, "commit", "--quiet", "--amend", "--no-edit"); err != nil {
		return "", fmt.Errorf("gitx: amend in %q: %w", worktree, err)
	}
	return Repo{Dir: worktree}.RevParse("HEAD")
}

// Commit commits what is staged in worktree with message and returns the
// new commit. Hooks run as for any `git commit`.
func Commit(worktree, message string) (string, error) {
	if err := checkArg("worktree path", worktree); err != nil {
		return "", err
	}
	if message == "" {
		return "", errors.New("gitx: empty commit message")
	}
	if _, err := run(worktree, "commit", "--quiet", "-m", message); err != nil {
		return "", fmt.Errorf("gitx: commit in %q: %w", worktree, err)
	}
	return Repo{Dir: worktree}.RevParse("HEAD")
}

// Stage stages paths in worktree, additions and deletions alike
// (`git add -A`). Staging a conflicted path marks it resolved.
func Stage(worktree string, paths []string) error {
	if err := checkArg("worktree path", worktree); err != nil {
		return err
	}
	if _, err := run(worktree, append([]string{"add", "-A", "--"}, paths...)...); err != nil {
		return fmt.Errorf("gitx: stage %v in %q: %w", paths, worktree, err)
	}
	return nil
}

// ConflictDiff returns the diff of paths in worktree against its index
// (`git diff`): for the paths a merge left conflicted, the conflicting
// hunks with their markers.
func ConflictDiff(worktree string, paths []string) (string, error) {
	if err := checkArg("worktree path", worktree); err != nil {
		return "", err
	}
	out, err := run(worktree, append([]string{"diff", "--"}, paths...)...)
	if err != nil {
		return "", fmt.Errorf("gitx: diff %v in %q: %w", paths, worktree, err)
	}
	return string(out), nil
}
