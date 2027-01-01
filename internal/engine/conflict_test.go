package engine_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gxmas/conflux/internal/agent/fake"
	"github.com/gxmas/conflux/internal/agentcli"
	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/engine"
	"github.com/gxmas/conflux/internal/eventlog"
)

// conflictProfile builds by checking README, so a resolution's build step
// shows in the log.
const conflictProfile = "version: 1\nbuild: \"test -f README\"\ntest:\n  full: \"true\"\n"

// resolvedReadme is README once the integrator keeps both items' lines.
const resolvedReadme = "from a\nfrom b\n"

// conflictUnit makes a repo and a unit whose items a and b each rewrite
// README, so whichever merges second conflicts. Each item's first attempt
// is scripted; integrator, when not nil, is the script of the integrator
// session on either item's conflict.
func conflictUnit(t *testing.T, integrator []fake.Action) (repo, unit string, scripts map[string][]fake.Action) {
	t.Helper()
	repo = newRepo(t, true)
	setProfile(t, repo, conflictProfile)
	unit = newUnit(t, "demo", map[string]string{"app": repo}, map[string]string{"a": "app", "b": "app"})
	scripts = map[string][]fake.Action{}
	for _, id := range []string{"a", "b"} {
		scripts[id+"/1"] = []fake.Action{
			{Write: map[string]string{"README": "from " + id + "\n", "report.md": itemReport}, Commit: "Edit README"},
			{Agent: []string{"done", "--report", "report.md"}},
		}
		if integrator != nil {
			scripts["integrator/"+id] = integrator
		}
	}
	return repo, unit, scripts
}

// integratorDone resolves README's conflict with kind and finishes.
func integratorDone(kind string) []fake.Action {
	return []fake.Action{
		{Write: map[string]string{"README": resolvedReadme, "integrator-report.md": itemReport}},
		{Agent: []string{"resolve", "--file", "README", "--kind", kind, "--note", "kept both lines"}},
		{Agent: []string{"done", "--report", "integrator-report.md"}},
	}
}

// other returns the item of a and b that is not item.
func other(item string) string {
	if item == "a" {
		return "b"
	}
	return "a"
}

// readRecord reads merge record n of the run.
func readRecord(t *testing.T, home, runID string, n int) engine.MergeRecord {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(engine.RunDir(home, runID), engine.MergesDir, fmt.Sprintf("%d.json", n)))
	if err != nil {
		t.Fatal(err)
	}
	var rec engine.MergeRecord
	if err := json.Unmarshal(data, &rec); err != nil {
		t.Fatalf("merge record %s: %v", data, err)
	}
	return rec
}

// integratorBuild returns the item whose resolution was built: the item of
// the check.passed whose log is under an integrator output folder.
func integratorBuild(t *testing.T, events []eventlog.Event) string {
	t.Helper()
	for _, ev := range events {
		if ev.Type != core.EvCheckPassed {
			continue
		}
		var d core.CheckResultData
		if err := json.Unmarshal(ev.Data, &d); err != nil {
			t.Fatal(err)
		}
		if d.Kind == core.CheckBuild && strings.Contains(d.Log, string(filepath.Separator)+"integrator-1"+string(filepath.Separator)) {
			return ev.Item
		}
	}
	t.Fatalf("no build of a resolution:\n%v", eventTypes(events))
	return ""
}

// TestConflictResolvedAndMerged: the integrator resolves a mechanical
// conflict, the engine builds the resolution and commits it, both items
// merge and the merge record holds the resolution.
func TestConflictResolvedAndMerged(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	repo, unit, scripts := conflictUnit(t, integratorDone("mechanical"))
	startEngine(t, home, scripts)
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	events := waitEvent(t, home, runID, core.EvUnitComplete)

	item := integratorBuild(t, events)
	if got := gitT(t, repo, "show", "conflux/demo:README"); got+"\n" != resolvedReadme {
		t.Errorf("README on the unit branch = %q, want %q", got, resolvedReadme)
	}
	if got := gitT(t, repo, "log", "-1", "--format=%s", "conflux/demo"); got != "Merge "+item+": Item "+item {
		t.Errorf("unit branch tip %q, want the resolved merge of %s", got, item)
	}
	want := engine.MergeRecord{Repo: "app", Items: []string{item}, Conflicts: []agentcli.Resolution{
		{File: "README", Kind: "mechanical", Note: "kept both lines"},
	}}
	if rec := readRecord(t, home, runID, 1); !reflect.DeepEqual(rec, want) {
		t.Errorf("merge record = %+v, want %+v", rec, want)
	}
	if n := countAny(events, core.EvItemMerged); n != 2 {
		t.Errorf("%d item.merged, want 2:\n%v", n, eventTypes(events))
	}
}

