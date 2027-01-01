package core

import (
	"encoding/json"
	"reflect"
	"testing"

	"github.com/gxmas/conflux/internal/eventlog"
	"github.com/gxmas/conflux/internal/model"
)

// testUnit: in repo "lib", a; b and c depend on a; d depends on b and c.
// In repo "app", e depends on a (cross-repo). x is done outside the unit,
// y depends only on x.
func testUnit() *model.Unit {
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

func ev(typ, item string, data any) eventlog.Event {
	e := eventlog.Event{Type: typ, Item: item}
	if data != nil {
		b, err := json.Marshal(data)
		if err != nil {
			panic(err)
		}
		e.Data = b
	}
	return e
}

func started(item string, attempt int) eventlog.Event {
	return ev(EvItemStarted, item, ItemStartedData{Attempt: attempt, Worktree: "/wt/" + item, Branch: "item/" + item, BaseCommit: "base"})
}
func finished(item string) eventlog.Event {
	return ev(EvItemFinished, item, ItemFinishedData{Commit: "c-" + item})
}
func queued(item string) eventlog.Event { return ev(EvItemQueued, item, nil) }
func batch(repo string, items ...string) eventlog.Event {
	return ev(EvBatchStarted, "", BatchStartedData{Repo: repo, Items: items})
}
func merged(item string) eventlog.Event {
	return ev(EvItemMerged, item, ItemMergedData{Commit: "m-" + item})
}
func asked(id, item string) eventlog.Event {
	return ev(EvQuestionAsked, "", QuestionAskedData{ID: id, Item: item, Text: "?"})
}
func answered(id, answer string) eventlog.Event {
	return ev(EvQuestionAnswered, "", QuestionAnsweredData{ID: id, Answer: answer, Channel: "cli"})
}

// toQueued runs item through running and verifying to queued.
func toQueued(item string) []eventlog.Event {
	return []eventlog.Event{started(item, 1), finished(item), ev(EvVerifyStarted, item, nil), ev(EvVerifyPassed, item, nil), queued(item)}
}

func toMerged(repo, item string) []eventlog.Event {
	return append(toQueued(item), batch(repo, item), merged(item))
}

func seq(parts ...[]eventlog.Event) []eventlog.Event {
	var out []eventlog.Event
	for _, p := range parts {
		out = append(out, p...)
	}
	return out
}

func one(e ...eventlog.Event) []eventlog.Event { return e }

func run(t *testing.T, events []eventlog.Event) *RunState {
	t.Helper()
	s := NewRun("r1", testUnit())
	for i, e := range events {
		e.Seq = int64(i + 1)
		if err := Apply(s, e); err != nil {
			t.Fatalf("prelude: %v", err)
		}
	}
	return s
}

func states(s *RunState) map[string]ItemState {
	m := map[string]ItemState{}
	for id, st := range s.Items {
		m[id] = st.State
	}
	return m
}

func TestNewRun(t *testing.T) {
	s := NewRun("r1", testUnit())
	want := map[string]ItemState{
		"a": ItemReady, "b": ItemBlocked, "c": ItemBlocked, "d": ItemBlocked,
		"e": ItemBlocked, "x": ItemDone, "y": ItemReady,
	}
	if got := states(s); !reflect.DeepEqual(got, want) {
		t.Fatalf("states = %v, want %v", got, want)
	}
	if s.RunID != "r1" || s.UnitState() != UnitInProgress {
		t.Fatalf("run %q unit %s", s.RunID, s.UnitState())
	}
}

func TestTransitions(t *testing.T) {
	tests := []struct {
		name    string
		prelude []eventlog.Event
		event   eventlog.Event
		want    map[string]ItemState // only the listed items are checked
		check   func(t *testing.T, s *RunState)
	}{
		{
			name:  "run.started changes nothing",
			event: ev(EvRunStarted, "", RunStartedData{Unit: "t", SpecHashes: map[string]string{"a": "h"}}),
			want:  map[string]ItemState{"a": ItemReady, "b": ItemBlocked},
		},
		{
			name:  "ready to running",
			event: started("a", 1),
			want:  map[string]ItemState{"a": ItemRunning},
			check: func(t *testing.T, s *RunState) {
				st := s.Items["a"]
				if st.Attempt != 1 || st.Worktree != "/wt/a" || st.Branch != "item/a" || st.BaseCommit != "base" {
					t.Errorf("status = %+v", st)
				}
			},
		},
		{
			name:    "running restarted with the same attempt counts an interruption",
			prelude: one(started("a", 1)),
			event:   started("a", 1),
			want:    map[string]ItemState{"a": ItemRunning},
			check: func(t *testing.T, s *RunState) {
				if st := s.Items["a"]; st.Attempt != 1 || st.Interrupted != 1 {
					t.Errorf("attempt %d interrupted %d", st.Attempt, st.Interrupted)
				}
			},
		},
		{
			name:    "running to verifying",
			prelude: one(started("a", 1)),
			event:   finished("a"),
			want:    map[string]ItemState{"a": ItemVerifying},
			check: func(t *testing.T, s *RunState) {
				if s.Items["a"].Commit != "c-a" {
					t.Errorf("commit %q", s.Items["a"].Commit)
				}
			},
		},
		{
			name:    "running to waiting on an agent question",
			prelude: one(started("a", 1)),
			event:   ev(EvItemAsked, "a", ItemAskedData{QuestionID: "Q-1"}),
			want:    map[string]ItemState{"a": ItemWaiting},
			check: func(t *testing.T, s *RunState) {
				if st := s.Items["a"]; st.ReturnTo != ItemRunning || st.QuestionID != "Q-1" {
					t.Errorf("status = %+v", st)
				}
			},
		},
		{
			name:    "running to waiting on an engine question (time budget)",
			prelude: one(started("a", 1)),
			event:   asked("Q-1", "a"),
			want:    map[string]ItemState{"a": ItemWaiting},
			check: func(t *testing.T, s *RunState) {
				if st := s.Items["a"]; st.ReturnTo != ItemRunning || st.QuestionID != "Q-1" {
					t.Errorf("status = %+v", st)
				}
			},
		},
		{
			name:    "agent failure stays running with the slot kept",
			prelude: one(started("a", 1)),
			event:   ev(EvItemFailed, "a", ItemFailedData{Reason: "exit"}),
			want:    map[string]ItemState{"a": ItemRunning},
			check: func(t *testing.T, s *RunState) {
				if st := s.Items["a"]; st.Attempt != 1 {
					t.Errorf("attempt %d, want 1 until the next item.started", st.Attempt)
				}
			},
		},
		{
			name:    "verify.started and verify.passed stay verifying",
			prelude: one(started("a", 1), finished("a"), ev(EvVerifyStarted, "a", nil)),
			event:   ev(EvVerifyPassed, "a", nil),
			want:    map[string]ItemState{"a": ItemVerifying},
		},
		{
			name:    "check events stay verifying",
			prelude: one(started("a", 1), finished("a"), ev(EvCheckStarted, "a", CheckStartedData{Kind: CheckTest, Command: "go test"})),
			event:   ev(EvCheckFailed, "a", CheckResultData{Kind: CheckTest, Log: "/log"}),
			want:    map[string]ItemState{"a": ItemVerifying},
		},
		{
			name:    "check events on a merging item",
			prelude: seq(toQueued("a"), one(batch("lib", "a"), ev(EvCheckStarted, "a", CheckStartedData{Kind: CheckMergeTest, Command: "go test"}))),
			event:   ev(EvCheckPassed, "a", CheckResultData{Kind: CheckMergeTest, Log: "/log"}),
			want:    map[string]ItemState{"a": ItemMerging},
		},
		{
			name:    "owned.stripped on a merging item",
			prelude: seq(toQueued("a"), one(batch("lib", "a"))),
			event:   ev(EvOwnedStripped, "a", OwnedStrippedData{Repo: "lib", Files: []string{"CHANGELOG.md"}}),
			want:    map[string]ItemState{"a": ItemMerging},
		},
		{
			name:    "overlap.ignored on a merging item",
			prelude: seq(toQueued("a"), one(batch("lib", "a"))),
			event:   ev(EvOverlapIgnored, "a", OverlapIgnoredData{Items: []string{"zz"}}),
			want:    map[string]ItemState{"a": ItemMerging},
		},
		{
			name:    "verifying to queued",
			prelude: one(started("a", 1), finished("a")),
			event:   queued("a"),
			want:    map[string]ItemState{"a": ItemQueued},
			check: func(t *testing.T, s *RunState) {
				if got := s.Queue["lib"]; !reflect.DeepEqual(got, []string{"a"}) {
					t.Errorf("queue = %v", got)
				}
			},
		},
		{
			name:    "checks failed with attempts left: verifying back to running",
			prelude: one(started("a", 1), finished("a")),
			event:   ev(EvItemFailed, "a", ItemFailedData{Reason: "checks", Output: "log"}),
			want:    map[string]ItemState{"a": ItemRunning},
		},
		{
			name:    "verifier failure: verifying back to running",
			prelude: one(started("a", 1), finished("a")),
			event:   ev(EvVerifyFailed, "a", VerifyFailedData{Findings: "missing"}),
			want:    map[string]ItemState{"a": ItemRunning},
		},
		{
			name:    "fresh agent after a verifier failure: attempt+1 from running, not interrupted",
			prelude: one(started("a", 1), finished("a"), ev(EvVerifyFailed, "a", nil)),
			event:   started("a", 2),
			want:    map[string]ItemState{"a": ItemRunning},
			check: func(t *testing.T, s *RunState) {
				if st := s.Items["a"]; st.Attempt != 2 || st.Interrupted != 0 || st.Commit != "" {
					t.Errorf("status = %+v", st)
				}
			},
		},
		{
			name:    "fresh agent after a failed check: attempt+1 from running",
			prelude: one(started("a", 1), finished("a"), ev(EvItemFailed, "a", ItemFailedData{Reason: "checks"})),
			event:   started("a", 2),
			want:    map[string]ItemState{"a": ItemRunning},
			check: func(t *testing.T, s *RunState) {
				if st := s.Items["a"]; st.Attempt != 2 || st.Interrupted != 0 {
					t.Errorf("status = %+v", st)
				}
			},
		},
		{
			name:    "rework while verifying stays running",
			prelude: one(started("a", 1), finished("a")),
			event:   ev(EvItemRework, "a", ItemReworkData{Notes: "n"}),
			want:    map[string]ItemState{"a": ItemRunning},
		},
		{
			name:    "failure of a queued item goes to ready and leaves the queue",
			prelude: toQueued("a"),
			event:   ev(EvItemFailed, "a", ItemFailedData{Reason: "early merge"}),
			want:    map[string]ItemState{"a": ItemReady},
			check: func(t *testing.T, s *RunState) {
				if len(s.Queue["lib"]) != 0 {
					t.Errorf("queue %v", s.Queue)
				}
			},
		},
		{
			name:    "attempts used up: verifying to waiting",
			prelude: one(started("a", 1), finished("a")),
			event:   asked("Q-1", "a"),
			want:    map[string]ItemState{"a": ItemWaiting},
			check: func(t *testing.T, s *RunState) {
				if s.Items["a"].ReturnTo != ItemVerifying {
					t.Errorf("return to %s", s.Items["a"].ReturnTo)
				}
			},
		},
		{
			name:    "queued to merging",
			prelude: toQueued("a"),
			event:   batch("lib", "a"),
			want:    map[string]ItemState{"a": ItemMerging},
			check: func(t *testing.T, s *RunState) {
				if len(s.Queue["lib"]) != 0 || !reflect.DeepEqual(s.Merging["lib"], []string{"a"}) {
					t.Errorf("queue %v merging %v", s.Queue, s.Merging)
				}
			},
		},
		{
			name:    "merge.candidate keeps merging",
			prelude: append(toQueued("a"), batch("lib", "a")),
			event:   ev(EvMergeCandidate, "", MergeCandidateData{Repo: "lib", Commit: "m", Items: []string{"a"}}),
			want:    map[string]ItemState{"a": ItemMerging},
		},
		{
			name:    "bisect.step keeps merging",
			prelude: append(toQueued("a"), batch("lib", "a")),
			event:   ev(EvBisectStep, "", BisectStepData{Repo: "lib", Good: "t", Bad: "m", Testing: "m"}),
			want:    map[string]ItemState{"a": ItemMerging},
		},
		{
			name:    "merging to merged makes dependents ready",
			prelude: append(toQueued("a"), batch("lib", "a")),
			event:   merged("a"),
			want:    map[string]ItemState{"a": ItemMerged, "b": ItemReady, "c": ItemReady, "e": ItemReady, "d": ItemBlocked},
			check: func(t *testing.T, s *RunState) {
				if s.Items["a"].Commit != "m-a" || len(s.Merging) != 0 {
					t.Errorf("commit %q merging %v", s.Items["a"].Commit, s.Merging)
				}
			},
		},
		{
			name:    "blocked to ready only when every dependency is merged or done",
			prelude: seq(toMerged("lib", "a"), toMerged("lib", "b")),
			event:   started("c", 1),
			want:    map[string]ItemState{"d": ItemBlocked},
		},
		{
			name:    "last dependency merged unblocks",
			prelude: seq(toMerged("lib", "a"), toMerged("lib", "b"), toQueued("c"), one(batch("lib", "c"))),
			event:   merged("c"),
			want:    map[string]ItemState{"d": ItemReady},
		},
		{
			name:    "merge failure goes back through ready",
			prelude: append(toQueued("a"), batch("lib", "a")),
			event:   ev(EvItemFailed, "a", ItemFailedData{Reason: "conflict"}),
			want:    map[string]ItemState{"a": ItemReady},
			check: func(t *testing.T, s *RunState) {
				if len(s.Merging) != 0 {
					t.Errorf("merging %v", s.Merging)
				}
			},
		},
		{
			name:    "rework from the integrator goes back through ready",
			prelude: append(toQueued("a"), batch("lib", "a")),
			event:   ev(EvItemRework, "a", ItemReworkData{Notes: "n"}),
			want:    map[string]ItemState{"a": ItemReady},
		},
		{
			name: "merging to queued keeps batch order at the front",
			prelude: seq(toMerged("lib", "a"), toQueued("b"), toQueued("c"),
				one(batch("lib", "b", "c")), toQueued("y")),
			event: queued("b"),
			want:  map[string]ItemState{"b": ItemQueued, "c": ItemMerging},
			check: func(t *testing.T, s *RunState) {
				if err := Apply(s, queued("c")); err != nil {
					t.Fatal(err)
				}
				if got := s.Queue["lib"]; !reflect.DeepEqual(got, []string{"b", "c", "y"}) {
					t.Errorf("queue = %v", got)
				}
				if len(s.Merging) != 0 {
					t.Errorf("merging %v", s.Merging)
				}
			},
		},
		{
			name:    "merging to waiting leaves the batch, answer returns it to the queue front",
			prelude: seq(toQueued("a"), one(batch("lib", "a"))),
			event:   asked("Q-1", "a"),
			want:    map[string]ItemState{"a": ItemWaiting},
			check: func(t *testing.T, s *RunState) {
				if len(s.Merging) != 0 {
					t.Errorf("merging %v", s.Merging)
				}
				if err := Apply(s, answered("Q-1", "keep both")); err != nil {
					t.Fatal(err)
				}
				if s.Items["a"].State != ItemQueued || !reflect.DeepEqual(s.Queue["lib"], []string{"a"}) {
					t.Errorf("state %s queue %v", s.Items["a"].State, s.Queue)
				}
			},
		},
		{
			name:    "answer retry sends a waiting item to ready",
			prelude: one(started("a", 1), finished("a"), asked("Q-1", "a")),
			event:   answered("Q-1", AnswerRetry),
			want:    map[string]ItemState{"a": ItemReady},
			check: func(t *testing.T, s *RunState) {
				st, q := s.Items["a"], s.Questions["Q-1"]
				if st.QuestionID != "" || st.ReturnTo != "" || !q.Answered || q.Answer != AnswerRetry || q.Channel != "cli" {
					t.Errorf("status %+v question %+v", st, q)
				}
			},
		},
		{
			name:    "answer returns to the remembered state",
			prelude: one(started("a", 1), finished("a"), asked("Q-1", "a")),
			event:   answered("Q-1", "go on"),
			want:    map[string]ItemState{"a": ItemVerifying},
		},
		{
			name:    "answer to an agent question: remembered running goes to ready for a slot",
			prelude: one(started("a", 1), ev(EvItemAsked, "a", ItemAskedData{QuestionID: "Q-1"}), asked("Q-1", "a")),
			event:   answered("Q-1", "use B"),
			want:    map[string]ItemState{"a": ItemReady},
			check: func(t *testing.T, s *RunState) {
				if err := Apply(s, started("a", 1)); err != nil {
					t.Fatalf("resume same attempt: %v", err)
				}
				if st := s.Items["a"]; st.Attempt != 1 || st.Interrupted != 0 {
					t.Errorf("status = %+v", st)
				}
			},
		},
		{
			name:    "answer drop drops the item",
			prelude: one(started("a", 1), asked("Q-1", "a")),
			event:   answered("Q-1", AnswerDrop),
			want:    map[string]ItemState{"a": ItemDropped, "b": ItemBlocked},
		},
		{
			name:  "item.dropped from blocked",
			event: ev(EvItemDropped, "d", nil),
			want:  map[string]ItemState{"d": ItemDropped},
		},
		{
			name:    "item.dropped of a queued item leaves the queue",
			prelude: toQueued("a"),
			event:   ev(EvItemDropped, "a", nil),
			want:    map[string]ItemState{"a": ItemDropped},
			check: func(t *testing.T, s *RunState) {
				if len(s.Queue["lib"]) != 0 {
					t.Errorf("queue %v", s.Queue)
				}
			},
		},
		{
			name:    "dropped: dependents question, answer drop drops them all",
			prelude: one(ev(EvItemDropped, "a", nil), asked("Q-1", "a")),
			event:   answered("Q-1", AnswerDrop),
			want:    map[string]ItemState{"a": ItemDropped, "b": ItemDropped, "c": ItemDropped, "d": ItemDropped, "e": ItemDropped, "y": ItemReady},
		},
		{
			name:    "dropped: dependents question, run without it",
			prelude: one(ev(EvItemDropped, "a", nil), asked("Q-1", "a")),
			event:   answered("Q-1", AnswerRunWithout),
			want:    map[string]ItemState{"a": ItemDropped, "b": ItemReady, "c": ItemReady, "e": ItemReady, "d": ItemBlocked},
			check: func(t *testing.T, s *RunState) {
				if !s.Waived["a"] || !s.Questions["Q-1"].Dependents {
					t.Errorf("waived %v", s.Waived)
				}
			},
		},
		{
			name:  "unit question has no item",
			event: asked("Q-1", ""),
			want:  map[string]ItemState{"a": ItemReady},
		},
		{
			name:  "pause now",
			event: ev(EvUnitPaused, "", UnitPausedData{Now: true}),
			check: func(t *testing.T, s *RunState) {
				if !s.Paused || !s.PausedNow {
					t.Errorf("paused %v now %v", s.Paused, s.PausedNow)
				}
			},
		},
		{
			name:    "resume",
			prelude: one(ev(EvUnitPaused, "", UnitPausedData{Now: true})),
			event:   ev(EvUnitResumed, "", nil),
			check: func(t *testing.T, s *RunState) {
				if s.Paused || s.PausedNow {
					t.Errorf("paused %v now %v", s.Paused, s.PausedNow)
				}
			},
		},
		{
			name:    "pause now then resume restarts a running item as interrupted",
			prelude: one(started("a", 1), ev(EvUnitPaused, "", UnitPausedData{Now: true}), ev(EvUnitResumed, "", nil)),
			event:   started("a", 1),
			check: func(t *testing.T, s *RunState) {
				if s.Items["a"].Interrupted != 1 {
					t.Errorf("interrupted %d", s.Items["a"].Interrupted)
				}
			},
		},
		{
			name:  "unknown event types are ignored",
			event: ev("future.event", "a", map[string]string{"kind": "x"}),
			want:  map[string]ItemState{"a": ItemReady},
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := run(t, tt.prelude)
			if err := Apply(s, tt.event); err != nil {
				t.Fatalf("Apply: %v", err)
			}
			got := states(s)
			for id, want := range tt.want {
				if got[id] != want {
					t.Errorf("item %s = %s, want %s", id, got[id], want)
				}
			}
			if tt.check != nil {
				tt.check(t, s)
			}
		})
	}
}

