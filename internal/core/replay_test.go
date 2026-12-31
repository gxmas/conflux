package core_test

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strconv"
	"strings"
	"testing"

	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/eventlog"
	"github.com/gxmas/conflux/internal/model"
)

const replayRunID = "t-20261231-abcd"

// replayUnit: in repo "lib", a; b and c depend on a; d depends on b and c.
// In repo "app", e depends on a. x is done outside the unit, y depends on x.
func replayUnit() *model.Unit {
	item := func(id, repo string, deps ...string) *model.Item {
		return &model.Item{ID: id, Repo: repo, DependsOn: deps}
	}
	u := &model.Unit{
		Name: "t",
		Items: map[string]*model.Item{
			"a": item("a", "lib"),
			"b": item("b", "lib", "a"),
			"c": item("c", "lib", "a"),
			"d": item("d", "lib", "b", "c"),
			"e": item("e", "app", "a"),
			"x": item("x", "lib"),
			"y": item("y", "lib", "x"),
		},
	}
	u.Items["x"].Done = true
	return u
}

type replayEv struct {
	typ, repo, item string
	data            any
}

// replayToMerged takes a ready item through to merged, alone in its batch.
func replayToMerged(repo, item, commit string) []replayEv {
	return []replayEv{
		{core.EvItemStarted, "", item, core.ItemStartedData{Attempt: 1, Worktree: "/wt/" + item, Branch: "item/" + item, BaseCommit: "base"}},
		{core.EvItemFinished, "", item, core.ItemFinishedData{Commit: item + "1"}},
		{core.EvVerifyStarted, "", item, nil},
		{core.EvVerifyPassed, "", item, nil},
		{core.EvItemQueued, "", item, nil},
		{core.EvBatchStarted, repo, "", core.BatchStartedData{Repo: repo, Items: []string{item}}},
		{core.EvMergeCandidate, repo, "", core.MergeCandidateData{Repo: repo, Commit: commit, Items: []string{item}}},
		{core.EvItemMerged, repo, item, core.ItemMergedData{Commit: commit}},
	}
}

// replayRecording is a whole run: retries, an interrupted restart, a failed
// item dropped by the human, its dependents told to run without it (waived),
// a two-item batch, a pause, the final check and completion.
func replayRecording() []replayEv {
	var r []replayEv
	add := func(evs ...replayEv) { r = append(r, evs...) }
	add(replayEv{core.EvRunStarted, "", "", core.RunStartedData{Unit: "t", BaseCommits: map[string]string{"lib": "l0", "app": "a0"}}})
	add(replayToMerged("lib", "a", "m-a")...)
	add(
		replayEv{core.EvItemStarted, "", "b", core.ItemStartedData{Attempt: 1, Worktree: "/wt/b", Branch: "item/b"}},
		replayEv{core.EvItemStarted, "", "b", core.ItemStartedData{Attempt: 1, Worktree: "/wt/b", Branch: "item/b"}}, // restart
		replayEv{core.EvItemFailed, "", "b", core.ItemFailedData{Reason: "checks", Output: "/out/b-1"}},
		replayEv{core.EvItemStarted, "", "b", core.ItemStartedData{Attempt: 2, Worktree: "/wt/b", Branch: "item/b"}},
		replayEv{core.EvItemStarted, "", "c", core.ItemStartedData{Attempt: 1, Worktree: "/wt/c", Branch: "item/c"}},
		replayEv{core.EvItemStarted, "", "y", core.ItemStartedData{Attempt: 1, Worktree: "/wt/y", Branch: "item/y"}},
		replayEv{core.EvQuestionAsked, "", "b", core.QuestionAskedData{ID: "q1", Item: "b", Text: "b keeps failing", Options: []string{"retry", "drop"}, Recommendation: "drop"}},
		replayEv{core.EvItemFinished, "", "c", core.ItemFinishedData{Commit: "c1"}},
		replayEv{core.EvItemFinished, "", "y", core.ItemFinishedData{Commit: "y1"}},
		replayEv{core.EvItemQueued, "", "c", nil},
		replayEv{core.EvItemQueued, "", "y", nil},
		replayEv{core.EvQuestionAnswered, "", "", core.QuestionAnsweredData{ID: "q1", Answer: core.AnswerDrop, Channel: "cli"}},
		replayEv{core.EvQuestionAsked, "", "b", core.QuestionAskedData{ID: "q2", Item: "b", Text: "run d without b?"}},
		replayEv{core.EvBatchStarted, "lib", "", core.BatchStartedData{Repo: "lib", Items: []string{"c", "y"}}},
		replayEv{core.EvMergeCandidate, "lib", "", core.MergeCandidateData{Repo: "lib", Commit: "m-cy", Items: []string{"c", "y"}}},
		replayEv{core.EvItemMerged, "lib", "c", core.ItemMergedData{Commit: "m-cy"}},
		replayEv{core.EvUnitPaused, "", "", core.UnitPausedData{Now: false}},
		replayEv{core.EvItemMerged, "lib", "y", core.ItemMergedData{Commit: "m-cy"}},
		replayEv{core.EvUnitResumed, "", "", nil},
		replayEv{core.EvQuestionAnswered, "", "", core.QuestionAnsweredData{ID: "q2", Answer: core.AnswerRunWithout, Channel: "tracker"}},
	)
	add(replayToMerged("app", "e", "m-e")...)
	add(replayToMerged("lib", "d", "m-d")...)
	add(
		replayEv{core.EvFinalCheckStarted, "", "", nil},
		replayEv{core.EvFinalCheckPassed, "", "", nil},
		replayEv{core.EvUnitComplete, "", "", nil},
	)
	return r
}

