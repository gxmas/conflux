package gitx

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// mergeSetup makes a repo with branch "item" (changing a.txt) and branch
// "unit" (changing b.txt) off the base commit, and checks "unit" out in a
// linked worktree, like the engine's integrator worktree.
func mergeSetup(t *testing.T) (r Repo, wt string) {
	t.Helper()
	r, base := newRepo(t)
	git(t, r.Dir, "checkout", "-q", "-b", "item", base)
	commitFile(t, r.Dir, "a.txt", "item\n", "item change")
	git(t, r.Dir, "checkout", "-q", "main")
	wt = filepath.Join(filepath.Dir(r.Dir), "integrator")
	if err := r.AddWorktree(wt, "unit", base); err != nil {
		t.Fatal(err)
	}
	commitFile(t, wt, "b.txt", "unit\n", "unit change")
	return r, wt
}

// installHook writes an executable hook that appends its name to marker.
func installHook(t *testing.T, r Repo, name, marker string) {
	t.Helper()
	hooks := git(t, r.Dir, "rev-parse", "--git-path", "hooks")
	if !filepath.IsAbs(hooks) {
		hooks = filepath.Join(r.Dir, hooks)
	}
	path := filepath.Join(hooks, name)
	write(t, path, "#!/bin/sh\necho "+name+" >> '"+marker+"'\n")
	if err := os.Chmod(path, 0o755); err != nil {
		t.Fatal(err)
	}
}

func readMarker(t *testing.T, marker string) string {
	t.Helper()
	b, err := os.ReadFile(marker)
	if err != nil && !os.IsNotExist(err) {
		t.Fatal(err)
	}
	return string(b)
}

func TestMergeTreeClean(t *testing.T) {
	r, wt := mergeSetup(t)
	headBefore := git(t, wt, "rev-parse", "HEAD")
	res, err := r.MergeTree("unit", "item")
	if err != nil {
		t.Fatal(err)
	}
	if !res.Clean || len(res.Conflicts) != 0 || !isOID(res.Tree) {
		t.Fatalf("MergeTree = %+v, want clean with a tree", res)
	}
	if got := git(t, r.Dir, "show", res.Tree+":a.txt"); got != "item" {
		t.Errorf("a.txt in merged tree = %q", got)
	}
	if got := git(t, r.Dir, "show", res.Tree+":b.txt"); got != "unit" {
		t.Errorf("b.txt in merged tree = %q", got)
	}
	if got := git(t, wt, "rev-parse", "HEAD"); got != headBefore {
		t.Errorf("MergeTree moved HEAD")
	}
}

func TestMergeTreeConflict(t *testing.T) {
	r, wt := mergeSetup(t)
	commitFile(t, wt, "a.txt", "unit\n", "unit edits a")
	res, err := r.MergeTree("unit", "item")
	if err != nil {
		t.Fatal(err)
	}
	if res.Clean || !isOID(res.Tree) || !reflect.DeepEqual(res.Conflicts, []string{"a.txt"}) {
		t.Fatalf("MergeTree = %+v, want conflict on a.txt", res)
	}
	if clean, err := r.StatusClean(wt); err != nil || !clean {
		t.Errorf("worktree touched by MergeTree: clean=%v err=%v", clean, err)
	}
}

func TestMergeTreeErrors(t *testing.T) {
	r, _ := mergeSetup(t)
	if _, err := r.MergeTree("unit", "no-such-branch"); err == nil {
		t.Error("MergeTree with a bad ref: no error")
	}
	if _, err := r.MergeTree("-x", "item"); err == nil {
		t.Error("MergeTree with an option-like base: no error")
	}
	if _, err := r.MergeTree("unit", ""); err == nil {
		t.Error("MergeTree with an empty other: no error")
	}
}

func TestMergeNoFFClean(t *testing.T) {
	r, wt := mergeSetup(t)
	unitBefore := git(t, wt, "rev-parse", "HEAD")
	item := git(t, r.Dir, "rev-parse", "item")
	res, err := MergeNoFF(wt, "item", "Merge item 7\n\nbody")
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Conflicts) != 0 || !isOID(res.Commit) {
		t.Fatalf("MergeNoFF = %+v", res)
	}
	if got := git(t, wt, "rev-parse", "HEAD"); got != res.Commit {
		t.Errorf("HEAD = %s, want %s", got, res.Commit)
	}
	parents := strings.Fields(git(t, wt, "log", "-1", "--format=%P", res.Commit))
	if !reflect.DeepEqual(parents, []string{unitBefore, item}) {
		t.Errorf("parents = %v, want [%s %s]", parents, unitBefore, item)
	}
	if got := git(t, wt, "log", "-1", "--format=%B", res.Commit); got != "Merge item 7\n\nbody" {
		t.Errorf("message = %q", got)
	}
	if clean, err := r.StatusClean(wt); err != nil || !clean {
		t.Errorf("worktree not clean after merge: %v %v", clean, err)
	}
}

