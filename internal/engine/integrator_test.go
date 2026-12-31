package engine_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gxmas/conflux/internal/agent/fake"
	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/engine"
	"github.com/gxmas/conflux/internal/eventlog"
)

// waitEvent polls the run's log until it holds an event of type typ and
// returns the whole log.
func waitEvent(t *testing.T, home, runID, typ string) []eventlog.Event {
	t.Helper()
	path := filepath.Join(engine.RunDir(home, runID), core.EventsFile)
	deadline := time.Now().Add(waitTimeout)
	var events []eventlog.Event
	for time.Now().Before(deadline) {
		events, _ = eventlog.ReadAll(path)
		for _, ev := range events {
			if ev.Type == typ {
				return events
			}
		}
		time.Sleep(pollInterval)
	}
	t.Fatalf("no %s in the log:\n%v", typ, eventTypes(events))
	return nil
}

func eventTypes(events []eventlog.Event) []string {
	types := make([]string, len(events))
	for i, ev := range events {
		types[i] = ev.Type + " " + ev.Item
	}
	return types
}

// setDeps adds depends_on to item id of the unit folder.
func setDeps(t *testing.T, unit, id string, deps ...string) {
	t.Helper()
	path := filepath.Join(unit, "items", id+".md")
	doc, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	out := strings.Replace(string(doc), "\ntitle:", "\ndepends_on: ["+strings.Join(deps, ", ")+"]\ntitle:", 1)
	if err := os.WriteFile(path, []byte(out), 0o644); err != nil {
		t.Fatal(err)
	}
}

// moveUnitBranchOnce installs a post-commit hook that, on the first commit
// made in an integrator worktree, adds a commit to the unit branch, as a
// human committing to it mid-merge would.
func moveUnitBranchOnce(t *testing.T, repo, unitBranch string) {
	t.Helper()
	mark := filepath.Join(t.TempDir(), "moved")
	hook := `#!/bin/sh
case "$PWD" in */` + engine.IntegratorDir + `) ;; *) exit 0 ;; esac
[ -e '` + mark + `' ] && exit 0
touch '` + mark + `'
tip=$(git rev-parse refs/heads/` + unitBranch + `)
c=$(git commit-tree -p "$tip" -m "Human commit" "$tip^{tree}")
git update-ref refs/heads/` + unitBranch + ` "$c"
`
	if err := os.WriteFile(filepath.Join(repo, ".git", "hooks", "post-commit"), []byte(hook), 0o755); err != nil {
		t.Fatal(err)
	}
}

// TestMergeAToE runs the A-to-E unit (C after A and B, D after B, E after
// C and D) to completion with a commit added to the unit branch during the
// first merge: that merge is retried once on the new tip.
func TestMergeAToE(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	repo := newRepo(t, true)
	ids := []string{"a", "b", "c", "d", "e"}
	items := map[string]string{}
	scripts := map[string][]fake.Action{}
	for _, id := range ids {
		items[id] = "app"
		scripts[id+"/1"] = doneScript(id + ".txt")
	}
	unit := newUnit(t, "demo", map[string]string{"app": repo}, items)
	setDeps(t, unit, "c", "a", "b")
	setDeps(t, unit, "d", "b")
	setDeps(t, unit, "e", "c", "d")
	moveUnitBranchOnce(t, repo, "conflux/demo")

	startEngine(t, home, scripts)
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	events := waitEvent(t, home, runID, core.EvUnitComplete)

	var merges []string
	for _, subject := range strings.Split(gitT(t, repo, "log", "--first-parent", "--format=%s", "conflux/demo"), "\n") {
		if strings.HasPrefix(subject, "Merge ") {
			merges = append(merges, subject)
		}
	}
	if len(merges) != len(ids) {
		t.Fatalf("first-parent merges %q, want %d", merges, len(ids))
	}
	if merges[len(merges)-1] != "Merge a: Item a" && merges[len(merges)-1] != "Merge b: Item b" {
		t.Errorf("first merge %q, want a or b", merges[len(merges)-1])
	}
	if got := gitT(t, repo, "log", "--format=%s", "--grep=^Human commit$", "conflux/demo"); got != "Human commit" {
		t.Errorf("human commit on the unit branch: %q", got)
	}

	candidates := 0
	for _, ev := range events {
		if ev.Type == core.EvMergeCandidate {
			candidates++
		}
	}
	if candidates != len(ids)+1 {
		t.Errorf("%d merge.candidate events, want %d (one retry):\n%v", candidates, len(ids)+1, eventTypes(events))
	}

	report, err := os.ReadFile(filepath.Join(engine.RunDir(home, runID), engine.ReportFile))
	if err != nil {
		t.Fatal(err)
	}
	for _, id := range ids {
		if !strings.Contains(string(report), "- "+id+" (app): Item "+id+", ") {
			t.Errorf("report lacks item %s:\n%s", id, report)
		}
		if _, err := os.Stat(filepath.Join(home, engine.WorktreesDir, runID, "app", id)); !os.IsNotExist(err) {
			t.Errorf("worktree of %s still there (%v)", id, err)
		}
	}
}

