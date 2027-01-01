package gitx

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// TestMain isolates git from the user's configuration and hooks.
func TestMain(m *testing.M) {
	home, err := os.MkdirTemp("", "gitx-home-")
	if err != nil {
		panic(err)
	}
	for k, v := range map[string]string{
		"HOME":                home,
		"XDG_CONFIG_HOME":     filepath.Join(home, ".config"),
		"GIT_CONFIG_GLOBAL":   filepath.Join(home, "gitconfig"),
		"GIT_CONFIG_NOSYSTEM": "1",
		"GIT_AUTHOR_NAME":     "Test",
		"GIT_AUTHOR_EMAIL":    "test@example.com",
		"GIT_COMMITTER_NAME":  "Test",
		"GIT_COMMITTER_EMAIL": "test@example.com",
	} {
		os.Setenv(k, v)
	}
	code := m.Run()
	os.RemoveAll(home)
	os.Exit(code)
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func write(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// realTemp returns a temp dir with symlinks resolved, so paths compare
// equal to what git reports (macOS /var vs /private/var).
func realTemp(t *testing.T) string {
	t.Helper()
	d, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return d
}

// newRepo makes a repo on main with one commit holding a.txt and b.txt.
func newRepo(t *testing.T) (Repo, string) {
	t.Helper()
	dir := filepath.Join(realTemp(t), "repo")
	if err := os.Mkdir(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	git(t, dir, "init", "-q", "-b", "main")
	write(t, filepath.Join(dir, "a.txt"), "a\n")
	write(t, filepath.Join(dir, "b.txt"), "b\n")
	git(t, dir, "add", ".")
	git(t, dir, "commit", "-q", "-m", "base")
	return Repo{Dir: dir}, git(t, dir, "rev-parse", "HEAD")
}

func commitFile(t *testing.T, dir, name, content, msg string) string {
	t.Helper()
	write(t, filepath.Join(dir, name), content)
	git(t, dir, "add", "-A")
	git(t, dir, "commit", "-q", "-m", msg)
	return git(t, dir, "rev-parse", "HEAD")
}

func TestCheckVersion(t *testing.T) {
	if err := CheckVersion(); err != nil {
		t.Fatalf("CheckVersion: %v", err)
	}
}

func TestParseVersion(t *testing.T) {
	cases := []struct {
		in           string
		major, minor int
		ok           bool
	}{
		{"git version 2.50.1 (Apple Git-155)\n", 2, 50, true},
		{"git version 2.38.0", 2, 38, true},
		{"git version 2.39.2.windows.1", 2, 39, true},
		{"git version 3.0", 3, 0, true},
		{"hello", 0, 0, false},
		{"git version x.y", 0, 0, false},
		{"git version 2", 0, 0, false},
	}
	for _, c := range cases {
		maj, min, err := parseVersion(c.in)
		if (err == nil) != c.ok || maj != c.major || min != c.minor {
			t.Errorf("parseVersion(%q) = %d, %d, %v", c.in, maj, min, err)
		}
	}
}

func TestRevParse(t *testing.T) {
	r, base := newRepo(t)
	got, err := r.RevParse("main")
	if err != nil || got != base {
		t.Fatalf("RevParse(main) = %q, %v; want %q", got, err, base)
	}
	got, err = r.RevParse("HEAD")
	if err != nil || got != base {
		t.Fatalf("RevParse(HEAD) = %q, %v", got, err)
	}
	if _, err := r.RevParse("no-such-ref"); err == nil {
		t.Fatal("RevParse(no-such-ref): want error")
	}
	if _, err := r.RevParse("--all"); err == nil {
		t.Fatal("RevParse(--all): want error")
	}
}

func TestCreateBranchAndBranchExists(t *testing.T) {
	r, base := newRepo(t)
	ok, err := r.BranchExists("unit/x")
	if err != nil || ok {
		t.Fatalf("BranchExists before = %v, %v", ok, err)
	}
	if err := r.CreateBranch("unit/x", "main"); err != nil {
		t.Fatalf("CreateBranch: %v", err)
	}
	ok, err = r.BranchExists("unit/x")
	if err != nil || !ok {
		t.Fatalf("BranchExists after = %v, %v", ok, err)
	}
	if got, _ := r.RevParse("refs/heads/unit/x"); got != base {
		t.Fatalf("unit/x at %q, want %q", got, base)
	}
	if err := r.CreateBranch("unit/x", "main"); err == nil {
		t.Fatal("CreateBranch on existing branch: want error")
	}
	if err := r.CreateBranch("y", "no-such-ref"); err == nil {
		t.Fatal("CreateBranch from missing ref: want error")
	}
	if _, err := r.BranchExists("-x"); err == nil {
		t.Fatal("BranchExists(-x): want error")
	}
	bad := Repo{Dir: realTemp(t)} // not a repository
	if _, err := bad.BranchExists("main"); err == nil {
		t.Fatal("BranchExists outside a repo: want error")
	}
}

func TestAddWorktreeAndWorktrees(t *testing.T) {
	r, base := newRepo(t)
	tmp := realTemp(t)
	wt := filepath.Join(tmp, "wt-item")
	if err := r.AddWorktree(wt, "conflux/u/item", "main"); err != nil {
		t.Fatalf("AddWorktree: %v", err)
	}
	if _, err := os.Stat(filepath.Join(wt, "a.txt")); err != nil {
		t.Fatalf("worktree not checked out: %v", err)
	}
	if got := git(t, wt, "symbolic-ref", "--short", "HEAD"); got != "conflux/u/item" {
		t.Fatalf("worktree HEAD on %q", got)
	}

	// The branch now exists, so a second AddWorktree with it must fail.
	if err := r.AddWorktree(filepath.Join(tmp, "wt-again"), "conflux/u/item", "main"); err == nil {
		t.Fatal("AddWorktree with existing branch: want error")
	}

	det := filepath.Join(tmp, "wt-detached")
	if err := r.AddDetachedWorktree(det, base); err != nil {
		t.Fatalf("AddDetachedWorktree: %v", err)
	}

	list, err := r.Worktrees()
	if err != nil {
		t.Fatalf("Worktrees: %v", err)
	}
	want := []Worktree{
		{Path: r.Dir, Head: base, Branch: "main"},
		// git lists linked worktrees sorted by path.
		{Path: det, Head: base, Detached: true},
		{Path: wt, Head: base, Branch: "conflux/u/item"},
	}
	if !reflect.DeepEqual(list, want) {
		t.Fatalf("Worktrees =\n%+v\nwant\n%+v", list, want)
	}
}

func TestRecreateWorktree(t *testing.T) {
	r, base := newRepo(t)
	tmp := realTemp(t)
	wt := filepath.Join(tmp, "wt")
	if err := r.AddWorktree(wt, "item", "main"); err != nil {
		t.Fatal(err)
	}
	commitFile(t, wt, "c.txt", "c\n", "item work")
	if err := os.RemoveAll(wt); err != nil {
		t.Fatal(err)
	}
	again := filepath.Join(tmp, "wt-again")
	if err := r.RecreateWorktree(again, "item", base); err != nil {
		t.Fatalf("RecreateWorktree: %v", err)
	}
	if got := git(t, again, "rev-parse", "HEAD"); got != base {
		t.Fatalf("recreated worktree HEAD %s, want %s", got, base)
	}
	if got := git(t, again, "symbolic-ref", "--short", "HEAD"); got != "item" {
		t.Fatalf("recreated worktree on %q", got)
	}
	list, err := r.Worktrees()
	if err != nil || len(list) != 2 || list[1].Path != again {
		t.Fatalf("Worktrees = %+v, %v", list, err)
	}
}

func TestMergeBase(t *testing.T) {
	r, base := newRepo(t)
	git(t, r.Dir, "branch", "side")
	commitFile(t, r.Dir, "c.txt", "c\n", "on main")
	got, err := r.MergeBase("main", "side")
	if err != nil || got != base {
		t.Fatalf("MergeBase = %q, %v; want %s", got, err, base)
	}
	if _, err := r.MergeBase("main", "nope"); err == nil {
		t.Fatal("MergeBase with an unknown commit: want error")
	}
}

func TestCommonDir(t *testing.T) {
	r, _ := newRepo(t)
	wt := filepath.Join(realTemp(t), "wt")
	if err := r.AddWorktree(wt, "item", "main"); err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(r.Dir, ".git")
	for _, dir := range []string{r.Dir, wt} {
		got, err := Repo{Dir: dir}.CommonDir()
		if err != nil || got != want {
			t.Errorf("CommonDir from %s = %q, %v; want %q", dir, got, err, want)
		}
	}
}

func TestRemoveWorktree(t *testing.T) {
	r, base := newRepo(t)
	wt := filepath.Join(realTemp(t), "wt")
	if err := r.AddDetachedWorktree(wt, base); err != nil {
		t.Fatal(err)
	}

	// Tracked change: refuse.
	write(t, filepath.Join(wt, "a.txt"), "changed\n")
	if err := r.RemoveWorktree(wt); err == nil {
		t.Fatal("RemoveWorktree on dirty worktree: want error")
	}
	git(t, wt, "checkout", "--", "a.txt")

	if err := r.RemoveWorktree(wt); err != nil {
		t.Fatalf("RemoveWorktree: %v", err)
	}
	if _, err := os.Stat(wt); !os.IsNotExist(err) {
		t.Fatalf("worktree dir still there: %v", err)
	}
	list, err := r.Worktrees()
	if err != nil || len(list) != 1 {
		t.Fatalf("Worktrees after remove = %+v, %v", list, err)
	}
	if err := r.RemoveWorktree(wt); err == nil {
		t.Fatal("RemoveWorktree twice: want error")
	}
}

func TestForceRemoveWorktree(t *testing.T) {
	r, base := newRepo(t)
	dirty := filepath.Join(realTemp(t), "dirty")
	gone := filepath.Join(realTemp(t), "gone")
	for _, wt := range []string{dirty, gone} {
		if err := r.AddDetachedWorktree(wt, base); err != nil {
			t.Fatal(err)
		}
	}
	write(t, filepath.Join(dirty, "a.txt"), "changed\n")
	write(t, filepath.Join(dirty, "new.txt"), "untracked\n")
	if err := os.RemoveAll(gone); err != nil {
		t.Fatal(err)
	}

	for _, wt := range []string{dirty, gone} {
		if err := r.ForceRemoveWorktree(wt); err != nil {
			t.Fatalf("ForceRemoveWorktree(%s): %v", wt, err)
		}
	}
	if _, err := os.Stat(dirty); !os.IsNotExist(err) {
		t.Fatalf("dirty worktree dir still there: %v", err)
	}
	list, err := r.Worktrees()
	if err != nil || len(list) != 1 {
		t.Fatalf("Worktrees after remove = %+v, %v", list, err)
	}
}

func TestParseWorktrees(t *testing.T) {
	out := "worktree /r\x00HEAD aaa\x00branch refs/heads/main\x00\x00" +
		"worktree /r/new\nline\x00HEAD bbb\x00detached\x00locked reason\x00\x00" +
		"worktree /bare\x00bare\x00\x00"
	got := parseWorktrees([]byte(out))
	want := []Worktree{
		{Path: "/r", Head: "aaa", Branch: "main"},
		{Path: "/r/new\nline", Head: "bbb", Detached: true},
		{Path: "/bare"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("parseWorktrees =\n%+v\nwant\n%+v", got, want)
	}
	if got := parseWorktrees(nil); got != nil {
		t.Fatalf("parseWorktrees(nil) = %+v", got)
	}
}

func TestUpdateRefCAS(t *testing.T) {
	r, base := newRepo(t)
	next := commitFile(t, r.Dir, "c.txt", "c\n", "next")
	git(t, r.Dir, "branch", "unit", base)

	// Matching old value: moves.
	if err := r.UpdateRefCAS("refs/heads/unit", next, base); err != nil {
		t.Fatalf("UpdateRefCAS: %v", err)
	}
	if got, _ := r.RevParse("refs/heads/unit"); got != next {
		t.Fatalf("unit at %q, want %q", got, next)
	}

	// Stale old value: ErrRefMoved, ref unchanged.
	err := r.UpdateRefCAS("refs/heads/unit", base, base)
	if !errors.Is(err, ErrRefMoved) {
		t.Fatalf("stale UpdateRefCAS = %v, want ErrRefMoved", err)
	}
	if got, _ := r.RevParse("refs/heads/unit"); got != next {
		t.Fatalf("unit moved to %q after failed CAS", got)
	}

	// Zero old value: create only when missing.
	zero := strings.Repeat("0", len(base))
	if err := r.UpdateRefCAS("refs/heads/fresh", base, zero); err != nil {
		t.Fatalf("UpdateRefCAS create: %v", err)
	}
	if err := r.UpdateRefCAS("refs/heads/fresh", next, zero); !errors.Is(err, ErrRefMoved) {
		t.Fatalf("UpdateRefCAS create existing = %v, want ErrRefMoved", err)
	}

	// Other failures are not ErrRefMoved.
	err = r.UpdateRefCAS("refs/heads/unit", "not-a-sha", next)
	if err == nil || errors.Is(err, ErrRefMoved) {
		t.Fatalf("UpdateRefCAS bad new = %v, want plain error", err)
	}
	if err := r.UpdateRefCAS("refs/heads/unit", next, ""); err == nil {
		t.Fatal("UpdateRefCAS with empty old: want error")
	}
}

func TestUpdateRefCASMovesBranchCheckedOutElsewhere(t *testing.T) {
	r, base := newRepo(t)
	wt := filepath.Join(realTemp(t), "wt")
	if err := r.AddWorktree(wt, "cand", base); err != nil {
		t.Fatal(err)
	}
	next := commitFile(t, r.Dir, "c.txt", "c\n", "next")
	if err := r.UpdateRefCAS("refs/heads/cand", next, base); err != nil {
		t.Fatalf("UpdateRefCAS: %v", err)
	}
	if _, err := os.Stat(filepath.Join(wt, "c.txt")); !os.IsNotExist(err) {
		t.Fatalf("worktree files changed: %v", err)
	}
}

func TestChangedFiles(t *testing.T) {
	r, base := newRepo(t)
	write(t, filepath.Join(r.Dir, "a.txt"), "a2\n")
	write(t, filepath.Join(r.Dir, "dir", "new file.txt"), "n\n")
	git(t, r.Dir, "mv", "b.txt", "renamed.txt")
	git(t, r.Dir, "add", "-A")
	git(t, r.Dir, "commit", "-q", "-m", "change")
	head := git(t, r.Dir, "rev-parse", "HEAD")

	got, err := r.ChangedFiles(base, head)
	if err != nil {
		t.Fatalf("ChangedFiles: %v", err)
	}
	want := []string{"a.txt", "b.txt", "dir/new file.txt", "renamed.txt"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ChangedFiles = %q, want %q", got, want)
	}

	got, err = r.ChangedFiles(head, head)
	if err != nil || len(got) != 0 {
		t.Fatalf("ChangedFiles(same) = %q, %v", got, err)
	}
	if _, err := r.ChangedFiles(base, "no-such-ref"); err == nil {
		t.Fatal("ChangedFiles with bad ref: want error")
	}
}

func TestStatusClean(t *testing.T) {
	r, base := newRepo(t)
	wt := filepath.Join(realTemp(t), "wt")
	if err := r.AddDetachedWorktree(wt, base); err != nil {
		t.Fatal(err)
	}
	check := func(want bool, when string) {
		t.Helper()
		got, err := r.StatusClean(wt)
		if err != nil || got != want {
			t.Fatalf("StatusClean %s = %v, %v; want %v", when, got, err, want)
		}
	}
	check(true, "fresh")

	write(t, filepath.Join(wt, "untracked.txt"), "u\n")
	check(true, "with untracked file")

	write(t, filepath.Join(wt, "a.txt"), "changed\n")
	check(false, "with unstaged change")

	git(t, wt, "add", "a.txt")
	check(false, "with staged change")

	git(t, wt, "reset", "-q", "--hard")
	check(true, "after reset")

	if _, err := r.StatusClean(filepath.Join(wt, "missing")); err == nil {
		t.Fatal("StatusClean on missing dir: want error")
	}
}

func TestRunSetsTerminalPrompt(t *testing.T) {
	r, _ := newRepo(t)
	// A shell alias prints the GIT_TERMINAL_PROMPT git passes on.
	git(t, r.Dir, "config", "alias.showprompt", "!printf %s \"$GIT_TERMINAL_PROMPT\"")
	out, err := run(r.Dir, "showprompt")
	if err != nil {
		t.Fatal(err)
	}
	if string(out) != "0" {
		t.Fatalf("GIT_TERMINAL_PROMPT = %q, want 0", out)
	}
}

func TestDiff(t *testing.T) {
	r, base := newRepo(t)
	write(t, filepath.Join(r.Dir, "a.txt"), "a2\n")
	git(t, r.Dir, "commit", "-q", "-am", "change")
	head := git(t, r.Dir, "rev-parse", "HEAD")

	got, err := r.Diff(base, head)
	if err != nil {
		t.Fatalf("Diff: %v", err)
	}
	if !strings.Contains(got, "+++ b/a.txt") || !strings.Contains(got, "+a2") {
		t.Fatalf("Diff = %q, want the change to a.txt", got)
	}
	if got, err := r.Diff(head, head); err != nil || got != "" {
		t.Fatalf("Diff(same) = %q, %v", got, err)
	}
	if _, err := r.Diff(base, "no-such-ref"); err == nil {
		t.Fatal("Diff with bad ref: want error")
	}
}

func TestHunkDiff(t *testing.T) {
	r, base := newRepo(t)
	head := commitFile(t, r.Dir, "a.txt", "a\nx\n", "add x")
	write(t, filepath.Join(r.Dir, "a.txt"), "a\ny\n")

	got, err := r.HunkDiff("a.txt", base, head)
	if err != nil {
		t.Fatalf("HunkDiff(base, head): %v", err)
	}
	if !strings.Contains(got, "@@ -1,0 +2 @@") || !strings.HasSuffix(got, "\n+x\n") {
		t.Fatalf("HunkDiff(base, head) = %q, want x added at line 2 with no context", got)
	}
	got, err = r.HunkDiff("a.txt", "HEAD")
	if err != nil {
		t.Fatalf("HunkDiff(HEAD): %v", err)
	}
	if !strings.Contains(got, "@@ -2 +2 @@") || !strings.HasSuffix(got, "\n-x\n+y\n") {
		t.Fatalf("HunkDiff(HEAD) = %q, want x replaced by y in the working tree", got)
	}
	if got, err := r.HunkDiff("b.txt", "HEAD"); err != nil || got != "" {
		t.Fatalf("HunkDiff of an unchanged file = %q, %v", got, err)
	}
	if _, err := r.HunkDiff("a.txt", "-x"); err == nil {
		t.Fatal("HunkDiff with an option as revision: want error")
	}
}