func TestMergeNoFFUpToDate(t *testing.T) {
	_, wt := mergeSetup(t)
	if _, err := MergeNoFF(wt, "item", "first"); err != nil {
		t.Fatal(err)
	}
	head := git(t, wt, "rev-parse", "HEAD")
	_, err := MergeNoFF(wt, "item", "second")
	if !errors.Is(err, ErrUpToDate) {
		t.Fatalf("second MergeNoFF err = %v, want ErrUpToDate", err)
	}
	if got := git(t, wt, "rev-parse", "HEAD"); got != head {
		t.Error("HEAD moved")
	}
}

func TestMergeNoFFConflictThenCommitMerge(t *testing.T) {
	r, wt := mergeSetup(t)
	unitBefore := commitFile(t, wt, "a.txt", "unit\n", "unit edits a")
	item := git(t, r.Dir, "rev-parse", "item")
	res, err := MergeNoFF(wt, "item", "Merge item")
	if err != nil {
		t.Fatal(err)
	}
	if res.Commit != "" || !reflect.DeepEqual(res.Conflicts, []string{"a.txt"}) {
		t.Fatalf("MergeNoFF = %+v, want conflict on a.txt", res)
	}
	if got := git(t, wt, "rev-parse", "MERGE_HEAD"); got != item {
		t.Errorf("MERGE_HEAD = %s, want %s", got, item)
	}
	if got := git(t, wt, "rev-parse", "HEAD"); got != unitBefore {
		t.Error("HEAD moved on conflict")
	}

	write(t, filepath.Join(wt, "a.txt"), "resolved\n")
	git(t, wt, "add", "a.txt")
	commit, err := CommitMerge(wt, "Merge item, resolved")
	if err != nil {
		t.Fatal(err)
	}
	parents := strings.Fields(git(t, wt, "log", "-1", "--format=%P", commit))
	if !reflect.DeepEqual(parents, []string{unitBefore, item}) {
		t.Errorf("parents = %v", parents)
	}
	if got := git(t, wt, "log", "-1", "--format=%s", commit); got != "Merge item, resolved" {
		t.Errorf("subject = %q", got)
	}
	if _, err := CommitMerge(wt, "again"); err == nil {
		t.Error("CommitMerge with no merge in progress: no error")
	}
}

// TestConflictDiffThenStage: ConflictDiff shows a conflicted path's
// markers, and Stage marks it resolved so CommitMerge can commit.
func TestConflictDiffThenStage(t *testing.T) {
	r, wt := mergeSetup(t)
	commitFile(t, wt, "a.txt", "unit\n", "unit edits a")
	res, err := MergeNoFF(wt, "item", "Merge item")
	if err != nil || len(res.Conflicts) != 1 {
		t.Fatalf("MergeNoFF = %+v, %v; want a conflict", res, err)
	}
	diff, err := ConflictDiff(wt, res.Conflicts)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"diff --cc a.txt", "<<<<<<< HEAD", "unit", ">>>>>>> item"} {
		if !strings.Contains(diff, want) {
			t.Errorf("ConflictDiff lacks %q:\n%s", want, diff)
		}
	}
	write(t, filepath.Join(wt, "a.txt"), "both\n")
	if err := Stage(wt, res.Conflicts); err != nil {
		t.Fatal(err)
	}
	if _, err := CommitMerge(wt, "Merge item"); err != nil {
		t.Fatal(err)
	}
	if got := git(t, r.Dir, "show", "unit:a.txt"); got != "both" {
		t.Errorf("a.txt on unit = %q", got)
	}
}

func TestMergeNoFFConflictThenAbort(t *testing.T) {
	r, wt := mergeSetup(t)
	unitBefore := commitFile(t, wt, "a.txt", "unit\n", "unit edits a")
	res, err := MergeNoFF(wt, "item", "Merge item")
	if err != nil || len(res.Conflicts) == 0 {
		t.Fatalf("MergeNoFF = %+v, %v", res, err)
	}
	if err := AbortMerge(wt); err != nil {
		t.Fatal(err)
	}
	if in, err := mergeInProgress(wt); err != nil || in {
		t.Errorf("merge still in progress after abort: %v %v", in, err)
	}
	if got := git(t, wt, "rev-parse", "HEAD"); got != unitBefore {
		t.Error("HEAD moved")
	}
	if clean, err := r.StatusClean(wt); err != nil || !clean {
		t.Errorf("worktree not clean after abort: %v %v", clean, err)
	}
	if err := AbortMerge(wt); err == nil {
		t.Error("AbortMerge with no merge in progress: no error")
	}
}

