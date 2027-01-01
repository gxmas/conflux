package core

import (
	"encoding/json"
	"fmt"
	"slices"

	"github.com/gxmas/conflux/internal/eventlog"
)

// Apply applies one event to s. It is deterministic and does no I/O. It
// returns an error, and leaves s unchanged, when the event is impossible in
// the current state (for example item.merged on a running item). Event types
// it doesn't know are ignored, so later event types don't break replay.
//
// After every event, blocked items whose dependencies are all merged, done or
// waived are moved to ready.
func Apply(s *RunState, e eventlog.Event) error {
	if err := apply(s, e); err != nil {
		return fmt.Errorf("event %d (%s): %w", e.Seq, e.Type, err)
	}
	s.updateReadiness()
	return nil
}

func apply(s *RunState, e eventlog.Event) error {
	switch e.Type {
	case EvRunStarted:
		var d RunStartedData
		return decode(e, &d)

	case EvItemStarted:
		var d ItemStartedData
		if err := decode(e, &d); err != nil {
			return err
		}
		st, err := s.item(e.Item)
		if err != nil {
			return err
		}
		switch {
		case st.State == ItemReady && d.Attempt >= 1 && d.Attempt >= st.Attempt:
			// A new attempt, or the same attempt resumed after an answer.
		case st.State == ItemRunning && d.Attempt == st.Attempt:
			st.Interrupted++
		case st.State == ItemRunning && d.Attempt == st.Attempt+1:
			// A fresh agent after a failed attempt; the item kept its slot.
		case st.State == ItemReady || st.State == ItemRunning:
			return fmt.Errorf("item %q: attempt %d after attempt %d", e.Item, d.Attempt, st.Attempt)
		default:
			return badState(e, st)
		}
		if s.Paused && st.State == ItemReady {
			return fmt.Errorf("item %q: unit is paused", e.Item)
		}
		st.State = ItemRunning
		st.Attempt = d.Attempt
		st.Worktree, st.Branch, st.BaseCommit = d.Worktree, d.Branch, d.BaseCommit
		st.Snapshots = d.Snapshots
		st.Commit = ""
		st.Resume = false
		return nil

	case EvItemFinished:
		var d ItemFinishedData
		if err := decode(e, &d); err != nil {
			return err
		}
		st, err := s.itemIn(e, ItemRunning)
		if err != nil {
			return err
		}
		st.State = ItemVerifying
		st.Commit = d.Commit
		return nil

	case EvItemFailed, EvItemRework:
		var failed ItemFailedData
		var err error
		if e.Type == EvItemFailed {
			err = decode(e, &failed)
		} else {
			err = decode(e, &ItemReworkData{})
		}
		if err != nil {
			return err
		}
		st, err := s.itemIn(e, ItemRunning, ItemVerifying, ItemQueued, ItemMerging)
		if err != nil {
			return err
		}
		if e.Type == EvItemFailed {
			st.FailedMergeTest = FailedMergeTest{}
			if st.State == ItemMerging && failed.Check == CheckMergeTest {
				st.FailedMergeTest = FailedMergeTest{Commit: st.Commit, Log: failed.Output}
			}
		}
		s.sendBack(e.Item, st)
		return nil

	case EvItemAsked:
		var d ItemAskedData
		if err := decode(e, &d); err != nil {
			return err
		}
		if d.QuestionID == "" {
			return fmt.Errorf("item %q: empty question_id", e.Item)
		}
		st, err := s.itemIn(e, ItemRunning)
		if err != nil {
			return err
		}
		if q, ok := s.Questions[d.QuestionID]; ok && (q.Answered || q.Item != e.Item) {
			return fmt.Errorf("item %q: question %q is not an open question about it", e.Item, d.QuestionID)
		}
		st.ReturnTo = ItemRunning
		st.QuestionID = d.QuestionID
		st.State = ItemWaiting
		return nil

	case EvCheckStarted, EvCheckPassed, EvCheckFailed:
		var err error
		if e.Type == EvCheckStarted {
			err = decode(e, &CheckStartedData{})
		} else {
			err = decode(e, &CheckResultData{})
		}
		if err != nil {
			return err
		}
		_, err = s.itemIn(e, ItemVerifying, ItemMerging)
		return err

	case EvOwnedStripped:
		if err := decode(e, &OwnedStrippedData{}); err != nil {
			return err
		}
		_, err := s.itemIn(e, ItemMerging)
		return err

	case EvOverlapIgnored:
		if err := decode(e, &OverlapIgnoredData{}); err != nil {
			return err
		}
		_, err := s.itemIn(e, ItemMerging)
		return err

	case EvVerifyStarted, EvVerifyPassed:
		_, err := s.itemIn(e, ItemVerifying)
		return err

	case EvVerifyFailed:
		var d VerifyFailedData
		if err := decode(e, &d); err != nil {
			return err
		}
		st, err := s.itemIn(e, ItemVerifying)
		if err != nil {
			return err
		}
		s.sendBack(e.Item, st)
		return nil

	case EvItemQueued:
		st, err := s.itemIn(e, ItemVerifying, ItemMerging)
		if err != nil {
			return err
		}
		repo := s.repoOf(e)
		q := s.Queue[repo]
		if st.State == ItemMerging {
			// Back to the front of the queue, after other items of the same
			// batch already put back, so the batch keeps its order.
			batch := s.Merging[repo]
			i := 0
			for i < len(q) && slices.Contains(batch, q[i]) {
				i++
			}
			q = slices.Insert(q, i, e.Item)
			s.leaveBatch(e.Item)
		} else {
			q = append(q, e.Item)
		}
		s.Queue[repo] = q
		st.State = ItemQueued
		return nil

	case EvBatchStarted:
		var d BatchStartedData
		if err := decode(e, &d); err != nil {
			return err
		}
		if len(d.Items) == 0 {
			return fmt.Errorf("repo %q: empty batch", d.Repo)
		}
		if len(s.Merging[d.Repo]) > 0 {
			return fmt.Errorf("repo %q: batch %v still merging", d.Repo, s.Merging[d.Repo])
		}
		for _, id := range d.Items {
			st, ok := s.Items[id]
			if !ok {
				return fmt.Errorf("unknown item %q", id)
			}
			if st.State != ItemQueued || !slices.Contains(s.Queue[d.Repo], id) {
				return fmt.Errorf("item %q is not queued for repo %q", id, d.Repo)
			}
		}
		if hasDup(d.Items) {
			return fmt.Errorf("repo %q: batch %v lists an item twice", d.Repo, d.Items)
		}
		for _, id := range d.Items {
			s.Items[id].State = ItemMerging
		}
		s.Queue[d.Repo] = slices.DeleteFunc(slices.Clone(s.Queue[d.Repo]), func(id string) bool {
			return slices.Contains(d.Items, id)
		})
		s.Merging[d.Repo] = slices.Clone(d.Items)
		return nil

	case EvBisectStep:
		var d BisectStepData
		if err := decode(e, &d); err != nil {
			return err
		}
		if len(s.Merging[d.Repo]) == 0 {
			return fmt.Errorf("repo %q: no batch merging", d.Repo)
		}
		return nil

	case EvMergeCandidate:
		var d MergeCandidateData
		if err := decode(e, &d); err != nil {
			return err
		}
		for _, id := range d.Items {
			if !slices.Contains(s.Merging[d.Repo], id) || s.Items[id].State != ItemMerging {
				return fmt.Errorf("item %q is not merging in repo %q", id, d.Repo)
			}
		}
		return nil

	case EvItemMerged:
		var d ItemMergedData
		if err := decode(e, &d); err != nil {
			return err
		}
		st, err := s.itemIn(e, ItemMerging)
		if err != nil {
			return err
		}
		s.leaveBatch(e.Item)
		st.State = ItemMerged
		st.Commit = d.Commit
		return nil

	case EvQuestionAsked:
		var d QuestionAskedData
		if err := decode(e, &d); err != nil {
			return err
		}
		return s.ask(d)

	case EvQuestionAnswered:
		var d QuestionAnsweredData
		if err := decode(e, &d); err != nil {
			return err
		}
		return s.answer(d)

	case EvItemDropped:
		st, err := s.item(e.Item)
		if err != nil {
			return err
		}
		if st.State.Finished() {
			return badState(e, st)
		}
		s.drop(e.Item)
		return nil

	case EvUnitPaused:
		var d UnitPausedData
		if err := decode(e, &d); err != nil {
			return err
		}
		if s.Cancelled || s.Complete {
			return fmt.Errorf("unit is %s", s.UnitState())
		}
		s.Paused = true
		s.PausedNow = s.PausedNow || d.Now
		return nil

	case EvUnitResumed:
		if !s.Paused {
			return fmt.Errorf("unit is not paused")
		}
		if s.Cancelled {
			return fmt.Errorf("unit is cancelled")
		}
		s.Paused, s.PausedNow = false, false
		return nil

	case EvUnitCancelled:
		if s.Cancelled || s.Complete {
			return fmt.Errorf("unit is %s", s.UnitState())
		}
		s.Cancelled = true
		return nil

	case EvFinalCheckStarted:
		if err := s.needFinished(); err != nil {
			return err
		}
		if s.FinalCheck == FinalCheckRunning || s.FinalCheck == FinalCheckPassed {
			return fmt.Errorf("final check is %s", s.FinalCheck)
		}
		s.FinalCheck = FinalCheckRunning
		return nil

	case EvFinalCheckPassed, EvFinalCheckFailed:
		if e.Type == EvFinalCheckFailed {
			var d FinalCheckFailedData
			if err := decode(e, &d); err != nil {
				return err
			}
		}
		if s.FinalCheck != FinalCheckRunning {
			return fmt.Errorf("final check is not running")
		}
		s.FinalCheck = FinalCheckPassed
		if e.Type == EvFinalCheckFailed {
			s.FinalCheck = FinalCheckFailed
		}
		return nil

	case EvItemProposed:
		var d ItemProposedData
		if err := decode(e, &d); err != nil {
			return err
		}
		return s.propose(d)

	case EvItemAdded:
		var d ItemAddedData
		if err := decode(e, &d); err != nil {
			return err
		}
		return s.add(d)

	case EvCostSpent:
		var d CostSpentData
		if err := decode(e, &d); err != nil {
			return err
		}
		if d.CostUSD < 0 {
			return fmt.Errorf("negative cost %v", d.CostUSD)
		}
		s.CostUSD += d.CostUSD
		return nil

	case EvBudgetExceeded:
		var d BudgetExceededData
		if err := decode(e, &d); err != nil {
			return err
		}
		return s.checkBudgetExceeded(e.Item, d)

	case EvUnitComplete:
		if err := s.needFinished(); err != nil {
			return err
		}
		if s.FinalCheck != FinalCheckNone && s.FinalCheck != FinalCheckPassed {
			return fmt.Errorf("final check is %s", s.FinalCheck)
		}
		if s.Cancelled || s.Complete {
			return fmt.Errorf("unit is %s", s.UnitState())
		}
		s.Complete = true
		return nil
	}
	return nil
}