// TestConflictIntentAsks: an intent resolution stops the merge of the
// conflicting item with a question; the other item merges, and the merge
// record holds the intent conflict.
func TestConflictIntentAsks(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	_, unit, scripts := conflictUnit(t, integratorDone("intent"))
	startEngine(t, home, scripts)
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	events := waitEvent(t, home, runID, core.EvQuestionAsked)

	qs := payloads[core.QuestionAskedData](t, events, core.EvQuestionAsked)
	q := qs[0]
	if !strings.Contains(q.Text, "README: kept both lines") || !reflect.DeepEqual(q.Options, []string{core.AnswerRetry, core.AnswerDrop}) {
		t.Errorf("question = %+v", q)
	}
	merged := other(q.Item)
	waitStates(t, home, runID, map[string]string{merged: "merged", q.Item: "waiting"})
	want := engine.MergeRecord{Repo: "app", Items: []string{q.Item}, Conflicts: []agentcli.Resolution{
		{File: "README", Kind: "intent", Note: "kept both lines"},
	}}
	if rec := readRecord(t, home, runID, 1); !reflect.DeepEqual(rec, want) {
		t.Errorf("merge record = %+v, want %+v", rec, want)
	}
}

// TestConflictReworkSendsItemBack: the integrator sends the conflicting
// item back; it returns to running on attempt 2 in its worktree with the
// unit branch being merged in and the notes in its prompt, resolves and
// commits, and merges.
func TestConflictReworkSendsItemBack(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	repo, unit, scripts := conflictUnit(t, []fake.Action{
		{Write: map[string]string{"notes.md": "Keep both README lines.\n"}},
		{Agent: []string{"rework", "--notes", "notes.md"}},
	})
	for _, id := range []string{"a", "b"} {
		scripts[id+"/2"] = []fake.Action{
			{Write: map[string]string{"README": resolvedReadme}, Commit: "Merge the unit branch"},
			{Agent: []string{"done", "--report", "report.md"}},
		}
	}
	startEngine(t, home, scripts)
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	events := waitEvent(t, home, runID, core.EvUnitComplete)

	var reworks []eventlog.Event
	for _, ev := range events {
		if ev.Type == core.EvItemRework {
			reworks = append(reworks, ev)
		}
	}
	if len(reworks) != 1 {
		t.Fatalf("%d item.rework, want 1:\n%v", len(reworks), eventTypes(events))
	}
	item := reworks[0].Item
	var rework core.ItemReworkData
	if err := json.Unmarshal(reworks[0].Data, &rework); err != nil {
		t.Fatal(err)
	}
	notes := readFile(t, rework.Notes)
	for _, want := range []string{"Keep both README lines.", "resolve the conflicts in README"} {
		if !strings.Contains(notes, want) {
			t.Errorf("rework notes lack %q:\n%s", want, notes)
		}
	}
	if p := readFile(t, filepath.Join(engine.AttemptDir(home, runID, item, 2), engine.PromptFile)); !strings.Contains(p, "Keep both README lines.") {
		t.Errorf("attempt 2 prompt lacks the notes:\n%s", p)
	}
	if got := gitT(t, repo, "show", "conflux/demo:README"); got+"\n" != resolvedReadme {
		t.Errorf("README on the unit branch = %q, want %q", got, resolvedReadme)
	}
	if rec := readRecord(t, home, runID, 1); rec.Repo != "app" || !reflect.DeepEqual(rec.Items, []string{item}) || len(rec.Conflicts) != 0 {
		t.Errorf("merge record = %+v", rec)
	}
}

// TestConflictIntegratorFailsTwiceAsks: two integrator sessions that fail
// on the same conflict (here, they can't start) become a question, and the
// conflicting item keeps its worktree.
func TestConflictIntegratorFailsTwiceAsks(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	_, unit, scripts := conflictUnit(t, nil)
	startEngine(t, home, scripts)
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	events := waitEvent(t, home, runID, core.EvQuestionAsked)

	q := payloads[core.QuestionAskedData](t, events, core.EvQuestionAsked)[0]
	if !strings.Contains(q.Text, "failed 2 times") || strings.Count(q.Tried, "the integrator did not start") != 2 {
		t.Errorf("question = %+v", q)
	}
	waitStates(t, home, runID, map[string]string{other(q.Item): "merged", q.Item: "waiting"})
	if _, err := os.Stat(filepath.Join(home, engine.WorktreesDir, runID, "app", q.Item)); err != nil {
		t.Errorf("worktree of the conflicting item: %v", err)
	}
	if _, err := os.Stat(filepath.Join(engine.RunDir(home, runID), engine.MergesDir)); !os.IsNotExist(err) {
		t.Errorf("merge records written for failed sessions (%v)", err)
	}
}