func TestMergeNoFFBadBranch(t *testing.T) {
	_, wt := mergeSetup(t)
	if _, err := MergeNoFF(wt, "no-such-branch", "m"); err == nil {
		t.Error("MergeNoFF of a missing branch: no error")
	}
	if _, err := MergeNoFF(wt, "item", ""); err == nil {
		t.Error("MergeNoFF with an empty message: no error")
	}
	if _, err := MergeNoFF(wt, "--squash", "m"); err == nil {
		t.Error("MergeNoFF with an option-like branch: no error")
	}
	if in, err := mergeInProgress(wt); err != nil || in {
		t.Errorf("merge in progress after failed calls: %v %v", in, err)
	}
}

func TestMergeRunsHooks(t *testing.T) {
	r, wt := mergeSetup(t)
	marker := filepath.Join(filepath.Dir(r.Dir), "marker")
	installHook(t, r, "pre-commit", marker)
	installHook(t, r, "commit-msg", marker)

	if _, err := MergeNoFF(wt, "item", "Merge item"); err != nil {
		t.Fatal(err)
	}
	if got := readMarker(t, marker); got != "pre-commit\ncommit-msg\n" {
		t.Errorf("hooks run by MergeNoFF = %q", got)
	}

	git(t, r.Dir, "checkout", "-q", "item")
	commitFile(t, r.Dir, "b.txt", "item\n", "item edits b")
	git(t, r.Dir, "checkout", "-q", "main")
	os.Remove(marker) // the commit above ran the hooks too
	res, err := MergeNoFF(wt, "item", "Merge item again")
	if err != nil || len(res.Conflicts) == 0 {
		t.Fatalf("MergeNoFF = %+v, %v; want a conflict", res, err)
	}
	if got := readMarker(t, marker); got != "" {
		t.Errorf("hooks ran on a conflicted merge: %q", got)
	}
	write(t, filepath.Join(wt, "b.txt"), "resolved\n")
	git(t, wt, "add", "b.txt")
	if _, err := CommitMerge(wt, "Merge item again, resolved"); err != nil {
		t.Fatal(err)
	}
	if got := readMarker(t, marker); got != "pre-commit\ncommit-msg\n" {
		t.Errorf("hooks run by CommitMerge = %q", got)
	}
}

func TestMergeHookRejects(t *testing.T) {
	r, wt := mergeSetup(t)
	hooks := filepath.Join(r.Dir, ".git", "hooks")
	write(t, filepath.Join(hooks, "pre-commit"), "#!/bin/sh\nexit 1\n")
	if err := os.Chmod(filepath.Join(hooks, "pre-commit"), 0o755); err != nil {
		t.Fatal(err)
	}
	head := git(t, wt, "rev-parse", "HEAD")
	if _, err := MergeNoFF(wt, "item", "Merge item"); err == nil {
		t.Fatal("MergeNoFF with a rejecting pre-commit hook: no error")
	}
	if got := git(t, wt, "rev-parse", "HEAD"); got != head {
		t.Error("HEAD moved despite the hook")
	}
	if in, _ := mergeInProgress(wt); !in {
		t.Error("merge not left in progress after a rejected commit")
	}
}

func TestResetHard(t *testing.T) {
	r, wt := mergeSetup(t)
	before := git(t, wt, "rev-parse", "HEAD")
	if _, err := MergeNoFF(wt, "item", "Merge item"); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(wt, "b.txt"), "dirty\n")
	if err := ResetHard(wt, before); err != nil {
		t.Fatal(err)
	}
	if got := git(t, wt, "rev-parse", "HEAD"); got != before {
		t.Errorf("HEAD = %s, want %s", got, before)
	}
	if clean, err := r.StatusClean(wt); err != nil || !clean {
		t.Errorf("not clean after reset: %v %v", clean, err)
	}

	// Reset also ends a merge in progress.
	commitFile(t, wt, "a.txt", "unit\n", "unit edits a")
	if res, err := MergeNoFF(wt, "item", "m"); err != nil || len(res.Conflicts) == 0 {
		t.Fatalf("MergeNoFF = %+v, %v", res, err)
	}
	if err := ResetHard(wt, "HEAD"); err != nil {
		t.Fatal(err)
	}
	if in, err := mergeInProgress(wt); err != nil || in {
		t.Errorf("merge in progress after reset: %v %v", in, err)
	}
	if err := ResetHard(wt, "no-such-ref"); err == nil {
		t.Error("ResetHard to a bad ref: no error")
	}
	if err := ResetHard(wt, "-q"); err == nil {
		t.Error("ResetHard with an option-like commit: no error")
	}
}

