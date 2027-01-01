package engine_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/gxmas/conflux/internal/agent/fake"
	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/engine"
	"github.com/gxmas/conflux/internal/eventlog"
	"github.com/gxmas/conflux/internal/rpc"
)

// proposalTitle and proposalID are the title of the proposal the tests
// make and the ID the engine gives it.
const (
	proposalTitle = "Add a cache"
	proposalID    = "add-a-cache"
)

// proposeScript commits file, proposes proposalTitle after item "a", then
// finishes.
func proposeScript(file string) []fake.Action {
	spec := "Cache reads.\n\n## Acceptance\n\n- reads hit the cache\n"
	return []fake.Action{
		{Write: map[string]string{file: file + "\n", "report.md": itemReport, "spec.md": spec}, Commit: "Add " + file},
		{Agent: []string{"propose", "--title", proposalTitle, "--spec", "spec.md", "--depends-on", "a"}},
		{Agent: []string{"done", "--report", "report.md"}},
	}
}

// setAutoAdd turns on auto_add_proposed in the unit folder's UNIT.md.
func setAutoAdd(t *testing.T, unit string) {
	t.Helper()
	path := filepath.Join(unit, "UNIT.md")
	doc, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	out := strings.Replace(string(doc), "status: ready\n", "status: ready\nsettings:\n  auto_add_proposed: true\n", 1)
	if err := os.WriteFile(path, []byte(out), 0o644); err != nil {
		t.Fatal(err)
	}
}

// eventsOf returns the payloads of run runID's events of type typ.
func eventsOf[T any](t *testing.T, home, runID, typ string) []T {
	t.Helper()
	events, err := eventlog.ReadAll(filepath.Join(engine.RunDir(home, runID), core.EventsFile))
	if err != nil {
		t.Fatal(err)
	}
	var out []T
	for _, ev := range events {
		if ev.Type != typ {
			continue
		}
		var d T
		if err := json.Unmarshal(ev.Data, &d); err != nil {
			t.Fatal(err)
		}
		out = append(out, d)
	}
	return out
}

// openQuestions returns the run's unanswered questions.
func openQuestions(t *testing.T, home, runID string) []engine.QuestionStatus {
	t.Helper()
	st, err := engine.ReadStatus(home, runID)
	if err != nil {
		t.Fatal(err)
	}
	var out []engine.QuestionStatus
	for _, q := range st.Runs[0].Questions {
		if !q.Answered {
			out = append(out, q)
		}
	}
	return out
}

func callExport(t *testing.T, home string, args engine.ExportArgs) (engine.ExportData, error) {
	t.Helper()
	c, err := rpc.Dial(home, false)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	var out engine.ExportData
	err = c.Call(rpc.CmdExportProposed, args, &out)
	return out, err
}

// TestProposalQuestionAcceptedRunsAndMerges: b's proposal becomes a
// question that holds the unit; accept adds the item, which runs, merges
// and is marked proposed in status; unit.json holds it, so the run replays
// from its files; export writes only into --to.
func TestProposalQuestionAcceptedRunsAndMerges(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	repo := newRepo(t, true)
	unit := newUnit(t, "demo", map[string]string{"app": repo}, map[string]string{"a": "app", "b": "app"})
	startEngine(t, home, map[string][]fake.Action{
		"a/1":             doneScript("a.txt"),
		"b/1":             proposeScript("b.txt"),
		proposalID + "/1": doneScript("cache.txt"),
	})
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	waitStates(t, home, runID, map[string]string{"a": "merged", "b": "merged"})
	qs := openQuestions(t, home, runID)
	if len(qs) != 1 || !reflect.DeepEqual(qs[0].Options, []string{core.AnswerAccept, core.AnswerReject}) || !strings.Contains(qs[0].Text, proposalTitle) {
		t.Fatalf("open questions = %+v", qs)
	}
	st, _ := engine.ReadStatus(home, runID)
	if st.Runs[0].State != string(core.UnitWaiting) {
		t.Fatalf("unit is %s while the proposal waits, want waiting", st.Runs[0].State)
	}

	if out := callAnswer(t, home, engine.AnswerArgs{RunID: runID, QuestionID: qs[0].ID, Answer: "maybe"}); out.Accepted {
		t.Fatal("an answer that is not an option was accepted")
	}
	if out := callAnswer(t, home, engine.AnswerArgs{RunID: runID, QuestionID: qs[0].ID, Answer: core.AnswerAccept}); !out.Accepted {
		t.Fatalf("accept refused: %s", out.Reason)
	}
	waitStates(t, home, runID, map[string]string{"a": "merged", "b": "merged", proposalID: "merged"})
	waitEvent(t, home, runID, core.EvUnitComplete)

	st, err = engine.ReadStatus(home, runID)
	if err != nil || st.Runs[0].Error != "" {
		t.Fatalf("status: %v %+v", err, st)
	}
	for _, it := range st.Runs[0].Items {
		if it.Proposed != (it.ID == proposalID) {
			t.Errorf("item %s: proposed = %v", it.ID, it.Proposed)
		}
	}
	if _, err := os.Stat(filepath.Join(engine.RunDir(home, runID), engine.ProposedDir, proposalID+".md")); err != nil {
		t.Errorf("accepted proposal not stored: %v", err)
	}

	before := listTree(t, unit)
	to := t.TempDir()
	out, err := callExport(t, home, engine.ExportArgs{RunID: runID, To: to})
	if err != nil {
		t.Fatal(err)
	}
	want := []string{filepath.Join(to, "items", proposalID+".md")}
	if !reflect.DeepEqual(out.Files, want) {
		t.Fatalf("exported %v, want %v", out.Files, want)
	}
	if got := listTree(t, to); len(got) != 3 { // to, to/items, the file
		t.Errorf("export wrote more than the item file:\n%s", strings.Join(got, "\n"))
	}
	if after := listTree(t, unit); !reflect.DeepEqual(after, before) {
		t.Error("export changed the unit folder")
	}
	doc, err := os.ReadFile(want[0])
	if err != nil || !strings.Contains(string(doc), "title: "+proposalTitle) || !strings.Contains(string(doc), "## Acceptance") {
		t.Errorf("exported file: %v\n%s", err, doc)
	}
	if _, err := callExport(t, home, engine.ExportArgs{RunID: runID, To: to}); err == nil || !strings.Contains(err.Error(), "already exist") {
		t.Errorf("second export: err = %v", err)
	}
}

