// Package core holds a run's state and the pure reducer that applies events
// to it, per docs/design/AUTOMATE-WORK-LOCAL-DESIGN.md section "4. The
// scheduler" (item states, transitions, unit states). It does no I/O.
package core

import (
	"sort"
	"time"

	"github.com/gxmas/conflux/internal/model"
)

// ItemState is the state of one item in a run.
type ItemState string

const (
	ItemBlocked   ItemState = "blocked"
	ItemReady     ItemState = "ready"
	ItemRunning   ItemState = "running"
	ItemVerifying ItemState = "verifying"
	ItemQueued    ItemState = "queued"
	ItemMerging   ItemState = "merging"
	ItemMerged    ItemState = "merged"
	ItemDone      ItemState = "done"
	ItemWaiting   ItemState = "waiting"
	ItemDropped   ItemState = "dropped"
)

// Finished reports whether the item needs nothing more from the run.
func (st ItemState) Finished() bool {
	return st == ItemMerged || st == ItemDone || st == ItemDropped
}

// Active reports whether the item is moving: running, verifying, queued or
// merging.
func (st ItemState) Active() bool {
	return st == ItemRunning || st == ItemVerifying || st == ItemQueued || st == ItemMerging
}

// UnitState is the state of a whole run.
type UnitState string

const (
	UnitInProgress UnitState = "in_progress"
	UnitWaiting    UnitState = "waiting"
	UnitStuck      UnitState = "stuck"
	UnitFinalCheck UnitState = "final_check"
	UnitComplete   UnitState = "complete"
	UnitPaused     UnitState = "paused"
	UnitCancelled  UnitState = "cancelled"
)

// Final check progress, in RunState.FinalCheck.
const (
	FinalCheckNone    = ""
	FinalCheckRunning = "running"
	FinalCheckPassed  = "passed"
	FinalCheckFailed  = "failed"
)

// ItemStatus is the run's view of one item.
type ItemStatus struct {
	State       ItemState
	ReturnTo    ItemState // while waiting: the state the item came from
	Attempt     int       // attempt of the latest item.started; 0 before the first
	Interrupted int       // restarts of an interrupted attempt; not counted as attempts
	Branch      string
	Worktree    string
	BaseCommit  string
	Snapshots   []Snapshot // from the latest item.started
	Commit      string     // from item.finished, then the merge commit from item.merged
	QuestionID  string     // while waiting: the open question
	// Resume is true while a ready item waits for a slot to resume its
	// attempt: it was running when it began waiting, and the answer sends
	// it back. Its next item.started carries the same attempt.
	Resume bool
	// ExtraAttempts and ExtraTime are what answers to the item's budget
	// questions added to the unit's attempt and time budgets.
	ExtraAttempts int
	ExtraTime     time.Duration
	// OverCostAttempt is the attempt that may start although the unit's
	// cost limit is reached: a cost question about the item was answered
	// AnswerRetry. 0 when none.
	OverCostAttempt int
	// FailedMergeTest is the item's merge test failure when its latest
	// item.failed came from the merge test of a candidate; zero otherwise.
	FailedMergeTest FailedMergeTest
}

// FailedMergeTest is a merge test that failed on a candidate holding an
// item at Commit, its finished commit then, with the test's output at Log.
type FailedMergeTest struct {
	Commit string
	Log    string
}

// Question is a question for the human.
type Question struct {
	ID             string
	Item           string // empty for a question about the whole unit
	Text           string
	Options        []string
	Recommendation string
	Tried          string
	// Dependents is true when Item was already dropped when the question was
	// asked: the question is whether to drop the items that depend on it too.
	Dependents bool
	// Proposal is the proposal the question asks to accept or reject.
	Proposal string
	// Budget is the budget kind whose overrun by Item the question is
	// about; "" for other questions.
	Budget   string
	Answered bool
	Answer   string
	Channel  string
}

// Proposal is a new item proposed by item agents during the run.
type Proposal struct {
	ID    string
	Title string
	By    []string // the items that proposed it, in the order they did
	// QuestionID is the question about it; "" when it was added without one.
	QuestionID string
	Added      bool // item.added was applied
}

// RunState is the state of one run, rebuilt by applying its events in order.
type RunState struct {
	RunID     string
	Unit      *model.Unit
	Items     map[string]*ItemStatus
	Queue     map[string][]string // repo -> queued items, in merge order
	Questions map[string]*Question
	Proposals map[string]*Proposal
	Paused    bool
	PausedNow bool
	Cancelled bool
	// Merging is the current batch per repo, in queue order. It stays until
	// none of its items is still merging, so one batch runs at a time per
	// repo.
	Merging map[string][]string

	// Waived holds dropped items whose dependents were told to run without
	// them: a dependency on a waived item counts as met.
	Waived     map[string]bool
	FinalCheck string // FinalCheckNone, Running, Passed or Failed
	Complete   bool   // unit.complete was applied

	CostUSD    float64 // the sum of cost.spent
	CostRaised float64 // what answers to cost questions added to the unit's cost budget
}

