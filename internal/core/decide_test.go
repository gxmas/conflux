package core_test

import (
	"encoding/json"
	"fmt"
	"reflect"
	"slices"
	"testing"

	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/eventlog"
	"github.com/gxmas/conflux/internal/model"
)

// decideFatal is the part of testing.T and rapid.T the helpers need.
type decideFatal interface {
	Fatalf(format string, args ...any)
}

func decideEvent(typ, item string, data any) eventlog.Event {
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

func decideApply(t decideFatal, s *core.RunState, evs ...eventlog.Event) {
	for _, e := range evs {
		if err := core.Apply(s, e); err != nil {
			t.Fatalf("run %s: %v", s.RunID, err)
		}
	}
}

func decideItem(id, repo string, deps ...string) *model.Item {
	return &model.Item{ID: id, Repo: repo, DependsOn: deps}
}

func decideUnit(items ...*model.Item) *model.Unit {
	u := &model.Unit{Name: "u", Status: "ready", Items: map[string]*model.Item{}, Repos: map[string]model.RepoRef{}}
	for _, it := range items {
		u.Items[it.ID] = it
		u.Repos[it.Repo] = model.RepoRef{Name: it.Repo, Path: "/" + it.Repo}
	}
	return u
}

func decideRunning(runs ...*core.RunState) int {
	n := 0
	for _, s := range runs {
		for _, st := range s.Items {
			if st.State == core.ItemRunning {
				n++
			}
		}
	}
	return n
}

// decideExec applies the events of one command.
func decideExec(t decideFatal, runs map[string]*core.RunState, c core.Command) {
	switch c := c.(type) {
	case core.StartItem:
		decideApply(t, runs[c.RunID], decideEvent(core.EvItemStarted, c.Item, core.ItemStartedData{Attempt: c.Attempt, Worktree: "/wt/" + c.Item, Branch: "item/" + c.Item}))
	case core.StartMerge:
		decideApply(t, runs[c.RunID], decideEvent(core.EvBatchStarted, "", core.BatchStartedData{Repo: c.Repo, Items: c.Items}))
	case core.StartFinalCheck:
		decideApply(t, runs[c.RunID], decideEvent(core.EvFinalCheckStarted, "", nil))
	case core.CompleteRun:
		decideApply(t, runs[c.RunID], decideEvent(core.EvUnitComplete, "", nil))
	default:
		t.Fatalf("unknown command %#v", c)
	}
}

// decideFinish takes a running item through verifying to queued.
func decideFinish(t decideFatal, s *core.RunState, id string) {
	decideApply(t, s,
		decideEvent(core.EvItemFinished, id, core.ItemFinishedData{Commit: "c-" + id}),
		decideEvent(core.EvVerifyStarted, id, nil),
		decideEvent(core.EvVerifyPassed, id, nil),
		decideEvent(core.EvItemQueued, id, nil))
}

func decideMerged(id string) eventlog.Event {
	return decideEvent(core.EvItemMerged, id, core.ItemMergedData{Commit: "m-" + id})
}

// TestDecideAToE runs the placement 2 example of
// docs/design/AUTOMATE-WORK-LOCAL.md: A and B depend on nothing, C on A and
// B, D on B, E on C and D; they finish B, A, D, C, E. Each item must start
// after exactly the merges in the table.
func TestDecideAToE(t *testing.T) {
	u := decideUnit(
		decideItem("A", "r"), decideItem("B", "r"),
		decideItem("C", "r", "A", "B"), decideItem("D", "r", "B"),
		decideItem("E", "r", "C", "D"))
	s := core.NewRun("run1", u)
	runs := map[string]*core.RunState{"run1": s}
	lim := core.Limits{Agents: 5, Heavy: 1}

	var mergedSoFar []string
	startedAfter := map[string][]string{}
	step := func() {
		t.Helper()
		for {
			cmds := core.Decide([]*core.RunState{s}, lim, core.Usage{Agents: decideRunning(s)})
			if len(cmds) == 0 {
				return
			}
			for _, c := range cmds {
				switch c := c.(type) {
				case core.StartItem:
					if _, dup := startedAfter[c.Item]; dup {
						t.Fatalf("%s started twice", c.Item)
					}
					startedAfter[c.Item] = slices.Clone(mergedSoFar)
				case core.StartMerge:
					decideExec(t, runs, c)
					for _, id := range c.Items {
						decideApply(t, s, decideMerged(id))
						mergedSoFar = append(mergedSoFar, id)
					}
					continue
				case core.StartFinalCheck:
					decideExec(t, runs, c)
					decideApply(t, s, decideEvent(core.EvFinalCheckPassed, "", nil))
					continue
				}
				decideExec(t, runs, c)
			}
		}
	}

	step()
	for _, id := range []string{"B", "A", "D", "C", "E"} {
		if got := s.Items[id].State; got != core.ItemRunning {
			t.Fatalf("%s is %s before it finishes, want running", id, got)
		}
		decideFinish(t, s, id)
		step()
	}

	want := map[string][]string{
		"A": {}, "B": {},
		"D": {"B"},
		"C": {"B", "A"},
		"E": {"B", "A", "D", "C"},
	}
	for id, w := range want {
		got, ok := startedAfter[id]
		if !ok {
			t.Fatalf("%s never started", id)
		}
		if len(got) != len(w) || (len(w) > 0 && !reflect.DeepEqual(got, w)) {
			t.Errorf("%s started after merges %v, want %v", id, got, w)
		}
	}
	if !reflect.DeepEqual(mergedSoFar, []string{"B", "A", "D", "C", "E"}) {
		t.Errorf("merge order %v", mergedSoFar)
	}
	if got := s.UnitState(); got != core.UnitComplete {
		t.Errorf("unit state %s, want complete", got)
	}
}

func TestDecideOrderAndLimits(t *testing.T) {
	// In run "lo": a has two dependents in a chain, b none, c one.
	lo := decideUnit(decideItem("b", "r"), decideItem("a", "r"), decideItem("c", "r"),
		decideItem("a1", "r", "a"), decideItem("a2", "r", "a1"), decideItem("c1", "r", "c"))
	hi := decideUnit(decideItem("x", "r"), decideItem("y", "r"))
	hi.Settings.Priority = 1
	runLo := core.NewRun("lo", lo)
	runHi := core.NewRun("hi", hi)

	got := core.Decide([]*core.RunState{runLo, runHi}, core.Limits{Agents: 4}, core.Usage{})
	want := []core.Command{
		core.StartItem{RunID: "hi", Item: "x", Attempt: 1},
		core.StartItem{RunID: "hi", Item: "y", Attempt: 1},
		core.StartItem{RunID: "lo", Item: "a", Attempt: 1},
		core.StartItem{RunID: "lo", Item: "c", Attempt: 1},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Decide = %v, want %v", got, want)
	}

	// Usage counts against the machine-wide limit.
	got = core.Decide([]*core.RunState{runLo, runHi}, core.Limits{Agents: 4}, core.Usage{Agents: 3})
	if !reflect.DeepEqual(got, want[:1]) {
		t.Fatalf("with 3 used: %v", got)
	}

	// max_agents caps a unit's running items.
	lo.Settings.MaxAgents = 1
	got = core.Decide([]*core.RunState{runLo}, core.Limits{Agents: 4}, core.Usage{})
	if !reflect.DeepEqual(got, []core.Command{core.StartItem{RunID: "lo", Item: "a", Attempt: 1}}) {
		t.Fatalf("max_agents 1: %v", got)
	}
	runs := map[string]*core.RunState{"lo": runLo}
	decideExec(t, runs, got[0])
	if got := core.Decide([]*core.RunState{runLo}, core.Limits{Agents: 4}, core.Usage{Agents: 1}); len(got) != 0 {
		t.Fatalf("max_agents 1 with one running: %v", got)
	}

	// Paused runs get nothing.
	decideApply(t, runHi, decideEvent(core.EvUnitPaused, "", core.UnitPausedData{}))
	if got := core.Decide([]*core.RunState{runHi}, core.Limits{Agents: 4}, core.Usage{}); len(got) != 0 {
		t.Fatalf("paused: %v", got)
	}
}

func TestDecideSerialWithAndMerges(t *testing.T) {
	// a lists b. a comes first and starts; the hold works both ways, so b
	// waits for a to merge.
	u := decideUnit(decideItem("a", "r"), decideItem("b", "r"), decideItem("c", "s"), decideItem("d", "s"))
	u.Items["a"].SerialWith = []string{"b"}
	s := core.NewRun("run", u)
	runs := map[string]*core.RunState{"run": s}
	lim := core.Limits{Agents: 9}

	got := core.Decide([]*core.RunState{s}, lim, core.Usage{})
	want := []core.Command{
		core.StartItem{RunID: "run", Item: "a", Attempt: 1},
		core.StartItem{RunID: "run", Item: "c", Attempt: 1},
		core.StartItem{RunID: "run", Item: "d", Attempt: 1},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Decide = %v, want %v", got, want)
	}
	for _, c := range got {
		decideExec(t, runs, c)
	}

	// a queued: b still held, and one merge per repo.
	decideFinish(t, s, "a")
	decideFinish(t, s, "c")
	decideFinish(t, s, "d")
	got = core.Decide([]*core.RunState{s}, lim, core.Usage{})
	want = []core.Command{
		core.StartMerge{RunID: "run", Repo: "r", Items: []string{"a"}},
		core.StartMerge{RunID: "run", Repo: "s", Items: []string{"c", "d"}},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Decide = %v, want %v", got, want)
	}

	// Batching off: one item per batch; no second merge while one runs.
	off := false
	u.Settings.Batching = &off
	got = core.Decide([]*core.RunState{s}, lim, core.Usage{})
	if !reflect.DeepEqual(got[1], core.StartMerge{RunID: "run", Repo: "s", Items: []string{"c"}}) {
		t.Fatalf("batching off: %v", got)
	}
	for _, c := range got {
		decideExec(t, runs, c)
	}
	if got := core.Decide([]*core.RunState{s}, lim, core.Usage{}); len(got) != 0 {
		t.Fatalf("while merging: %v", got)
	}

	// a merged: b starts.
	decideApply(t, s, decideMerged("a"))
	got = core.Decide([]*core.RunState{s}, lim, core.Usage{})
	if !reflect.DeepEqual(got, []core.Command{core.StartItem{RunID: "run", Item: "b", Attempt: 1}}) {
		t.Fatalf("after a merged: %v", got)
	}
}

func TestDecideFailedAttemptKeepsSlot(t *testing.T) {
	u := decideUnit(decideItem("a", "r"), decideItem("b", "r"))
	s := core.NewRun("run", u)
	runs := map[string]*core.RunState{"run": s}
	decideExec(t, runs, core.StartItem{RunID: "run", Item: "a", Attempt: 1})
	decideApply(t, s, decideEvent(core.EvItemFailed, "a", core.ItemFailedData{Reason: "x"}))
	got := core.Decide([]*core.RunState{s}, core.Limits{Agents: 1}, core.Usage{Agents: decideRunning(s)})
	if len(got) != 0 {
		t.Fatalf("failed attempt with one slot: %v", got)
	}
	got = core.Decide([]*core.RunState{s}, core.Limits{Agents: 2}, core.Usage{Agents: decideRunning(s)})
	if !reflect.DeepEqual(got, []core.Command{core.StartItem{RunID: "run", Item: "b", Attempt: 1}}) {
		t.Fatalf("failed attempt with two slots: %v", got)
	}

	// A merge failure sends the item to ready: it starts again with the next
	// attempt.
	decideApply(t, s, decideEvent(core.EvItemStarted, "a", core.ItemStartedData{Attempt: 2}))
	decideFinish(t, s, "a")
	decideApply(t, s, decideEvent(core.EvBatchStarted, "", core.BatchStartedData{Repo: "r", Items: []string{"a"}}),
		decideEvent(core.EvItemFailed, "a", core.ItemFailedData{Reason: "merge"}))
	got = core.Decide([]*core.RunState{s}, core.Limits{Agents: 2}, core.Usage{})
	if !reflect.DeepEqual(got, []core.Command{core.StartItem{RunID: "run", Item: "a", Attempt: 3}, core.StartItem{RunID: "run", Item: "b", Attempt: 1}}) {
		t.Fatalf("after merge failure: %v", got)
	}
}

func TestDecideFinalCheck(t *testing.T) {
	u := decideUnit(decideItem("a", "r"))
	u.Items["a"].Done = true
	s := core.NewRun("run", u)
	runs := map[string]*core.RunState{"run": s}
	got := core.Decide([]*core.RunState{s}, core.Limits{Agents: 1}, core.Usage{})
	if !reflect.DeepEqual(got, []core.Command{core.StartFinalCheck{RunID: "run"}}) {
		t.Fatalf("all done: %v", got)
	}
	decideExec(t, runs, got[0])
	if got := core.Decide([]*core.RunState{s}, core.Limits{Agents: 1}, core.Usage{}); len(got) != 0 {
		t.Fatalf("final check running: %v", got)
	}
	decideApply(t, s, decideEvent(core.EvFinalCheckPassed, "", nil))
	got = core.Decide([]*core.RunState{s}, core.Limits{Agents: 1}, core.Usage{})
	if !reflect.DeepEqual(got, []core.Command{core.CompleteRun{RunID: "run"}}) {
		t.Fatalf("final check passed: %v", got)
	}
	decideExec(t, runs, got[0])
	if got := core.Decide([]*core.RunState{s}, core.Limits{Agents: 1}, core.Usage{}); len(got) != 0 {
		t.Fatalf("complete: %v", got)
	}

	// A failed final check waits for the answer to its question, then
	// runs again.
	s2 := core.NewRun("run2", u)
	decideApply(t, s2, decideEvent(core.EvFinalCheckStarted, "", nil),
		decideEvent(core.EvFinalCheckFailed, "", core.FinalCheckFailedData{Repo: "r", Log: "o"}),
		decideEvent(core.EvQuestionAsked, "", core.QuestionAskedData{ID: "Q-1", Text: "final check failed"}))
	if got := core.Decide([]*core.RunState{s2}, core.Limits{Agents: 1}, core.Usage{}); len(got) != 0 {
		t.Fatalf("final check failed: %v", got)
	}
	decideApply(t, s2, decideEvent(core.EvQuestionAnswered, "", core.QuestionAnsweredData{ID: "Q-1", Answer: core.AnswerRetry, Channel: "cli"}))
	got = core.Decide([]*core.RunState{s2}, core.Limits{Agents: 1}, core.Usage{})
	if !reflect.DeepEqual(got, []core.Command{core.StartFinalCheck{RunID: "run2"}}) {
		t.Fatalf("final check question answered: %v", got)
	}
}

func TestDecideDoesNotChangeRuns(t *testing.T) {
	u := decideUnit(decideItem("a", "r"), decideItem("b", "r", "a"))
	s := core.NewRun("run", u)
	before := fmt.Sprintf("%#v", *s.Items["a"])
	core.Decide([]*core.RunState{s}, core.Limits{Agents: 2}, core.Usage{})
	if after := fmt.Sprintf("%#v", *s.Items["a"]); after != before {
		t.Fatalf("Decide changed the run: %s -> %s", before, after)
	}
}

func TestDecideResumeAfterAnswer(t *testing.T) {
	u := decideUnit(decideItem("a", "r"))
	s := core.NewRun("run", u)
	runs := map[string]*core.RunState{"run": s}
	lim := core.Limits{Agents: 1}
	ask := func(q string) {
		decideApply(t, s,
			decideEvent(core.EvItemAsked, "a", core.ItemAskedData{QuestionID: q}),
			decideEvent(core.EvQuestionAsked, "", core.QuestionAskedData{ID: q, Item: "a", Text: "?"}))
	}
	answer := func(q, a string) {
		decideApply(t, s, decideEvent(core.EvQuestionAnswered, "", core.QuestionAnsweredData{ID: q, Answer: a, Channel: "cli"}))
	}
	next := func() core.StartItem {
		t.Helper()
		got := core.Decide([]*core.RunState{s}, lim, core.Usage{Agents: decideRunning(s)})
		if len(got) != 1 {
			t.Fatalf("Decide = %v, want one StartItem", got)
		}
		return got[0].(core.StartItem)
	}

	decideExec(t, runs, next())
	ask("q1")
	answer("q1", "use the cache")
	if !s.Items["a"].Resume {
		t.Fatalf("answered item not marked to resume")
	}
	c := next()
	if c.Attempt != 1 {
		t.Fatalf("resume with attempt %d, want 1", c.Attempt)
	}
	decideExec(t, runs, c)
	if st := s.Items["a"]; st.Resume || st.Interrupted != 0 || st.Attempt != 1 {
		t.Fatalf("after resume: %+v", *st)
	}

	// Retry starts the next attempt.
	ask("q2")
	answer("q2", core.AnswerRetry)
	if c := next(); c.Attempt != 2 || s.Items["a"].Resume {
		t.Fatalf("after retry: %v, resume %v", c, s.Items["a"].Resume)
	}
}
