package core

import (
	"slices"
	"sort"

	"github.com/gxmas/conflux/internal/graph"
)

// Limits are the machine-wide slots, from the engine's config.
type Limits struct {
	Agents, Heavy int
}

// Usage is how many slots are taken now, across every run. The caller
// counts them (for agents, the items in state running).
type Usage struct {
	Agents, Heavy int
}

// Command is something Decide asks the engine to do next.
type Command interface{ isCommand() }

// StartItem starts an agent on Item. Attempt is the item's last attempt
// when it resumes after an answer (ItemStatus.Resume), else the last attempt
// plus one (1 for the first).
type StartItem struct {
	RunID, Item string
	Attempt     int
}

// StartMerge starts the integrator on a batch of a repo's queue: the whole
// queue, in order, or only its first item when the unit turns batching off.
type StartMerge struct {
	RunID, Repo string
	Items       []string
}

// StartFinalCheck starts the final check across repos of a run whose items
// are all merged, done or dropped.
type StartFinalCheck struct {
	RunID string
}

// CompleteRun marks a run complete after its final check passed.
type CompleteRun struct {
	RunID string
}

func (StartItem) isCommand()       {}
func (StartMerge) isCommand()      {}
func (StartFinalCheck) isCommand() {}
func (CompleteRun) isCommand()     {}

// Decide returns the commands to issue next across runs, per section 4 of
// docs/design/AUTOMATE-WORK-LOCAL-DESIGN.md. It is pure and deterministic;
// it reads the runs but doesn't change them.
//
// runs must be in start order (first started first). Runs are served by
// unit priority, higher first, then in start order. Within a run, ready
// items are taken by longest chain of dependents, then by item ID.
//
// For each run, in that order, Decide returns:
//   - StartMerge for every repo (sorted) with a non-empty queue and no batch
//     merging; integrators take no agent slot;
//   - StartItem for ready items while an agent slot is free (Limits.Agents
//     minus Usage.Agents, machine-wide) and the run has fewer running items
//     than its max_agents (0: no unit limit). An item is held while any
//     item it is serial with is running, verifying, queued or merging;
//     serial_with holds both ways, and items started by this call count as
//     running;
//   - StartFinalCheck when every item is finished and no final check has
//     run or the last one failed, or CompleteRun when it passed. The engine
//     asks the human about a failed final check, so the unit waits on the
//     answer before the check runs again.
//
// Paused, cancelled and complete runs get nothing ("pause": nothing new
// starts or merges). Running items whose attempt failed keep their slot and
// get no StartItem: the engine starts the fresh agent itself.
func Decide(runs []*RunState, lim Limits, use Usage) []Command {
	order := make([]int, 0, len(runs))
	for i, r := range runs {
		if r != nil && r.Unit != nil {
			order = append(order, i)
		}
	}
	sort.SliceStable(order, func(a, b int) bool {
		return runs[order[a]].Unit.Settings.Priority > runs[order[b]].Unit.Settings.Priority
	})

	free := lim.Agents - use.Agents
	var cmds []Command
	for _, i := range order {
		s := runs[i]
		if s.Paused || s.Cancelled || s.Complete {
			continue
		}
		cmds = append(cmds, decideMerges(s)...)
		var starts []Command
		starts, free = decideStarts(s, free)
		cmds = append(cmds, starts...)
		if s.UnitState() == UnitFinalCheck {
			switch s.FinalCheck {
			case FinalCheckNone, FinalCheckFailed:
				cmds = append(cmds, StartFinalCheck{RunID: s.RunID})
			case FinalCheckPassed:
				cmds = append(cmds, CompleteRun{RunID: s.RunID})
			}
		}
	}
	return cmds
}

// decideMerges returns one StartMerge per repo of s that has queued items
// and no batch merging.
func decideMerges(s *RunState) []Command {
	repos := make([]string, 0, len(s.Queue))
	for repo, q := range s.Queue {
		if len(q) > 0 && len(s.Merging[repo]) == 0 {
			repos = append(repos, repo)
		}
	}
	sort.Strings(repos)
	batching := s.Unit.Settings.Batching == nil || *s.Unit.Settings.Batching
	var cmds []Command
	for _, repo := range repos {
		items := slices.Clone(s.Queue[repo])
		if !batching {
			items = items[:1]
		}
		cmds = append(cmds, StartMerge{RunID: s.RunID, Repo: repo, Items: items})
	}
	return cmds
}

// decideStarts returns the StartItem commands for s given free machine-wide
// agent slots, and the slots left.
func decideStarts(s *RunState, free int) ([]Command, int) {
	if free <= 0 {
		return nil, free
	}
	running := 0
	var ready []string
	for _, id := range s.itemIDs() {
		switch s.Items[id].State {
		case ItemRunning:
			running++
		case ItemReady:
			if s.Unit.Items[id] != nil {
				ready = append(ready, id)
			}
		}
	}
	if len(ready) == 0 {
		return nil, free
	}
	chain := graph.LongestChain(s.Unit)
	sort.SliceStable(ready, func(a, b int) bool {
		return chain[ready[a]] > chain[ready[b]] // ties keep ID order
	})

	maxAgents := s.Unit.Settings.MaxAgents
	started := map[string]bool{}
	var cmds []Command
	for _, id := range ready {
		if free <= 0 || (maxAgents > 0 && running >= maxAgents) {
			break
		}
		if decideHeld(s, id, started) {
			continue
		}
		started[id] = true
		attempt := s.Items[id].Attempt + 1
		if s.Items[id].Resume {
			attempt = s.Items[id].Attempt
		}
		cmds = append(cmds, StartItem{RunID: s.RunID, Item: id, Attempt: attempt})
		running++
		free--
	}
	return cmds, free
}

// decideHeld reports whether a serial_with link holds id: an item it lists,
// or an item that lists it, is active or was just started.
func decideHeld(s *RunState, id string, started map[string]bool) bool {
	busy := func(other string) bool {
		if other == id {
			return false
		}
		if started[other] {
			return true
		}
		st, ok := s.Items[other]
		return ok && st.State.Active()
	}
	for _, other := range s.Unit.Items[id].SerialWith {
		if busy(other) {
			return true
		}
	}
	for other, it := range s.Unit.Items {
		if it != nil && slices.Contains(it.SerialWith, id) && busy(other) {
			return true
		}
	}
	return false
}