// NewRun returns the starting state of a run of u: items marked done in the
// unit start "done", items marked proposed get no status (item.added gives
// them one), the others start "blocked", then readiness is applied.
func NewRun(runID string, u *model.Unit) *RunState {
	s := &RunState{
		RunID:     runID,
		Unit:      u,
		Items:     make(map[string]*ItemStatus, len(u.Items)),
		Queue:     map[string][]string{},
		Questions: map[string]*Question{},
		Proposals: map[string]*Proposal{},
		Merging:   map[string][]string{},
		Waived:    map[string]bool{},
	}
	for id, it := range u.Items {
		if it.Proposed {
			continue
		}
		st := ItemBlocked
		if it.Done {
			st = ItemDone
		}
		s.Items[id] = &ItemStatus{State: st}
	}
	s.updateReadiness()
	return s
}

// ProposalByTitle returns the proposal titled title, or nil.
func (s *RunState) ProposalByTitle(title string) *Proposal {
	for _, p := range s.Proposals {
		if p.Title == title {
			return p
		}
	}
	return nil
}

// depMet reports whether dependency dep of an item is satisfied.
func (s *RunState) depMet(dep string) bool {
	st, ok := s.Items[dep]
	if !ok {
		return false
	}
	return st.State == ItemMerged || st.State == ItemDone || (st.State == ItemDropped && s.Waived[dep])
}

// updateReadiness moves every blocked item whose dependencies are all met to
// ready.
func (s *RunState) updateReadiness() {
	for _, id := range s.itemIDs() {
		st := s.Items[id]
		if st.State != ItemBlocked {
			continue
		}
		ready := true
		for _, dep := range s.Unit.Items[id].DependsOn {
			if !s.depMet(dep) {
				ready = false
				break
			}
		}
		if ready {
			st.State = ItemReady
		}
	}
}

func (s *RunState) itemIDs() []string {
	ids := make([]string, 0, len(s.Items))
	for id := range s.Items {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// UnitState returns the state of the whole run. (The issue names it Unit,
// but Go does not allow a method and the Unit field to share a name.)
func (s *RunState) UnitState() UnitState {
	switch {
	case s.Cancelled:
		return UnitCancelled
	case s.Complete:
		return UnitComplete
	case s.Paused:
		return UnitPaused
	}
	finished := true
	for _, st := range s.Items {
		if st.State.Active() || st.State == ItemReady {
			// Ready items start as soon as a slot frees: the unit moves.
			return UnitInProgress
		}
		if !st.State.Finished() {
			finished = false
		}
	}
	unitQuestion := false
	for _, q := range s.Questions {
		if !q.Answered && q.Item == "" {
			unitQuestion = true
		}
	}
	if finished {
		if unitQuestion {
			return UnitWaiting
		}
		return UnitFinalCheck
	}
	// Nothing moves. Waiting if every unfinished item waits or depends on
	// one that does (or on a dropped item whose dependents are asked about),
	// or if the human was asked about the unit itself.
	if unitQuestion {
		return UnitWaiting
	}
	memo := map[string]bool{}
	for _, id := range s.itemIDs() {
		if !s.Items[id].State.Finished() && !s.onHuman(id, memo, map[string]bool{}) {
			return UnitStuck
		}
	}
	return UnitWaiting
}

// onHuman reports whether the unfinished item id waits on the human,
// directly or through its dependencies.
func (s *RunState) onHuman(id string, memo, visiting map[string]bool) bool {
	if v, ok := memo[id]; ok {
		return v
	}
	if visiting[id] {
		return false
	}
	visiting[id] = true
	st := s.Items[id]
	res := false
	switch st.State {
	case ItemWaiting:
		res = true
	case ItemDropped:
		res = s.openDependentsQuestion(id)
	case ItemBlocked:
		for _, dep := range s.Unit.Items[id].DependsOn {
			if _, ok := s.Items[dep]; ok && !s.depMet(dep) && s.onHuman(dep, memo, visiting) {
				res = true
				break
			}
		}
	}
	memo[id] = res
	return res
}

func (s *RunState) openDependentsQuestion(item string) bool {
	for _, q := range s.Questions {
		if q.Dependents && q.Item == item && !q.Answered {
			return true
		}
	}
	return false
}