// replayWriteLog writes the recording to runDir/events.jsonl with a real
// eventlog.Log and returns the events as read back.
func replayWriteLog(t *testing.T, runDir string, rec []replayEv) []eventlog.Event {
	t.Helper()
	if err := os.MkdirAll(runDir, 0o755); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(runDir, core.EventsFile)
	l, err := eventlog.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range rec {
		if _, err := l.Append(e.typ, e.repo, e.item, e.data); err != nil {
			t.Fatal(err)
		}
	}
	if err := l.Close(); err != nil {
		t.Fatal(err)
	}
	events, err := eventlog.ReadAll(path)
	if err != nil {
		t.Fatal(err)
	}
	if len(events) != len(rec) {
		t.Fatalf("read %d events, wrote %d", len(events), len(rec))
	}
	return events
}

// replayLive applies events one by one, as the engine does, and returns the
// state after each prefix: live[i] is the state after events[:i].
func replayLive(t *testing.T, u *model.Unit, events []eventlog.Event) []*core.RunState {
	t.Helper()
	live := []*core.RunState{}
	for i := 0; i <= len(events); i++ {
		s := core.NewRun(replayRunID, u)
		for _, e := range events[:i] {
			if err := core.Apply(s, e); err != nil {
				t.Fatalf("live apply: %v", err)
			}
		}
		live = append(live, s)
	}
	return live
}

func replaySetup(t *testing.T) (string, *model.Unit, []eventlog.Event, []*core.RunState) {
	t.Helper()
	runDir := filepath.Join(t.TempDir(), "runs", replayRunID)
	u := replayUnit()
	events := replayWriteLog(t, runDir, replayRecording())
	return runDir, u, events, replayLive(t, u, events)
}

func replaySame(t *testing.T, what string, got, want *core.RunState) {
	t.Helper()
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("%s: state differs\n got: %+v\nwant: %+v", what, got, want)
	}
}

func TestReplayMatchesLiveApply(t *testing.T) {
	_, u, events, live := replaySetup(t)
	got, err := core.Replay(replayRunID, u, events)
	if err != nil {
		t.Fatal(err)
	}
	want := live[len(events)]
	replaySame(t, "replay", got, want)

	// The recording exercises the fields beyond the contract.
	if !got.Complete || got.FinalCheck != core.FinalCheckPassed || !got.Waived["b"] {
		t.Fatalf("recording did not reach the expected end: complete=%v final=%q waived=%v",
			got.Complete, got.FinalCheck, got.Waived)
	}
	if got.UnitState() != core.UnitComplete {
		t.Fatalf("unit state %s, want complete", got.UnitState())
	}
	if got.Items["b"].State != core.ItemDropped || got.Items["b"].Interrupted != 1 || got.Items["b"].Attempt != 2 {
		t.Fatalf("b = %+v", *got.Items["b"])
	}
}

func TestReplayRefusesImpossibleEvent(t *testing.T) {
	u := replayUnit()
	events := []eventlog.Event{{Seq: 1, Type: core.EvItemMerged, Item: "a", Data: []byte(`{"commit":"m"}`)}}
	if _, err := core.Replay(replayRunID, u, events); err == nil {
		t.Fatal("replay accepted item.merged on a ready item")
	}
}

// TestRestoreAtEverySnapshotPoint saves a snapshot after every prefix of the
// log and checks Restore gives the live state after the whole log, with the
// snapshot, without it and with it corrupted.
func TestRestoreAtEverySnapshotPoint(t *testing.T) {
	runDir, u, events, live := replaySetup(t)
	want := live[len(events)]
	snap := filepath.Join(runDir, core.SnapshotFile)

	got, err := core.Restore(runDir, u)
	if err != nil {
		t.Fatal(err)
	}
	replaySame(t, "no snapshot", got, want)

	for i := 0; i <= len(events); i++ {
		if err := core.SaveSnapshot(snap, live[i], int64(i)); err != nil {
			t.Fatal(err)
		}
		loaded, seq, err := core.LoadSnapshot(snap)
		if err != nil {
			t.Fatalf("load after %d events: %v", i, err)
		}
		if seq != int64(i) {
			t.Fatalf("loaded seq %d, want %d", seq, i)
		}
		if loaded.Unit != nil {
			t.Fatal("loaded snapshot has a unit")
		}
		loaded.Unit = u
		replaySame(t, "round trip", loaded, live[i])

		got, err := core.Restore(runDir, u)
		if err != nil {
			t.Fatalf("restore with snapshot at %d: %v", i, err)
		}
		replaySame(t, "snapshot at "+strconv.Itoa(i), got, want)
	}

	if err := os.Remove(snap); err != nil {
		t.Fatal(err)
	}
	got, err = core.Restore(runDir, u)
	if err != nil {
		t.Fatal(err)
	}
	replaySame(t, "deleted snapshot", got, want)
}

