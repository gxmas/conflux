package engine_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gxmas/conflux/internal/agent/fake"
	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/engine"
	"github.com/gxmas/conflux/internal/eventlog"
)

// setProfile replaces the repo profile on main with yaml.
func setProfile(t *testing.T, repo, yaml string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(repo, ".conflux.yaml"), []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	gitT(t, repo, "commit", "-q", "-am", "Set profile")
}

// setChecks adds checks to item id of the unit folder.
func setChecks(t *testing.T, unit, id string, checks ...string) {
	t.Helper()
	path := filepath.Join(unit, "items", id+".md")
	doc, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	out := strings.Replace(string(doc), "\ntitle:", "\nchecks: [\""+strings.Join(checks, "\", \"")+"\"]\ntitle:", 1)
	if err := os.WriteFile(path, []byte(out), 0o644); err != nil {
		t.Fatal(err)
	}
}

// writeA is an attempt that commits a.txt with content and finishes.
func writeA(content string) []fake.Action {
	return []fake.Action{
		{Write: map[string]string{"a.txt": content, "report.md": itemReport}, Commit: "Write a.txt"},
		{Agent: []string{"done", "--report", "report.md"}},
	}
}

// checkKinds lists the kind and result of each check event of item.
func checkKinds(t *testing.T, events []eventlog.Event, item string) []string {
	t.Helper()
	var out []string
	for _, ev := range events {
		if ev.Item != item {
			continue
		}
		switch ev.Type {
		case core.EvCheckStarted:
			var d core.CheckStartedData
			if err := json.Unmarshal(ev.Data, &d); err != nil {
				t.Fatal(err)
			}
			out = append(out, d.Kind)
		case core.EvCheckPassed, core.EvCheckFailed:
			out = append(out, ev.Type)
		}
	}
	return out
}

// failedEvent returns the data of the first item.failed of item and the
// type of the event right after it.
func failedEvent(t *testing.T, events []eventlog.Event, item string) (core.ItemFailedData, string) {
	t.Helper()
	for i, ev := range events {
		if ev.Type != core.EvItemFailed || ev.Item != item {
			continue
		}
		var d core.ItemFailedData
		if err := json.Unmarshal(ev.Data, &d); err != nil {
			t.Fatal(err)
		}
		next := ""
		if i+1 < len(events) {
			next = events[i+1].Type
		}
		return d, next
	}
	t.Fatalf("no item.failed for %s:\n%v", item, eventTypes(events))
	return core.ItemFailedData{}, ""
}

// TestScopedTestFailureRetries: the build, then the item's check, then the
// scoped test run when the item finishes; the scoped test fails, the item
// gets a fresh agent on attempt 2 with the log path in item.failed, and
// attempt 2 passes and merges.
func TestScopedTestFailureRetries(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	repo := newRepo(t, true)
	setProfile(t, repo, `version: 1
build: "true"
test:
  full: "true"
  scoped: "grep ok {targets}.txt"
  scope:
    - paths: ["*.txt", "*.md"] # the agent commits report.md too
      targets: ["a"]
`)
	unit := newUnit(t, "demo", map[string]string{"app": repo}, map[string]string{"a": "app"})
	setChecks(t, unit, "a", "test -e a.txt")
	startEngine(t, home, map[string][]fake.Action{
		"a/1": writeA("bad\n"),
		"a/2": writeA("ok\n"),
	})
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	events := waitEvent(t, home, runID, core.EvUnitComplete)

	failed, next := failedEvent(t, events, "a")
	wantLog := filepath.Join(engine.AttemptDir(home, runID, "a", 1), engine.ChecksDir, "3.log")
	if failed.Output != wantLog || failed.Reason != "test failed: grep ok a.txt" {
		t.Errorf("item.failed %+v, want output %s", failed, wantLog)
	}
	if next != core.EvItemStarted {
		t.Errorf("event after item.failed: %s, want the next attempt's item.started", next)
	}
	data, err := os.ReadFile(wantLog)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "exit status 1") {
		t.Errorf("failed log:\n%s", data)
	}
	for _, k := range []string{"1", "2", "3"} {
		if _, err := os.Stat(filepath.Join(engine.AttemptDir(home, runID, "a", 2), engine.ChecksDir, k+".log")); err != nil {
			t.Error(err)
		}
	}

	pass := core.EvCheckPassed
	want := []string{
		core.CheckBuild, pass, core.CheckItem, pass, core.CheckTest, core.EvCheckFailed, // attempt 1
		core.CheckBuild, pass, core.CheckItem, pass, core.CheckTest, pass, // attempt 2
		core.CheckBuild, pass, core.CheckItem, pass, core.CheckMergeTest, pass, // the merge
	}
	if got := checkKinds(t, events, "a"); !reflect.DeepEqual(got, want) {
		t.Errorf("checks %v, want %v", got, want)
	}
	if got := gitT(t, repo, "show", "conflux/demo:a.txt"); got != "ok" {
		t.Errorf("a.txt on the unit branch: %q", got)
	}
}

