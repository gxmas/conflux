package engine

import (
	"fmt"
	"time"

	"github.com/gxmas/conflux/internal/agent"
	"github.com/gxmas/conflux/internal/core"
)

// stopGrace is how long a session past its time limit gets to wind down
// after StopGraceful before the engine stops it with StopNow. The adapter
// is given the time limit plus stopGrace, so its own stop comes last.
const stopGrace = 30 * time.Second

// budgetOptions are the answers to a budget question.
var budgetOptions = []string{core.AnswerRetry, core.AnswerDrop, core.AnswerRaiseLimit}

// budgetExceededLocked records budget.exceeded d for item, whose attempt
// is attempt, then asks the human whether to retry the item, drop it or
// raise the limit. l.mu must be held.
func (l *runLoop) budgetExceededLocked(r *activeRun, item string, attempt int, d core.BudgetExceededData) error {
	if err := r.record(core.EvBudgetExceeded, item, d); err != nil {
		return err
	}
	return l.raiseQuestionLocked(r, core.QuestionAskedData{
		ID:      nextQuestionID(r.state),
		Item:    item,
		Budget:  d.Kind,
		Text:    budgetText(item, attempt, d) + " Retry it, drop it or raise the limit?",
		Options: budgetOptions,
	})
}

// budgetText says which budget item went over on attempt, and what a retry
// does when that isn't plain.
func budgetText(item string, attempt int, d core.BudgetExceededData) string {
	switch d.Kind {
	case core.BudgetAttempts:
		return fmt.Sprintf("Item %s failed attempt %d of %d.", item, attempt, int(d.Limit))
	case core.BudgetTime:
		return fmt.Sprintf("Item %s ran out of time on attempt %d: %s used of %s.", item, attempt, seconds(d.Used), seconds(d.Limit))
	default:
		return fmt.Sprintf("The unit has spent $%.2f of its $%.2f cost limit, so item %s can't start attempt %d. A retry runs that attempt without a cost limit.", d.Used, d.Limit, item, attempt)
	}
}

// seconds formats a number of seconds as a duration.
func seconds(s float64) time.Duration {
	return time.Duration(s * float64(time.Second)).Round(time.Second)
}

// costExceeded reports whether attempt of item may not start because the
// unit's cost limit is reached, with no retry answer letting it start.
func costExceeded(s *core.RunState, item string, attempt int) bool {
	limit := s.CostLimit()
	return limit > 0 && s.CostUSD >= limit && s.Items[item].OverCostAttempt != attempt
}

// costLeft is the unit's remaining cost budget, for Task.CostLimitUSD:
// zero when the unit has no cost limit or has spent it.
func costLeft(s *core.RunState) float64 {
	return max(0, s.CostLimit()-s.CostUSD)
}

// spend records cost.spent for a session of item that ended having cost
// costUSD; nothing when it reported no cost.
func (r *activeRun) spend(item string, costUSD float64) error {
	if costUSD <= 0 {
		return nil
	}
	return r.record(core.EvCostSpent, item, core.CostSpentData{CostUSD: costUSD})
}

// watchTimeLocked starts the timer that stops item's live session once
// limit passes: StopGraceful, then StopNow after stopGrace. The session is
// then marked timed out, unless "pause now" or "cancel" stopped it first.
// endSession stops the timer. l.mu must be held.
func (l *runLoop) watchTimeLocked(r *activeRun, item string, limit time.Duration) {
	ls := r.sessions[item]
	ls.started = time.Now()
	ls.timer = time.AfterFunc(limit, func() {
		l.mu.Lock()
		defer l.mu.Unlock()
		if l.closed || r.sessions[item] != ls || ls.stopped {
			return
		}
		ls.timedOut = true
		ls.s.Stop(agent.StopGraceful)
		ls.timer = time.AfterFunc(stopGrace, func() { ls.s.Stop(agent.StopNow) })
	})
}

// timeExceededLocked handles item's attempt whose session ran out of time
// after used, without writing an outcome: the item waits on a time budget
// question. l.mu must be held.
func (l *runLoop) timeExceededLocked(r *activeRun, item string, attempt int, used time.Duration) error {
	return l.budgetExceededLocked(r, item, attempt, core.BudgetExceededData{
		Kind:  core.BudgetTime,
		Limit: r.state.TimeLimit(item).Seconds(),
		Used:  used.Seconds(),
	})
}