func TestRestoreIgnoresBadSnapshot(t *testing.T) {
	runDir, u, events, live := replaySetup(t)
	want := live[len(events)]
	snap := filepath.Join(runDir, core.SnapshotFile)
	mid := len(events) / 2

	// A good snapshot to start from, then each case damages it.
	save := func() []byte {
		t.Helper()
		if err := core.SaveSnapshot(snap, live[mid], int64(mid)); err != nil {
			t.Fatal(err)
		}
		b, err := os.ReadFile(snap)
		if err != nil {
			t.Fatal(err)
		}
		return b
	}
	good := save()

	otherUnit := replayUnit()
	otherUnit.Items["d"].DependsOn = []string{"c"}

	cases := []struct {
		name    string
		content func() []byte
		unit    *model.Unit // nil: u
		load    bool        // LoadSnapshot should still succeed
	}{
		{name: "garbage", content: func() []byte { return []byte("not json at all\x00\xff") }},
		{name: "empty", content: func() []byte { return nil }},
		{name: "cut in half", content: func() []byte { return good[:len(good)/2] }},
		{name: "newer version", content: func() []byte {
			return []byte(strings.Replace(string(good), `"version":1`, `"version":99`, 1))
		}},
		{name: "no state", content: func() []byte { return []byte(`{"version":1,"seq":3,"unit_hash":"x"}`) }},
		{name: "ahead of the log", load: true, content: func() []byte {
			return []byte(strings.Replace(string(good), `"seq":`+strconv.Itoa(mid), `"seq":999`, 1))
		}},
		{name: "another run", load: true, content: func() []byte {
			return []byte(strings.Replace(string(good), replayRunID, "other-run", 1))
		}},
		{name: "unit changed since", load: true, unit: otherUnit, content: func() []byte { return good }},
		{name: "state does not fit the events after it", load: true, content: func() []byte {
			// Claims the middle of the log but holds the end, so the next
			// event does not apply.
			if err := core.SaveSnapshot(snap, live[len(events)], int64(mid)); err != nil {
				t.Fatal(err)
			}
			b, _ := os.ReadFile(snap)
			return b
		}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			content := tc.content()
			if tc.unit == nil && string(content) == string(good) {
				t.Fatal("case left the snapshot unchanged")
			}
			if err := os.WriteFile(snap, content, 0o644); err != nil {
				t.Fatal(err)
			}
			_, _, err := core.LoadSnapshot(snap)
			if tc.load != (err == nil) {
				t.Fatalf("LoadSnapshot error = %v, want success %v", err, tc.load)
			}
			unit, wantState := u, want
			if tc.unit != nil {
				unit = tc.unit
				full, err := core.Replay(replayRunID, unit, events)
				if err != nil {
					t.Fatal(err)
				}
				wantState = full
			}
			got, err := core.Restore(runDir, unit)
			if err != nil {
				t.Fatalf("restore: %v", err)
			}
			replaySame(t, tc.name, got, wantState)
		})
	}
}

func TestRestoreDropsTornLastLine(t *testing.T) {
	runDir, u, events, live := replaySetup(t)
	path := filepath.Join(runDir, core.EventsFile)
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.WriteString(`{"seq":999,"t":"2026-12-31T00:00:00Z","v":1,"ty`); err != nil {
		t.Fatal(err)
	}
	f.Close()
	got, err := core.Restore(runDir, u)
	if err != nil {
		t.Fatal(err)
	}
	replaySame(t, "torn line", got, live[len(events)])
}

func TestRestoreWithoutLog(t *testing.T) {
	_, err := core.Restore(filepath.Join(t.TempDir(), replayRunID), replayUnit())
	if !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("err = %v, want not exist", err)
	}
}

func TestSaveSnapshotIsAtomic(t *testing.T) {
	dir := t.TempDir()
	snap := filepath.Join(dir, core.SnapshotFile)
	u := replayUnit()
	s := core.NewRun(replayRunID, u)
	for i := 0; i < 3; i++ {
		if err := core.SaveSnapshot(snap, s, int64(i)); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != core.SnapshotFile {
		var names []string
		for _, e := range entries {
			names = append(names, e.Name())
		}
		t.Fatalf("directory holds %v, want only %s", names, core.SnapshotFile)
	}
	if s.Unit != u {
		t.Fatal("SaveSnapshot changed the state's unit")
	}
	if err := core.SaveSnapshot(filepath.Join(dir, "missing", "snapshot.json"), s, 0); err == nil {
		t.Fatal("save into a missing directory succeeded")
	}
}