func (s *RunState) ask(d QuestionAskedData) error {
	if d.ID == "" {
		return fmt.Errorf("empty question id")
	}
	if _, ok := s.Questions[d.ID]; ok {
		return fmt.Errorf("question %q already asked", d.ID)
	}
	if d.Budget != "" && d.Item == "" {
		return fmt.Errorf("question %q about budget %q names no item", d.ID, d.Budget)
	}
	q := &Question{
		ID: d.ID, Item: d.Item, Text: d.Text, Options: slices.Clone(d.Options),
		Recommendation: d.Recommendation, Tried: d.Tried, Proposal: d.Proposal,
		Budget: d.Budget,
	}
	if d.Proposal != "" {
		p, ok := s.Proposals[d.Proposal]
		switch {
		case !ok:
			return fmt.Errorf("unknown proposal %q", d.Proposal)
		case d.Item != "":
			return fmt.Errorf("question %q about proposal %q names item %q", d.ID, d.Proposal, d.Item)
		case p.Added || p.QuestionID != "":
			return fmt.Errorf("proposal %q is already added or asked about", d.Proposal)
		}
		p.QuestionID = d.ID
	}
	if d.Item != "" {
		st, err := s.item(d.Item)
		if err != nil {
			return err
		}
		switch {
		case st.State == ItemDropped:
			q.Dependents = true
		case st.State == ItemWaiting && st.QuestionID == d.ID:
			// item.asked came first.
		case st.State == ItemWaiting:
			return fmt.Errorf("item %q already waits on question %q", d.Item, st.QuestionID)
		case st.State.Finished():
			return fmt.Errorf("item %q is %s", d.Item, st.State)
		default:
			// A queued or merging item leaves the queue or its batch while it
			// waits; it returns to the front of the queue.
			st.ReturnTo = st.State
			switch st.State {
			case ItemQueued:
				s.removeFromQueue(d.Item)
			case ItemMerging:
				s.leaveBatch(d.Item)
				st.ReturnTo = ItemQueued
			}
			st.QuestionID = d.ID
			st.State = ItemWaiting
		}
	}
	s.Questions[d.ID] = q
	return nil
}

