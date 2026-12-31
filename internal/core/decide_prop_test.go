package core_test

import (
	"fmt"
	"reflect"
	"slices"
	"sort"
	"testing"

	"pgregory.net/rapid"

	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/model"
)

// decideGenUnit draws a random acyclic unit: items depend only on items with
// a lower index.
func decideGenUnit(t *rapid.T, label string) *model.Unit {
	n := rapid.IntRange(1, 8).Draw(t, label+"/items")
	repos := []string{"r1", "r2"}
	var items []*model.Item
	for i := range n {
		id := fmt.Sprintf("i%d", i)
		it := decideItem(id, rapid.SampledFrom(repos).Draw(t, label+"/repo/"+id))
		for j := range i {
			if rapid.IntRange(0, 2).Draw(t, fmt.Sprintf("%s/dep/%s/%d", label, id, j)) == 0 {
				it.DependsOn = append(it.DependsOn, fmt.Sprintf("i%d", j))
			}
		}
		if n > 1 && rapid.IntRange(0, 4).Draw(t, label+"/serial/"+id) == 0 {
			other := fmt.Sprintf("i%d", rapid.IntRange(0, n-1).Draw(t, label+"/serialwith/"+id))
			if other != id {
				it.SerialWith = []string{other}
			}
		}
		it.Done = rapid.IntRange(0, 9).Draw(t, label+"/done/"+id) == 0
		items = append(items, it)
	}
	u := decideUnit(items...)
	u.Settings.MaxAgents = rapid.IntRange(0, 3).Draw(t, label+"/max_agents")
	u.Settings.Priority = rapid.IntRange(0, 2).Draw(t, label+"/priority")
	switch rapid.IntRange(0, 2).Draw(t, label+"/batching") {
	case 1:
		on := true
		u.Settings.Batching = &on
	case 2:
		off := false
		u.Settings.Batching = &off
	}
	return u
}

// decideAction is one simulated outside event: an agent, the integrator or
// the final check finishing, failing or asking.
type decideAction struct {
	name string
	do   func()
}

// TestDecideProperties drives Decide and Apply over random units, limits and
// finish orders, and checks after every step that:
//   - no item starts before its dependencies are merged or done;
//   - no item starts while an item it is serial with is active;
//   - running items never exceed Limits.Agents or a unit's max_agents;
//   - Apply accepts every command (one batch per repo, no paused starts);
//   - Decide is deterministic;
//   - an item answered after asking while running resumes with the same
//     attempt; every other start uses the next attempt;
//
// and that every simulation ends with each run complete, waiting or stuck.
func TestDecideProperties(t *testing.T) {
	resumes := 0
	rapid.Check(t, func(t *rapid.T) {
		nRuns := rapid.IntRange(1, 3).Draw(t, "runs")
		lim := core.Limits{Agents: rapid.IntRange(1, 4).Draw(t, "agents"), Heavy: 1}
		var runs []*core.RunState
		byID := map[string]*core.RunState{}
		for r := range nRuns {
			id := fmt.Sprintf("run%d", r)
			s := core.NewRun(id, decideGenUnit(t, id))
			runs = append(runs, s)
			byID[id] = s
		}

		failures := map[string]int{} // run/item -> failures injected
		asked := map[string]bool{}   // run/item -> asked once
		keepOpen := map[string]bool{}
		qn := 0

		for step := 0; ; step++ {
			if step > 500 {
				t.Fatalf("simulation did not end")
			}
			use := core.Usage{Agents: decideRunning(runs...)}
			cmds := core.Decide(runs, lim, use)
			if again := core.Decide(runs, lim, use); !reflect.DeepEqual(cmds, again) {
				t.Fatalf("Decide not deterministic: %v then %v", cmds, again)
			}
			for _, c := range cmds {
				if si, ok := c.(core.StartItem); ok {
					s := byID[si.RunID]
					st := s.Items[si.Item]
					want := st.Attempt + 1
					if st.Resume {
						want = st.Attempt
						resumes++
					}
					if si.Attempt != want {
						t.Fatalf("%s/%s started with attempt %d, want %d (resume %v)", si.RunID, si.Item, si.Attempt, want, st.Resume)
					}
					for _, dep := range s.Unit.Items[si.Item].DependsOn {
						if st := s.Items[dep].State; st != core.ItemMerged && st != core.ItemDone {
							t.Fatalf("%s/%s started with dependency %s %s", si.RunID, si.Item, dep, st)
						}
					}
					for other, it := range s.Unit.Items {
						if other == si.Item {
							continue
						}
						linked := slices.Contains(s.Unit.Items[si.Item].SerialWith, other) || slices.Contains(it.SerialWith, si.Item)
						if linked && s.Items[other].State.Active() {
							t.Fatalf("%s/%s started while serial item %s is %s", si.RunID, si.Item, other, s.Items[other].State)
						}
					}
				}
				decideExec(t, byID, c)
			}
			if n := decideRunning(runs...); n > lim.Agents {
				t.Fatalf("%d running items, limit %d", n, lim.Agents)
			}
			for _, s := range runs {
				if m := s.Unit.Settings.MaxAgents; m > 0 && decideRunning(s) > m {
					t.Fatalf("%s: %d running items, max_agents %d", s.RunID, decideRunning(s), m)
				}
			}

			acts := decidePossible(t, runs, failures, asked, keepOpen, &qn)
			if len(acts) == 0 {
				if len(cmds) == 0 {
					break
				}
				continue
			}
			names := make([]string, len(acts))
			for i, a := range acts {
				names[i] = a.name
			}
			sort.Strings(names)
			pick := rapid.SampledFrom(names).Draw(t, "action")
			for _, a := range acts {
				if a.name == pick {
					a.do()
				}
			}
		}

		for _, s := range runs {
			switch st := s.UnitState(); st {
			case core.UnitComplete, core.UnitWaiting, core.UnitStuck:
			default:
				t.Fatalf("%s ended %s", s.RunID, st)
			}
		}
	})
	if resumes == 0 {
		t.Errorf("no simulation resumed an item after an answer")
	}
}