// TestMergeTestFailureSendsBack: the merge test fails on attempt 1's
// candidate, so the unit branch doesn't move and the item goes back with
// the log; attempt 2 merges.
func TestMergeTestFailureSendsBack(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	repo := newRepo(t, true)
	setProfile(t, repo, "version: 1\ntest:\n  full: \"true\"\nmerge_test: \"grep ok a.txt\"\n")
	base := gitT(t, repo, "rev-parse", "main")
	unit := newUnit(t, "demo", map[string]string{"app": repo}, map[string]string{"a": "app"})
	startEngine(t, home, map[string][]fake.Action{
		"a/1": writeA("bad\n"),
		"a/2": writeA("ok\n"),
	})
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	events := waitEvent(t, home, runID, core.EvUnitComplete)

	failed, _ := failedEvent(t, events, "a")
	wantLog := filepath.Join(engine.AttemptDir(home, runID, "a", 1), engine.MergeChecksDir, "1.log")
	if failed.Output != wantLog || failed.Reason != "merge_test failed: grep ok a.txt" {
		t.Errorf("item.failed %+v, want output %s", failed, wantLog)
	}
	if _, err := os.Stat(wantLog); err != nil {
		t.Error(err)
	}
	candidates := 0
	for _, ev := range events {
		if ev.Type == core.EvMergeCandidate {
			candidates++
		}
	}
	if candidates != 1 {
		t.Errorf("%d merge.candidate events, want 1 (attempt 2's):\n%v", candidates, eventTypes(events))
	}
	if n := gitT(t, repo, "rev-list", "--count", "--first-parent", base+"..conflux/demo"); n != "1" {
		t.Errorf("unit branch has %s first-parent commits over the base, want 1", n)
	}
	if got := gitT(t, repo, "show", "conflux/demo:a.txt"); got != "ok" {
		t.Errorf("a.txt on the unit branch: %q", got)
	}
}

// TestChecksOutOfAttempts: an item whose checks fail on every attempt asks
// the human after the last one.
func TestChecksOutOfAttempts(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	repo := newRepo(t, true)
	unit := newUnit(t, "demo", map[string]string{"app": repo}, map[string]string{"a": "app"})
	setChecks(t, unit, "a", "false")
	scripts := map[string][]fake.Action{}
	for _, n := range []string{"1", "2", "3"} {
		scripts["a/"+n] = writeA(n + "\n")
	}
	startEngine(t, home, scripts)
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	waitStates(t, home, runID, map[string]string{"a": string(core.ItemWaiting)})

	events := waitEvent(t, home, runID, core.EvQuestionAsked)
	starts := 0
	for _, ev := range events {
		if ev.Type == core.EvItemStarted {
			starts++
		}
	}
	if starts != core.DefaultAttempts {
		t.Errorf("%d attempts, want %d:\n%v", starts, core.DefaultAttempts, eventTypes(events))
	}
	last := events[len(events)-1]
	var q core.QuestionAskedData
	if err := json.Unmarshal(last.Data, &q); err != nil {
		t.Fatal(err)
	}
	if last.Type != core.EvQuestionAsked || q.Item != "a" || !reflect.DeepEqual(q.Options, []string{core.AnswerRetry, core.AnswerDrop, core.AnswerRaiseLimit}) {
		t.Errorf("last event %s %+v", last.Type, q)
	}
}