func TestBatchWithFailingMiddleItem(t *testing.T) {
	s := run(t, seq(toMerged("lib", "a"), toQueued("b"), toQueued("c"), toQueued("y"),
		one(batch("lib", "b", "c", "y"), merged("b"), ev(EvItemFailed, "c", nil), queued("y"))))
	want := map[string]ItemState{"b": ItemMerged, "c": ItemReady, "y": ItemQueued}
	for id, w := range want {
		if s.Items[id].State != w {
			t.Errorf("item %s = %s, want %s", id, s.Items[id].State, w)
		}
	}
	if !reflect.DeepEqual(s.Queue["lib"], []string{"y"}) || len(s.Merging) != 0 {
		t.Errorf("queue %v merging %v", s.Queue, s.Merging)
	}
}

func TestImpossibleTransitions(t *testing.T) {
	tests := []struct {
		name    string
		prelude []eventlog.Event
		event   eventlog.Event
	}{
		{"item.merged on a running item", one(started("a", 1)), merged("a")},
		{"item.started on a blocked item", nil, started("b", 1)},
		{"item.started on a merged item", toMerged("lib", "a"), started("a", 2)},
		{"item.started with attempt 0", nil, started("a", 0)},
		{"item.started going back an attempt", one(started("a", 1), ev(EvItemFailed, "a", nil), started("a", 2), ev(EvItemFailed, "a", nil)), started("a", 1)},
		{"item.started on running skipping an attempt", one(started("a", 1)), started("a", 3)},
		{"item.started on verifying", one(started("a", 1), finished("a")), started("a", 2)},
		{"item.started while paused", one(ev(EvUnitPaused, "", nil)), started("a", 1)},
		{"item.finished on a ready item", nil, finished("a")},
		{"item.failed on a ready item", nil, ev(EvItemFailed, "a", nil)},
		{"item.rework on a merged item", toMerged("lib", "a"), ev(EvItemRework, "a", nil)},
		{"item.asked on a verifying item", one(started("a", 1), finished("a")), ev(EvItemAsked, "a", ItemAskedData{QuestionID: "Q-1"})},
		{"item.asked without question id", one(started("a", 1)), ev(EvItemAsked, "a", nil)},
		{"check.started on a running item", one(started("a", 1)), ev(EvCheckStarted, "a", CheckStartedData{Kind: CheckTest})},
		{"check.passed on a queued item", toQueued("a"), ev(EvCheckPassed, "a", CheckResultData{Kind: CheckTest})},
		{"owned.stripped on a queued item", toQueued("a"), ev(EvOwnedStripped, "a", OwnedStrippedData{Repo: "lib"})},
		{"overlap.ignored on a queued item", toQueued("a"), ev(EvOverlapIgnored, "a", OverlapIgnoredData{Items: []string{"zz"}})},
		{"verify.passed on a running item", one(started("a", 1)), ev(EvVerifyPassed, "a", nil)},
		{"verify.failed on a queued item", toQueued("a"), ev(EvVerifyFailed, "a", nil)},
		{"item.queued on a running item", one(started("a", 1)), queued("a")},
		{"batch.started with an item not queued", one(started("a", 1)), batch("lib", "a")},
		{"batch.started for the wrong repo", toQueued("a"), batch("app", "a")},
		{"batch.started while a batch runs", seq(toQueued("a"), one(batch("lib", "a")), toQueued("y")), batch("lib", "y")},
		{"batch.started empty", nil, batch("lib")},
		{"merge.candidate for an item not merging", toQueued("a"), ev(EvMergeCandidate, "", MergeCandidateData{Repo: "lib", Items: []string{"a"}})},
		{"bisect.step with no batch merging", toQueued("a"), ev(EvBisectStep, "", BisectStepData{Repo: "lib"})},
		{"item.merged on a queued item", toQueued("a"), merged("a")},
		{"event for an unknown item", nil, started("zz", 1)},
		{"item event without an item", nil, finished("")},
		{"question asked twice", one(asked("Q-1", "")), asked("Q-1", "")},
		{"question about a merged item", toMerged("lib", "a"), asked("Q-1", "a")},
		{"second question for a waiting item", one(asked("Q-1", "a")), asked("Q-2", "a")},
		{"answer to an unknown question", nil, answered("Q-9", "x")},
		{"second answer", one(asked("Q-1", ""), answered("Q-1", "a")), answered("Q-1", "b")},
		{"bad answer to a dependents question", one(ev(EvItemDropped, "a", nil), asked("Q-1", "a")), answered("Q-1", "maybe")},
		{"item.dropped on a done item", nil, ev(EvItemDropped, "x", nil)},
		{"item.dropped on a merged item", toMerged("lib", "a"), ev(EvItemDropped, "a", nil)},
		{"unit.resumed when not paused", nil, ev(EvUnitResumed, "", nil)},
		{"unit.cancelled twice", one(ev(EvUnitCancelled, "", nil)), ev(EvUnitCancelled, "", nil)},
		{"unit.paused after cancel", one(ev(EvUnitCancelled, "", nil)), ev(EvUnitPaused, "", nil)},
		{"final_check.started with unfinished items", nil, ev(EvFinalCheckStarted, "", nil)},
		{"final_check.passed without start", allFinished(), ev(EvFinalCheckPassed, "", nil)},
		{"unit.complete with unfinished items", nil, ev(EvUnitComplete, "", nil)},
		{"unit.complete after a failed final check", append(allFinished(), ev(EvFinalCheckStarted, "", nil), ev(EvFinalCheckFailed, "", FinalCheckFailedData{Repo: "r", Log: "log"})), ev(EvUnitComplete, "", nil)},
		{"negative cost", nil, ev(EvCostSpent, "a", CostSpentData{CostUSD: -1})},
		{"budget.exceeded of an unknown kind", one(started("a", 1)), ev(EvBudgetExceeded, "a", BudgetExceededData{Kind: "tokens"})},
		{"budget.exceeded on a merged item", toMerged("lib", "a"), ev(EvBudgetExceeded, "a", BudgetExceededData{Kind: BudgetAttempts})},
		{"budget question without an item", nil, ev(EvQuestionAsked, "", QuestionAskedData{ID: "Q-1", Text: "?", Budget: BudgetCost})},
		{"bad answer to a budget question", one(started("a", 1), budgetAsked("Q-1", "a", BudgetTime)), answered("Q-1", "later")},
		{"bad data", one(started("a", 1)), eventlog.Event{Type: EvItemFinished, Item: "a", Data: json.RawMessage(`[1]`)}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := run(t, tt.prelude)
			before := snapshot(t, s)
			if err := Apply(s, tt.event); err == nil {
				t.Fatalf("Apply succeeded, want an error")
			}
			if after := snapshot(t, s); after != before {
				t.Errorf("state changed on error:\nbefore %s\nafter  %s", before, after)
			}
		})
	}
}

