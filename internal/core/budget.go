package core

import (
	"fmt"
	"time"
)

// Engine defaults for the budgets a unit leaves at zero. The cost budget
// has no default: a unit without one has no cost limit.
const (
	DefaultAttempts    = 3
	DefaultAttemptTime = 60 * time.Minute
)

// AttemptLimit is the number of attempts item gets: the unit's attempt
// budget (DefaultAttempts when unset) plus the attempts answers to its
// budget questions granted. item must have a status.
func (s *RunState) AttemptLimit(item string) int {
	return s.baseAttempts() + s.Items[item].ExtraAttempts
}

// TimeLimit is how long each agent session of item may run: the unit's
// time budget (DefaultAttemptTime when unset) plus the time answers to its
// budget questions added. item must have a status.
func (s *RunState) TimeLimit(item string) time.Duration {
	return s.baseAttemptTime() + s.Items[item].ExtraTime
}

// CostLimit is the unit's cost limit in USD: its cost budget plus what
// answers to cost questions added. Zero means no limit.
func (s *RunState) CostLimit() float64 {
	if s.Unit.Settings.Budgets.CostUSD <= 0 {
		return 0
	}
	return s.Unit.Settings.Budgets.CostUSD + s.CostRaised
}

func (s *RunState) baseAttempts() int {
	if n := s.Unit.Settings.Budgets.Attempts; n > 0 {
		return n
	}
	return DefaultAttempts
}

func (s *RunState) baseAttemptTime() time.Duration {
	if d := s.Unit.Settings.Budgets.AttemptTime; d > 0 {
		return d
	}
	return DefaultAttemptTime
}

// checkBudgetExceeded returns an error when d can't be applied: an unknown
// kind, or an item that has no status or is finished.
func (s *RunState) checkBudgetExceeded(item string, d BudgetExceededData) error {
	switch d.Kind {
	case BudgetAttempts, BudgetTime, BudgetCost:
	default:
		return fmt.Errorf("unknown budget kind %q", d.Kind)
	}
	st, err := s.item(item)
	if err != nil {
		return err
	}
	if st.State.Finished() {
		return fmt.Errorf("item %q is %s", item, st.State)
	}
	return nil
}

// grantBudget applies answer, AnswerRetry or AnswerRaiseLimit, to a
// question about the overrun of budget kind by st's item. Both grant one
// more attempt. AnswerRaiseLimit also raises the limit by the unit's
// budget for it; AnswerRetry on a cost overrun lets the next attempt start
// although the cost limit is reached.
func (s *RunState) grantBudget(st *ItemStatus, kind, answer string) {
	st.ExtraAttempts++
	if answer == AnswerRetry {
		if kind == BudgetCost {
			st.OverCostAttempt = st.Attempt + 1
		}
		return
	}
	switch kind {
	case BudgetAttempts:
		st.ExtraAttempts += s.baseAttempts()
	case BudgetTime:
		st.ExtraTime += s.baseAttemptTime()
	case BudgetCost:
		s.CostRaised += s.Unit.Settings.Budgets.CostUSD
	}
}
