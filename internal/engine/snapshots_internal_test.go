package engine

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/model"
)

// TestOtherRepos: the repos of direct and indirect dependencies count,
// the item's own repo doesn't, each repo once, in name order.
func TestOtherRepos(t *testing.T) {
	u := &model.Unit{Items: map[string]*model.Item{
		"a":  {ID: "a", Repo: "app", DependsOn: []string{"a0", "l"}},
		"a0": {ID: "a0", Repo: "app", DependsOn: []string{"c"}},
		"l":  {ID: "l", Repo: "lib", DependsOn: []string{"l0"}},
		"l0": {ID: "l0", Repo: "lib"},
		"c":  {ID: "c", Repo: "core"},
		"x":  {ID: "x", Repo: "xtra"},
	}}
	if got := otherRepos(u, []string{"a"}, "app"); !slices.Equal(got, []string{"core", "lib"}) {
		t.Errorf("otherRepos(a) = %v", got)
	}
	if got := otherRepos(u, []string{"l"}, "lib"); len(got) != 0 {
		t.Errorf("otherRepos(l) = %v, want none", got)
	}
	if got := otherRepos(u, repoItems(u, "app"), "app"); !slices.Equal(got, []string{"core", "lib"}) {
		t.Errorf("otherRepos(app's items) = %v", got)
	}
}

// TestSnapshotsPinnedAndShared: a snapshot is a detached worktree at the
// unit branch tip, shared by a second call at the same tip; after the
// branch moves, a pinned snapshot stays at its commit (recreated when its
// folder is gone) while an unpinned one follows the tip.
func TestSnapshotsPinnedAndShared(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	git := func(dir string, args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.invalid"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	repo := t.TempDir()
	git(repo, "init", "-q", "-b", "unit")
	git(repo, "commit", "-q", "--allow-empty", "-m", "one")
	first := git(repo, "rev-parse", "HEAD")

	u := &model.Unit{UnitBranch: "unit", Repos: map[string]model.RepoRef{"lib": {Path: repo}}}
	l := &runLoop{e: &Engine{home: t.TempDir()}}
	r := &activeRun{id: "run", unit: u}
	snaps, err := l.snapshotsLocked(r, []string{"lib"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	want := filepath.Join(l.e.home, WorktreesDir, "run", "lib", SnapshotPrefix+first[:snapshotCommitLen])
	if len(snaps) != 1 || snaps[0] != (core.Snapshot{Repo: "lib", Commit: first, Path: want}) {
		t.Fatalf("snapshots = %+v, want lib at %s in %s", snaps, first, want)
	}
	if head := git(want, "rev-parse", "HEAD"); head != first {
		t.Errorf("snapshot HEAD = %s, want %s", head, first)
	}
	if again, err := l.snapshotsLocked(r, []string{"lib"}, nil); err != nil || again[0] != snaps[0] {
		t.Errorf("second call = %+v, %v; want the shared snapshot", again, err)
	}

	git(repo, "commit", "-q", "--allow-empty", "-m", "two")
	if err := os.RemoveAll(want); err != nil {
		t.Fatal(err)
	}
	pinned, err := l.snapshotsLocked(r, []string{"lib"}, snaps)
	if err != nil || pinned[0] != snaps[0] || !isDir(want) {
		t.Errorf("pinned = %+v, %v; want %+v recreated", pinned, err, snaps[0])
	}
	moved, err := l.snapshotsLocked(r, []string{"lib"}, nil)
	if err != nil || moved[0].Commit != git(repo, "rev-parse", "HEAD") {
		t.Errorf("unpinned = %+v, %v; want the new tip", moved, err)
	}
}
