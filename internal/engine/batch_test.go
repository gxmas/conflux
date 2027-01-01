package engine_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gxmas/conflux/internal/agent/fake"
	"github.com/gxmas/conflux/internal/config"
	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/engine"
	"github.com/gxmas/conflux/internal/eventlog"
)

// batchStagger is how much later each item of batchUnit finishes than the
// one before it, so the three are queued in ID order.
const batchStagger = 300 * time.Millisecond

// batchIDs are the items of batchUnit, in the order they are queued.
var batchIDs = []string{"a", "b", "c"}

// turnBatchingOff sets batching: false in the unit folder, so every batch
// is one item.
func turnBatchingOff(t *testing.T, unit string) {
	t.Helper()
	path := filepath.Join(unit, "UNIT.md")
	doc, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	out := strings.Replace(string(doc), "status: ready\n", "status: ready\nsettings:\n  batching: false\n", 1)
	if err := os.WriteFile(path, []byte(out), 0o644); err != nil {
		t.Fatal(err)
	}
}

// batchUnit makes a repo with mergeTest as its profile's merge test, and a
// unit of independent items a, b and c in it, each of whose first attempt
// writes <id>.txt with the content in first (default "ok") and finishes,
// c last. Later attempts write "ok".
func batchUnit(t *testing.T, mergeTest string, first map[string]string) (repo, unit string, scripts map[string][]fake.Action) {
	t.Helper()
	repo = newRepo(t, true)
	setProfile(t, repo, "version: 1\ntest:\n  full: \"true\"\nmerge_test: \""+mergeTest+"\"\n")
	items := map[string]string{}
	scripts = map[string][]fake.Action{}
	for i, id := range batchIDs {
		items[id] = "app"
		content := first[id]
		if content == "" {
			content = "ok"
		}
		scripts[id+"/1"] = append([]fake.Action{{Sleep: controlSleep + time.Duration(i)*batchStagger}}, writeFile(id, content)...)
		for _, n := range []string{"2", "3"} {
			scripts[id+"/"+n] = writeFile(id, "ok")
		}
	}
	unit = newUnit(t, "demo", map[string]string{"app": repo}, items)
	return repo, unit, scripts
}

// writeFile is an attempt that commits <id>.txt with content and finishes.
func writeFile(id, content string) []fake.Action {
	return []fake.Action{
		{Write: map[string]string{id + ".txt": content + "\n", "report.md": itemReport}, Commit: "Write " + id + ".txt"},
		{Agent: []string{"done", "--report", "report.md"}},
	}
}

// startQueued starts unit with an agent slot for each item and pauses it
// while the items run, so the three are queued together; resuming then
// lets the integrator take them.
func startQueued(t *testing.T, home, unit string, scripts map[string][]fake.Action) string {
	t.Helper()
	e := startEngine(t, home, scripts)
	cfg := &config.Config{Agent: fake.Name}
	cfg.Slots.Agents = len(batchIDs)
	e.SetConfig(cfg)
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	waitCount(t, home, runID, core.EvItemStarted, len(batchIDs))
	if err := e.Pause(runID, false); err != nil {
		t.Fatal(err)
	}
	queued := map[string]string{}
	for _, id := range batchIDs {
		queued[id] = string(core.ItemQueued)
	}
	waitStates(t, home, runID, queued)
	if err := e.Resume(runID); err != nil {
		t.Fatal(err)
	}
	return runID
}

// waitCount polls the run's log until it holds n events of type typ.
func waitCount(t *testing.T, home, runID, typ string, n int) {
	t.Helper()
	path := filepath.Join(engine.RunDir(home, runID), core.EventsFile)
	deadline := time.Now().Add(waitTimeout)
	var events []eventlog.Event
	for time.Now().Before(deadline) {
		events, _ = eventlog.ReadAll(path)
		if countAny(events, typ) >= n {
			return
		}
		time.Sleep(pollInterval)
	}
	t.Fatalf("fewer than %d %s in the log:\n%v", n, typ, eventTypes(events))
}