// CheckAnswer returns the error Apply would give for question.answered
// with d, or nil when Apply would accept it: the question must exist and be
// open, a question about the dependents of a dropped item takes only
// AnswerDrop or AnswerRunWithout, and a question about a proposal or a
// budget takes only one of its options.
func (s *RunState) CheckAnswer(d QuestionAnsweredData) error {
	q, ok := s.Questions[d.ID]
	if !ok {
		return fmt.Errorf("unknown question %q", d.ID)
	}
	if q.Answered {
		return fmt.Errorf("question %q already answered", d.ID)
	}
	if q.Dependents && d.Answer != AnswerDrop && d.Answer != AnswerRunWithout {
		return fmt.Errorf("question %q: answer must be %q or %q", d.ID, AnswerDrop, AnswerRunWithout)
	}
	if (q.Proposal != "" || q.Budget != "") && !slices.Contains(q.Options, d.Answer) {
		return fmt.Errorf("question %q: answer must be one of %q", d.ID, q.Options)
	}
	return nil
}

func (s *RunState) answer(d QuestionAnsweredData) error {
	if err := s.CheckAnswer(d); err != nil {
		return err
	}
	q := s.Questions[d.ID]
	if q.Dependents {
		switch d.Answer {
		case AnswerDrop:
			for _, id := range s.dependents(q.Item) {
				if !s.Items[id].State.Finished() {
					s.drop(id)
				}
			}
		case AnswerRunWithout:
			s.Waived[q.Item] = true
		}
	} else if q.Item != "" {
		st := s.Items[q.Item]
		if st.State == ItemWaiting && st.QuestionID == d.ID {
			switch {
			case d.Answer == AnswerDrop:
				s.drop(q.Item)
			case d.Answer == AnswerRetry || q.Budget != "":
				// A budget question's answers other than drop are retry
				// and raise_limit (CheckAnswer).
				if q.Budget != "" {
					s.grantBudget(st, q.Budget, d.Answer)
				}
				st.State = ItemReady
				st.Resume = false
			default:
				st.State = st.ReturnTo
				switch st.State {
				case ItemRunning:
					// The session ended when the item began waiting; it
					// needs a slot again before it resumes, with the same
					// attempt.
					st.State = ItemReady
					st.Resume = true
				case ItemQueued:
					repo := s.Unit.Items[q.Item].Repo
					s.Queue[repo] = slices.Insert(slices.Clone(s.Queue[repo]), 0, q.Item)
				}
			}
			st.ReturnTo, st.QuestionID = "", ""
		}
	}
	q.Answered, q.Answer, q.Channel = true, d.Answer, d.Channel
	return nil
}

