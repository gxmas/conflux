package engine_test

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gxmas/conflux/internal/agent/fake"
	"github.com/gxmas/conflux/internal/agentcli"
	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/engine"
)

// overlapReport is itemReport with lines as its "## Overlap" section.
func overlapReport(lines string) string {
	return strings.Replace(itemReport, "## Overlap\nnone\n", "## Overlap\n"+lines, 1)
}

// overlapUnit makes a repo and a unit whose item b depends on item a, each
// adding its own file, with no conflict. Each item's first attempt is
// scripted, finishing with a report whose "## Overlap" section is
// overlapA or overlapB.
func overlapUnit(t *testing.T, overlapA, overlapB string) (repo, unit string, scripts map[string][]fake.Action) {
	t.Helper()
	repo = newRepo(t, true)
	unit = newUnit(t, "demo", map[string]string{"app": repo}, map[string]string{"a": "app", "b": "app"})
	setDeps(t, unit, "b", "a")
	scripts = map[string][]fake.Action{}
	for id, overlap := range map[string]string{"a": overlapA, "b": overlapB} {
		scripts[id+"/1"] = []fake.Action{
			{Write: map[string]string{id + ".txt": id + "\n", "report.md": overlapReport(overlap)}, Commit: "Add " + id},
			{Agent: []string{"done", "--report", "report.md"}},
		}
	}
	return repo, unit, scripts
}

// reviewDone ends an overlap review with done.
var reviewDone = []fake.Action{
	{Write: map[string]string{"integrator-report.md": itemReport}},
	{Agent: []string{"done", "--report", "integrator-report.md"}},
}

// TestOverlapReviewOnMergedItem: b's report names a, which is merged, and
// an ID that is not in the unit; the integrator reviews b against a on the
// merge's diff, the unknown ID is recorded in overlap.ignored, b merges,
// and the merge record holds the review.
func TestOverlapReviewOnMergedItem(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	_, unit, scripts := overlapUnit(t, "none\n", "- a: both add a text file\n- ghost: not an item\n")
	scripts["integrator/b"] = reviewDone
	startEngine(t, home, scripts)
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	events := waitEvent(t, home, runID, core.EvUnitComplete)

	if n := countAny(events, core.EvItemMerged); n != 2 {
		t.Errorf("%d item.merged, want 2:\n%v", n, eventTypes(events))
	}
	ignored := payloads[core.OverlapIgnoredData](t, events, core.EvOverlapIgnored)
	if want := []core.OverlapIgnoredData{{Items: []string{"ghost"}}}; !reflect.DeepEqual(ignored, want) {
		t.Errorf("overlap.ignored %+v, want %+v", ignored, want)
	}
	out := filepath.Join(engine.AttemptDir(home, runID, "b", 1), "integrator-1")
	p := readFile(t, filepath.Join(out, engine.PromptFile))
	for _, want := range []string{"# Review an overlap", "+b", "### b: Item b (being merged)", "### a: Item a (already merged)"} {
		if !strings.Contains(p, want) {
			t.Errorf("review prompt lacks %q:\n%s", want, p)
		}
	}
	want := engine.MergeRecord{Repo: "app", Items: []string{"b"}, Conflicts: []agentcli.Resolution{}, Overlap: &engine.OverlapReview{
		Items: []string{"a"}, Outcome: "done", Output: out,
	}}
	if rec := readRecord(t, home, runID, 1); !reflect.DeepEqual(rec, want) {
		t.Errorf("merge record = %+v, want %+v", rec, want)
	}
}

// TestOverlapReviewReworkSendsItemBack: the review of b against a sends b
// back; b's attempt 2 prompt has the notes, its second review passes and
// it merges. Each review writes a merge record.
func TestOverlapReviewReworkSendsItemBack(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	_, unit, scripts := overlapUnit(t, "none\n", "- a: both add a text file\n")
	scripts["integrator/b/1"] = []fake.Action{
		{Write: map[string]string{"notes.md": "Name b.txt like a.txt.\n"}},
		{Agent: []string{"rework", "--notes", "notes.md"}},
	}
	scripts["integrator/b/2"] = reviewDone
	scripts["b/2"] = []fake.Action{
		{Write: map[string]string{"b.txt": "b, renamed\n"}, Commit: "Rename"},
		{Agent: []string{"done", "--report", "report.md"}},
	}
	startEngine(t, home, scripts)
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	events := waitEvent(t, home, runID, core.EvUnitComplete)

	reworks := payloads[core.ItemReworkData](t, events, core.EvItemRework)
	if len(reworks) != 1 {
		t.Fatalf("%d item.rework, want 1:\n%v", len(reworks), eventTypes(events))
	}
	if p := readFile(t, filepath.Join(engine.AttemptDir(home, runID, "b", 2), engine.PromptFile)); !strings.Contains(p, "Name b.txt like a.txt.") {
		t.Errorf("attempt 2 prompt lacks the notes:\n%s", p)
	}
	waitStates(t, home, runID, map[string]string{"a": "merged", "b": "merged"})
	for n, outcome := range map[int]string{1: "rework", 2: "done"} {
		if rec := readRecord(t, home, runID, n); rec.Overlap == nil || rec.Overlap.Outcome != outcome || !reflect.DeepEqual(rec.Items, []string{"b"}) {
			t.Errorf("merge record %d = %+v, want b's review with %s", n, rec, outcome)
		}
	}
}

// TestOverlapNoReview: no review runs (there is no integrator script, so
// one would fail and ask) when a report's Overlap section is empty or
// names only an item not merged yet: a names b, which merges after it.
func TestOverlapNoReview(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	_, unit, scripts := overlapUnit(t, "- b: both add a text file\n", "none\n")
	startEngine(t, home, scripts)
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	events := waitEvent(t, home, runID, core.EvUnitComplete)

	for _, typ := range []string{core.EvQuestionAsked, core.EvOverlapIgnored} {
		if n := countAny(events, typ); n != 0 {
			t.Errorf("%d %s, want 0:\n%v", n, typ, eventTypes(events))
		}
	}
	if _, err := os.Stat(filepath.Join(engine.RunDir(home, runID), engine.MergesDir)); !os.IsNotExist(err) {
		t.Errorf("merge records written with no review (%v)", err)
	}
}