// countAny counts the events of type typ, whatever their item.
func countAny(events []eventlog.Event, typ string) int {
	n := 0
	for _, ev := range events {
		if ev.Type == typ {
			n++
		}
	}
	return n
}

// payloads decodes the data of every event of type typ into a new T.
func payloads[T any](t *testing.T, events []eventlog.Event, typ string) []T {
	t.Helper()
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

// mergeTests counts the merge tests run.
func mergeTests(t *testing.T, events []eventlog.Event) int {
	n := 0
	for _, d := range payloads[core.CheckStartedData](t, events, core.EvCheckStarted) {
		if d.Kind == core.CheckMergeTest {
			n++
		}
	}
	return n
}

// firstParentMerges lists the merge subjects on the unit branch since
// base, oldest first.
func firstParentMerges(t *testing.T, repo, base string) []string {
	t.Helper()
	out := gitT(t, repo, "log", "--reverse", "--first-parent", "--format=%s", base+"..conflux/demo")
	if out == "" {
		return nil
	}
	return strings.Split(out, "\n")
}

// TestBatchPasses: three items queued together merge as one batch, each
// with its own merge commit, under one merge test and one move of the unit
// branch.
func TestBatchPasses(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	repo, unit, scripts := batchUnit(t, "true", nil)
	base := gitT(t, repo, "rev-parse", "main")
	runID := startQueued(t, home, unit, scripts)
	events := waitEvent(t, home, runID, core.EvUnitComplete)

	batches := payloads[core.BatchStartedData](t, events, core.EvBatchStarted)
	if len(batches) != 1 || !reflect.DeepEqual(batches[0].Items, batchIDs) {
		t.Fatalf("batches %+v, want one of %v", batches, batchIDs)
	}
	cands := payloads[core.MergeCandidateData](t, events, core.EvMergeCandidate)
	if len(cands) != 1 || !reflect.DeepEqual(cands[0].Items, batchIDs) || cands[0].Base != base {
		t.Fatalf("candidates %+v, want one of %v on %s", cands, batchIDs, base)
	}
	if n := mergeTests(t, events); n != 1 {
		t.Errorf("%d merge tests, want 1", n)
	}
	want := []string{"Merge a: Item a", "Merge b: Item b", "Merge c: Item c"}
	if got := firstParentMerges(t, repo, base); !reflect.DeepEqual(got, want) {
		t.Errorf("unit branch merges %q, want %q", got, want)
	}
	merged := payloads[core.ItemMergedData](t, events, core.EvItemMerged)
	if len(merged) != 3 || merged[2].Commit != cands[0].Commit || merged[0].Commit == merged[1].Commit {
		t.Errorf("item.merged %+v, want three commits ending at %s", merged, cands[0].Commit)
	}
	for _, d := range merged {
		if !hasCommit(cands[0].Commits, d.Commit) {
			t.Errorf("item.merged commit %s not in the candidate's commits %v", d.Commit, cands[0].Commits)
		}
	}
}

// hasCommit reports whether commits holds commit as a value.
func hasCommit(commits map[string]string, commit string) bool {
	for _, c := range commits {
		if c == commit {
			return true
		}
	}
	return false
}

// TestBatchBisectsMiddleFailure: b breaks the merge test in a batch of a,
// b and c; bisection merges a, sends b back with its log and returns c to
// the queue; b's next attempt and c merge later.
func TestBatchBisectsMiddleFailure(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	repo, unit, scripts := batchUnit(t, "! grep -q bad b.txt", map[string]string{"b": "bad"})
	base := gitT(t, repo, "rev-parse", "main")
	runID := startQueued(t, home, unit, scripts)
	events := waitEvent(t, home, runID, core.EvUnitComplete)

	cands := payloads[core.MergeCandidateData](t, events, core.EvMergeCandidate)
	if len(cands) == 0 || !reflect.DeepEqual(cands[0].Items, []string{"a"}) || cands[0].Base != base {
		t.Fatalf("first candidate %+v, want a alone on %s", cands, base)
	}
	steps := payloads[core.BisectStepData](t, events, core.EvBisectStep)
	if len(steps) != 2 || steps[0].Good != base || steps[0].Testing != cands[0].Commit ||
		steps[1].Good != cands[0].Commit || steps[1].Bad != steps[0].Bad {
		t.Errorf("bisect steps %+v, want two: a alone, then a and b", steps)
	}
	i := indexOf(events, core.EvMergeCandidate, "")
	var got []string
	for _, ev := range events[i+1 : i+4] {
		got = append(got, ev.Type+" "+ev.Item)
	}
	want := []string{core.EvItemMerged + " a", core.EvItemFailed + " b", core.EvItemQueued + " c"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("after the first candidate %q, want %q", got, want)
	}
	failed, _ := failedEvent(t, events, "b")
	if failed.Reason != "merge_test failed: ! grep -q bad b.txt" || !strings.HasPrefix(failed.Output, filepath.Join(engine.AttemptDir(home, runID, "b", 1), engine.MergeChecksDir)) {
		t.Errorf("b's item.failed %+v", failed)
	}
	if merges := firstParentMerges(t, repo, base); len(merges) != 3 || merges[0] != "Merge a: Item a" {
		t.Errorf("unit branch merges %q, want a first, then b and c", merges)
	}
}

// TestBatchFirstItemFails: when the first item of the batch breaks the
// merge test, nothing merges; the others go back to the queue.
func TestBatchFirstItemFails(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	repo, unit, scripts := batchUnit(t, "! grep -q bad a.txt", map[string]string{"a": "bad"})
	base := gitT(t, repo, "rev-parse", "main")
	runID := startQueued(t, home, unit, scripts)
	events := waitEvent(t, home, runID, core.EvUnitComplete)

	i := indexOf(events, core.EvItemFailed, "a")
	if j := indexOf(events, core.EvMergeCandidate, ""); j < i {
		t.Fatalf("merge.candidate before a failed:\n%v", eventTypes(events))
	}
	var got []string
	for _, ev := range events[i+1 : i+3] {
		got = append(got, ev.Type+" "+ev.Item)
	}
	if want := []string{core.EvItemQueued + " b", core.EvItemQueued + " c"}; !reflect.DeepEqual(got, want) {
		t.Errorf("after a failed %q, want %q", got, want)
	}
	if steps := payloads[core.BisectStepData](t, events, core.EvBisectStep); len(steps) != 1 || steps[0].Good != base {
		t.Errorf("bisect steps %+v, want one testing a alone", steps)
	}
}

// TestBatchingOff: with batching off, three items queued together merge
// in three batches, each with its own merge test.
func TestBatchingOff(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	_, unit, scripts := batchUnit(t, "true", nil)
	turnBatchingOff(t, unit)
	runID := startQueued(t, home, unit, scripts)
	events := waitEvent(t, home, runID, core.EvUnitComplete)

	batches := payloads[core.BatchStartedData](t, events, core.EvBatchStarted)
	if len(batches) != 3 {
		t.Fatalf("batches %+v, want three", batches)
	}
	for i, b := range batches {
		if !reflect.DeepEqual(b.Items, batchIDs[i:i+1]) {
			t.Errorf("batch %d: %v, want [%s]", i, b.Items, batchIDs[i])
		}
	}
	if n := mergeTests(t, events); n != 3 {
		t.Errorf("%d merge tests, want 3", n)
	}
}

// indexOf returns the index of the first event of type typ with item, or
// len(events) when there is none.
func indexOf(events []eventlog.Event, typ, item string) int {
	for i, ev := range events {
		if ev.Type == typ && ev.Item == item {
			return i
		}
	}
	return len(events)
}