// propose records proposal d, or replaces the proposers of the proposal
// with d's ID and title.
func (s *RunState) propose(d ItemProposedData) error {
	if d.ID == "" || d.Title == "" || len(d.By) == 0 {
		return fmt.Errorf("proposal needs an id, a title and a proposer")
	}
	if p := s.ProposalByTitle(d.Title); p != nil && p.ID != d.ID {
		return fmt.Errorf("proposal %q: title %q is proposal %q", d.ID, d.Title, p.ID)
	}
	if p, ok := s.Proposals[d.ID]; ok {
		if p.Title != d.Title {
			return fmt.Errorf("proposal %q is titled %q, not %q", d.ID, p.Title, d.Title)
		}
		p.By = slices.Clone(d.By)
		return nil
	}
	if _, ok := s.Items[d.ID]; ok {
		return fmt.Errorf("proposal %q: an item has that ID", d.ID)
	}
	s.Proposals[d.ID] = &Proposal{ID: d.ID, Title: d.Title, By: slices.Clone(d.By)}
	return nil
}

// add makes proposal d.ID an item of the run, blocked until readiness runs.
// The unit must hold the item, marked Proposed, and a question about the
// proposal must have been answered AnswerAccept.
func (s *RunState) add(d ItemAddedData) error {
	p, ok := s.Proposals[d.ID]
	if !ok {
		return fmt.Errorf("unknown proposal %q", d.ID)
	}
	if p.Added {
		return fmt.Errorf("proposal %q is already added", d.ID)
	}
	if q := s.Questions[p.QuestionID]; p.QuestionID != "" && (!q.Answered || q.Answer != AnswerAccept) {
		return fmt.Errorf("proposal %q: question %q is not answered %q", d.ID, p.QuestionID, AnswerAccept)
	}
	if it := s.Unit.Items[d.ID]; it == nil || !it.Proposed {
		return fmt.Errorf("proposal %q: the unit holds no proposed item with that ID", d.ID)
	}
	s.Items[d.ID] = &ItemStatus{State: ItemBlocked}
	p.Added = true
	return nil
}