func snapshot(t *testing.T, s *RunState) string {
	t.Helper()
	b, err := json.Marshal(s)
	if err != nil {
		t.Fatal(err)
	}
	return string(b)
}

// allFinished merges a, b, c, e and drops d; x is done and y merged.
func allFinished() []eventlog.Event {
	return seq(toMerged("lib", "a"), toMerged("lib", "b"), toMerged("lib", "c"),
		toMerged("app", "e"), toMerged("lib", "y"), one(ev(EvItemDropped, "d", nil)))
}

func TestUnitStates(t *testing.T) {
	tests := []struct {
		name   string
		events []eventlog.Event
		want   UnitState
	}{
		{"new run has ready items", nil, UnitInProgress},
		{"running", one(started("a", 1)), UnitInProgress},
		{"verifying", one(started("a", 1), finished("a")), UnitInProgress},
		{"queued", toQueued("a"), UnitInProgress},
		{"merging", seq(toQueued("a"), one(batch("lib", "a"))), UnitInProgress},
		{
			"waiting: every unfinished item waits or depends on one that does",
			seq(toMerged("lib", "y"), one(started("a", 1), asked("Q-1", "a"))),
			UnitWaiting,
		},
		{
			"waiting: dependents of a dropped item are asked about",
			seq(toMerged("lib", "y"), one(ev(EvItemDropped, "a", nil), asked("Q-1", "a"))),
			UnitWaiting,
		},
		{
			"stuck: dropped dependency and no question",
			seq(toMerged("lib", "y"), one(ev(EvItemDropped, "a", nil))),
			UnitStuck,
		},
		{
			"stuck: one item waits but another is blocked for nothing",
			seq(toMerged("lib", "a"), toMerged("lib", "c"), toMerged("app", "e"),
				one(ev(EvItemDropped, "b", nil), started("y", 1), asked("Q-1", "y"))),
			UnitStuck,
		},
		{
			"stuck turned into a unit question is waiting",
			seq(toMerged("lib", "y"), one(ev(EvItemDropped, "a", nil), asked("Q-1", ""))),
			UnitWaiting,
		},
		{"final check: every item merged, done or dropped", allFinished(), UnitFinalCheck},
		{"final check running", append(allFinished(), ev(EvFinalCheckStarted, "", nil)), UnitFinalCheck},
		{
			"final check failed becomes a question: waiting",
			append(allFinished(), ev(EvFinalCheckStarted, "", nil), ev(EvFinalCheckFailed, "", FinalCheckFailedData{Repo: "r", Log: "log"}), asked("Q-1", "")),
			UnitWaiting,
		},
		{
			"complete",
			append(allFinished(), ev(EvFinalCheckStarted, "", nil), ev(EvFinalCheckPassed, "", nil), ev(EvUnitComplete, "", nil)),
			UnitComplete,
		},
		{"paused", one(started("a", 1), ev(EvUnitPaused, "", UnitPausedData{})), UnitPaused},
		{"cancelled", one(started("a", 1), ev(EvUnitPaused, "", nil), ev(EvUnitCancelled, "", nil)), UnitCancelled},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := run(t, tt.events).UnitState(); got != tt.want {
				t.Errorf("UnitState() = %s, want %s", got, tt.want)
			}
		})
	}
}