// TestMergeConflictFailsItem: of two items changing the same file, the one
// merged second conflicts, fails with reason "conflict" and keeps its
// worktree.
func TestMergeConflictFailsItem(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	repo := newRepo(t, true)
	unit := newUnit(t, "demo", map[string]string{"app": repo}, map[string]string{"a": "app", "b": "app"})
	same := func(content string) []fake.Action {
		return []fake.Action{
			{Write: map[string]string{"README": content, "report.md": itemReport}, Commit: "Edit README"},
			{Agent: []string{"done", "--report", "report.md"}},
		}
	}
	startEngine(t, home, map[string][]fake.Action{
		"a/1": same("from a\n"),
		"b/1": same("from b\n"),
	})
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	events := waitEvent(t, home, runID, core.EvItemFailed)

	merged, failed := "", ""
	for _, ev := range events {
		switch ev.Type {
		case core.EvItemMerged:
			merged = ev.Item
		case core.EvItemFailed:
			if failed != "" {
				continue // the failed item's next attempt, not scripted here
			}
			var d core.ItemFailedData
			if err := json.Unmarshal(ev.Data, &d); err != nil {
				t.Fatal(err)
			}
			if d.Reason != engine.ConflictReason {
				t.Fatalf("item.failed reason %q, want %q", d.Reason, engine.ConflictReason)
			}
			failed = ev.Item
		}
	}
	if merged == "" || failed == "" || merged == failed {
		t.Fatalf("merged %q, failed %q:\n%v", merged, failed, eventTypes(events))
	}
	if _, err := os.Stat(filepath.Join(home, engine.WorktreesDir, runID, "app", failed)); err != nil {
		t.Errorf("worktree of the failed item: %v", err)
	}
}

// TestMergeNoChangeItem: an item that finishes with --no-change is merged
// at the unit branch tip with no merge commit, and the run completes.
func TestMergeNoChangeItem(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	repo := newRepo(t, true)
	unit := newUnit(t, "demo", map[string]string{"app": repo}, map[string]string{"a": "app"})
	startEngine(t, home, map[string][]fake.Action{"a/1": {
		{Write: map[string]string{"report.md": itemReport}},
		{Agent: []string{"done", "--no-change", "--reason", "already done", "--report", "report.md"}},
	}})
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	events := waitEvent(t, home, runID, core.EvUnitComplete)
	base := gitT(t, repo, "rev-parse", "main")
	for _, ev := range events {
		if ev.Type != core.EvItemMerged {
			continue
		}
		var d core.ItemMergedData
		if err := json.Unmarshal(ev.Data, &d); err != nil {
			t.Fatal(err)
		}
		if d.Commit != base {
			t.Errorf("item.merged commit %s, want the base %s", d.Commit, base)
		}
	}
	if tip := gitT(t, repo, "rev-parse", "refs/heads/conflux/demo"); tip != base {
		t.Errorf("unit branch at %s, want the base %s", tip, base)
	}
}