// decidePossible lists the outside events that can happen next. Failures
// and questions are bounded so every simulation ends.
func decidePossible(t *rapid.T, runs []*core.RunState, failures map[string]int, asked, keepOpen map[string]bool, qn *int) []decideAction {
	var acts []decideAction
	for _, s := range runs {
		s := s
		ids := make([]string, 0, len(s.Items))
		for id := range s.Items {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			id := id
			key := s.RunID + "/" + id
			st := s.Items[id]
			switch st.State {
			case core.ItemRunning:
				acts = append(acts, decideAction{"finish " + key, func() { decideFinish(t, s, id) }})
				if failures[key] < 2 {
					acts = append(acts, decideAction{"fail " + key, func() {
						failures[key]++
						attempt := s.Items[id].Attempt + 1
						decideApply(t, s,
							decideEvent(core.EvItemFailed, id, core.ItemFailedData{Reason: "checks"}),
							decideEvent(core.EvItemStarted, id, core.ItemStartedData{Attempt: attempt}))
					}})
				}
				if !asked[key] {
					acts = append(acts, decideAction{"ask " + key, func() {
						asked[key] = true
						*qn++
						q := fmt.Sprintf("q%d", *qn)
						keepOpen[q] = rapid.Bool().Draw(t, "keep open "+q)
						decideApply(t, s,
							decideEvent(core.EvItemAsked, id, core.ItemAskedData{QuestionID: q}),
							decideEvent(core.EvQuestionAsked, "", core.QuestionAskedData{ID: q, Item: id, Text: "?"}))
					}})
				}
			case core.ItemMerging:
				acts = append(acts, decideAction{"merge " + key, func() { decideApply(t, s, decideMerged(id)) }})
				if failures[key] < 2 {
					acts = append(acts, decideAction{"mergefail " + key, func() {
						failures[key]++
						decideApply(t, s, decideEvent(core.EvItemFailed, id, core.ItemFailedData{Reason: "merge test"}))
					}})
				}
			case core.ItemWaiting:
				if q := st.QuestionID; !keepOpen[q] {
					acts = append(acts, decideAction{"answer " + key, func() {
						decideApply(t, s, decideEvent(core.EvQuestionAnswered, "", core.QuestionAnsweredData{ID: q, Answer: "go on", Channel: "cli"}))
					}})
					acts = append(acts, decideAction{"retry " + key, func() {
						decideApply(t, s, decideEvent(core.EvQuestionAnswered, "", core.QuestionAnsweredData{ID: q, Answer: core.AnswerRetry, Channel: "cli"}))
					}})
				}
			}
		}
		if s.FinalCheck == core.FinalCheckRunning {
			acts = append(acts, decideAction{"finalcheck " + s.RunID, func() {
				decideApply(t, s, decideEvent(core.EvFinalCheckPassed, "", nil))
			}})
		}
	}
	return acts
}