func TestApplyIsDeterministic(t *testing.T) {
	events := seq(toMerged("lib", "a"), toQueued("b"), toQueued("c"),
		one(batch("lib", "b", "c"), merged("b"), ev(EvItemFailed, "c", nil)), toMerged("app", "e"))
	a, b := snapshot(t, run(t, events)), snapshot(t, run(t, events))
	if a != b {
		t.Fatalf("two replays differ:\n%s\n%s", a, b)
	}
}

// TestCheckAnswerMatchesApply: CheckAnswer refuses exactly the answers
// Apply refuses.
func TestCheckAnswerMatchesApply(t *testing.T) {
	dependents := one(ev(EvItemDropped, "a", nil), asked("Q-1", "a"))
	tests := []struct {
		name    string
		prelude []eventlog.Event
		answer  QuestionAnsweredData
		ok      bool
	}{
		{"open question", one(asked("Q-1", "")), QuestionAnsweredData{ID: "Q-1", Answer: "go"}, true},
		{"unknown question", nil, QuestionAnsweredData{ID: "Q-9", Answer: "go"}, false},
		{"second answer", one(asked("Q-1", ""), answered("Q-1", "a")), QuestionAnsweredData{ID: "Q-1", Answer: "b"}, false},
		{"dependents: drop", dependents, QuestionAnsweredData{ID: "Q-1", Answer: AnswerDrop}, true},
		{"dependents: run without", dependents, QuestionAnsweredData{ID: "Q-1", Answer: AnswerRunWithout}, true},
		{"dependents: other answer", dependents, QuestionAnsweredData{ID: "Q-1", Answer: "maybe"}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := run(t, tt.prelude)
			if err := s.CheckAnswer(tt.answer); (err == nil) != tt.ok {
				t.Fatalf("CheckAnswer = %v, want ok %v", err, tt.ok)
			}
			if err := Apply(s, ev(EvQuestionAnswered, "", tt.answer)); (err == nil) != tt.ok {
				t.Fatalf("Apply = %v, want ok %v", err, tt.ok)
			}
		})
	}
}