// TestRestoreChangesAmend: after a merge, restoring a.txt from the
// pre-merge commit and adding c.txt shows in TrackedChanges and
// UntrackedFiles, and Amend folds both into the merge commit, keeping its
// parents and message.
func TestRestoreChangesAmend(t *testing.T) {
	_, wt := mergeSetup(t)
	before := git(t, wt, "rev-parse", "HEAD")
	res, err := MergeNoFF(wt, "item", "Merge item")
	if err != nil {
		t.Fatal(err)
	}
	if err := RestorePaths(wt, before, []string{"a.txt"}); err != nil {
		t.Fatal(err)
	}
	write(t, filepath.Join(wt, "c.txt"), "c\n")
	tracked, err := TrackedChanges(wt)
	if err != nil || !reflect.DeepEqual(tracked, []string{"a.txt"}) {
		t.Fatalf("TrackedChanges = %q, %v", tracked, err)
	}
	untracked, err := UntrackedFiles(wt)
	if err != nil || !reflect.DeepEqual(untracked, []string{"c.txt"}) {
		t.Fatalf("UntrackedFiles = %q, %v", untracked, err)
	}

	commit, err := Amend(wt, []string{"a.txt", "c.txt"})
	if err != nil {
		t.Fatal(err)
	}
	if commit == res.Commit {
		t.Error("Amend kept the merge commit")
	}
	if got := git(t, wt, "show", "-s", "--format=%P %s", commit); got != git(t, wt, "show", "-s", "--format=%P %s", res.Commit) {
		t.Errorf("amended commit %q", got)
	}
	if got := git(t, wt, "show", commit+":a.txt"); got != "a" {
		t.Errorf("a.txt = %q, want the pre-merge content", got)
	}
	if got := git(t, wt, "show", commit+":c.txt"); got != "c" {
		t.Errorf("c.txt = %q", got)
	}
	if tracked, err := TrackedChanges(wt); err != nil || len(tracked) != 0 {
		t.Errorf("TrackedChanges after Amend = %q, %v", tracked, err)
	}
}

func TestRestorePathsDeletesMissing(t *testing.T) {
	_, wt := mergeSetup(t)
	before := git(t, wt, "rev-parse", "HEAD")
	commitFile(t, wt, "new.txt", "n\n", "add new")
	if err := RestorePaths(wt, before, []string{"new.txt"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(wt, "new.txt")); !os.IsNotExist(err) {
		t.Errorf("new.txt still there: %v", err)
	}
}

func TestCommit(t *testing.T) {
	r, base := newRepo(t)
	write(t, filepath.Join(r.Dir, "a.txt"), "a2\n")
	if err := Stage(r.Dir, []string{"a.txt"}); err != nil {
		t.Fatal(err)
	}
	commit, err := Commit(r.Dir, "Change a")
	if err != nil {
		t.Fatal(err)
	}
	if got := git(t, r.Dir, "show", "-s", "--format=%P %s", commit); got != base+" Change a" {
		t.Errorf("commit = %q, want parent %s and the message", got, base)
	}
	if _, err := Commit(r.Dir, ""); err == nil {
		t.Error("Commit with an empty message: want error")
	}
	if _, err := Commit(r.Dir, "Nothing staged"); err == nil {
		t.Error("Commit with nothing staged: want error")
	}
}

// TestTrackedDiff: an untracked file leaves the diff empty; editing a
// tracked file, and editing it again, each change the diff.
func TestTrackedDiff(t *testing.T) {
	_, wt := mergeSetup(t)
	write(t, filepath.Join(wt, "new.txt"), "n\n")
	clean, err := TrackedDiff(wt)
	if err != nil || clean != "" {
		t.Fatalf("TrackedDiff with an untracked file = %q, %v", clean, err)
	}
	write(t, filepath.Join(wt, "a.txt"), "edited\n")
	once, err := TrackedDiff(wt)
	if err != nil || !strings.Contains(once, "+edited") {
		t.Fatalf("TrackedDiff after an edit = %q, %v", once, err)
	}
	write(t, filepath.Join(wt, "a.txt"), "edited again\n")
	if twice, err := TrackedDiff(wt); err != nil || twice == once {
		t.Errorf("TrackedDiff after a second edit = %q, %v", twice, err)
	}
	if _, err := TrackedDiff(""); err == nil {
		t.Error("TrackedDiff of an empty path: no error")
	}
}