// sendBack handles a failed attempt or rework. A running or verifying item
// still holds its agent slot, so it stays running and the next item.started
// carries attempt+1 (the failure itself doesn't change Attempt). A queued or
// merging item holds no slot, so it goes to ready and waits for one; a
// merge failure also ends its part in its batch.
func (s *RunState) sendBack(id string, st *ItemStatus) {
	st.Resume = false
	switch st.State {
	case ItemRunning, ItemVerifying:
		st.State = ItemRunning
	case ItemQueued:
		s.removeFromQueue(id)
		st.State = ItemReady
	case ItemMerging:
		s.leaveBatch(id)
		st.State = ItemReady
	}
}

// drop marks an item dropped and takes it out of any queue or batch.
func (s *RunState) drop(id string) {
	st := s.Items[id]
	if st.State == ItemQueued {
		s.removeFromQueue(id)
	}
	if st.State == ItemMerging {
		s.leaveBatch(id)
	}
	st.State = ItemDropped
	st.Resume = false
	st.ReturnTo, st.QuestionID = "", ""
}

func (s *RunState) removeFromQueue(id string) {
	for repo, q := range s.Queue {
		if slices.Contains(q, id) {
			s.Queue[repo] = slices.DeleteFunc(slices.Clone(q), func(x string) bool { return x == id })
		}
	}
}

// leaveBatch is called when a merging item leaves the merging state. The
// repo's batch ends when none of its items is still merging.
func (s *RunState) leaveBatch(id string) {
	for repo, batch := range s.Merging {
		if !slices.Contains(batch, id) {
			continue
		}
		still := false
		for _, other := range batch {
			if other != id && s.Items[other].State == ItemMerging {
				still = true
			}
		}
		if !still {
			delete(s.Merging, repo)
		}
	}
}

// dependents returns every item that depends on id, directly or not, sorted.
func (s *RunState) dependents(id string) []string {
	seen := map[string]bool{}
	var walk func(string)
	walk = func(target string) {
		for _, other := range s.itemIDs() {
			if !seen[other] && slices.Contains(s.Unit.Items[other].DependsOn, target) {
				seen[other] = true
				walk(other)
			}
		}
	}
	walk(id)
	out := make([]string, 0, len(seen))
	for _, other := range s.itemIDs() {
		if seen[other] {
			out = append(out, other)
		}
	}
	return out
}

func (s *RunState) needFinished() error {
	for _, id := range s.itemIDs() {
		if st := s.Items[id]; !st.State.Finished() {
			return fmt.Errorf("item %q is %s", id, st.State)
		}
	}
	return nil
}

func (s *RunState) item(id string) (*ItemStatus, error) {
	if id == "" {
		return nil, fmt.Errorf("event has no item")
	}
	st, ok := s.Items[id]
	if !ok {
		return nil, fmt.Errorf("unknown item %q", id)
	}
	return st, nil
}

func (s *RunState) itemIn(e eventlog.Event, from ...ItemState) (*ItemStatus, error) {
	st, err := s.item(e.Item)
	if err != nil {
		return nil, err
	}
	if !slices.Contains(from, st.State) {
		return nil, badState(e, st)
	}
	return st, nil
}

// repoOf returns the repo of the event's item, falling back to the event's
// repo field.
func (s *RunState) repoOf(e eventlog.Event) string {
	if it := s.Unit.Items[e.Item]; it != nil && it.Repo != "" {
		return it.Repo
	}
	return e.Repo
}

func badState(e eventlog.Event, st *ItemStatus) error {
	return fmt.Errorf("impossible for item %q in state %s", e.Item, st.State)
}

func decode(e eventlog.Event, v any) error {
	if len(e.Data) == 0 {
		return nil
	}
	if err := json.Unmarshal(e.Data, v); err != nil {
		return fmt.Errorf("bad data: %w", err)
	}
	return nil
}

func hasDup(ids []string) bool {
	seen := map[string]bool{}
	for _, id := range ids {
		if seen[id] {
			return true
		}
		seen[id] = true
	}
	return false
}