// TestFailedMergeTest: item.failed from a merge test, while merging,
// keeps the commit and log; any later item.failed clears them.
func TestFailedMergeTest(t *testing.T) {
	mergeFailed := ev(EvItemFailed, "a", ItemFailedData{Reason: "merge_test failed", Output: "/log", Check: CheckMergeTest})
	cases := []struct {
		name   string
		events []eventlog.Event
		want   FailedMergeTest
	}{
		{"merge test failure", seq(toQueued("a"), one(batch("lib", "a"), mergeFailed)), FailedMergeTest{Commit: "c-a", Log: "/log"}},
		{"build failure on the candidate", seq(toQueued("a"), one(batch("lib", "a"),
			ev(EvItemFailed, "a", ItemFailedData{Reason: "build failed", Output: "/log", Check: CheckBuild}))), FailedMergeTest{}},
		{"merge_test kind while verifying", one(started("a", 1), finished("a"),
			ev(EvItemFailed, "a", ItemFailedData{Reason: "test failed", Output: "/log", Check: CheckMergeTest})), FailedMergeTest{}},
		{"later failure clears it", seq(toQueued("a"), one(batch("lib", "a"), mergeFailed, started("a", 2), finished("a"),
			ev(EvItemFailed, "a", ItemFailedData{Reason: "test failed", Check: CheckTest}))), FailedMergeTest{}},
		{"next attempt keeps it", seq(toQueued("a"), one(batch("lib", "a"), mergeFailed, started("a", 2), finished("a"))), FailedMergeTest{Commit: "c-a", Log: "/log"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := run(t, c.events).Items["a"].FailedMergeTest; got != c.want {
				t.Errorf("FailedMergeTest %+v, want %+v", got, c.want)
			}
		})
	}
}