// TestProposalRejected: reject leaves the proposal out and the run
// completes without it.
func TestProposalRejected(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	repo := newRepo(t, true)
	unit := newUnit(t, "demo", map[string]string{"app": repo}, map[string]string{"a": "app"})
	startEngine(t, home, map[string][]fake.Action{"a/1": proposeScript("a.txt")})
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	waitEvent(t, home, runID, core.EvQuestionAsked)
	qs := openQuestions(t, home, runID)
	if len(qs) != 1 {
		t.Fatalf("open questions = %+v", qs)
	}
	if out := callAnswer(t, home, engine.AnswerArgs{RunID: runID, QuestionID: qs[0].ID, Answer: core.AnswerReject}); !out.Accepted {
		t.Fatalf("reject refused: %s", out.Reason)
	}
	events := waitEvent(t, home, runID, core.EvUnitComplete)
	for _, ev := range events {
		if ev.Type == core.EvItemAdded {
			t.Errorf("rejected proposal added: %v", eventTypes(events))
		}
	}
	out, err := callExport(t, home, engine.ExportArgs{RunID: runID, To: t.TempDir()})
	if err != nil || len(out.Files) != 0 {
		t.Errorf("export after reject: %v %v", out.Files, err)
	}
}

// TestProposalAutoAdded: with auto_add_proposed the proposal is added with
// no question and runs.
func TestProposalAutoAdded(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	repo := newRepo(t, true)
	unit := newUnit(t, "demo", map[string]string{"app": repo}, map[string]string{"a": "app"})
	setAutoAdd(t, unit)
	startEngine(t, home, map[string][]fake.Action{
		"a/1":             proposeScript("a.txt"),
		proposalID + "/1": doneScript("cache.txt"),
	})
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	events := waitEvent(t, home, runID, core.EvUnitComplete)
	waitStates(t, home, runID, map[string]string{"a": "merged", proposalID: "merged"})
	for _, ev := range events {
		if ev.Type == core.EvQuestionAsked {
			t.Errorf("auto-added proposal asked a question: %v", eventTypes(events))
		}
	}
}

// TestDuplicateProposalsMerged: a and b propose the same title; it is one
// proposal listing both, with one question.
func TestDuplicateProposalsMerged(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	repo := newRepo(t, true)
	unit := newUnit(t, "demo", map[string]string{"app": repo}, map[string]string{"a": "app", "b": "app"})
	startEngine(t, home, map[string][]fake.Action{
		"a/1": proposeScript("a.txt"),
		"b/1": proposeScript("b.txt"),
	})
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	waitStates(t, home, runID, map[string]string{"a": "merged", "b": "merged"})
	props := eventsOf[core.ItemProposedData](t, home, runID, core.EvItemProposed)
	if len(props) != 2 {
		t.Fatalf("item.proposed events = %+v", props)
	}
	last := props[len(props)-1]
	by := slices.Sorted(slices.Values(last.By))
	if last.ID != proposalID || !reflect.DeepEqual(by, []string{"a", "b"}) {
		t.Errorf("last item.proposed = %+v, want %s by a and b", last, proposalID)
	}
	if qs := eventsOf[core.QuestionAskedData](t, home, runID, core.EvQuestionAsked); len(qs) != 1 || qs[0].Proposal != proposalID {
		t.Errorf("questions = %+v, want one about %s", qs, proposalID)
	}
}
