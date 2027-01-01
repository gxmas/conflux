package core

import (
	"testing"
	"time"

	"github.com/gxmas/conflux/internal/eventlog"
)

func budgetAsked(id, item, kind string) eventlog.Event {
	return ev(EvQuestionAsked, item, QuestionAskedData{ID: id, Item: item, Text: "?", Budget: kind,
		Options: []string{AnswerRetry, AnswerDrop, AnswerRaiseLimit}})
}

func spent(costUSD float64) eventlog.Event {
	return ev(EvCostSpent, "a", CostSpentData{CostUSD: costUSD})
}

// TestBudgetDefaults: a unit that sets no budget gets the default attempts
// and time, and no cost limit.
func TestBudgetDefaults(t *testing.T) {
	s := run(t, nil)
	if got := s.AttemptLimit("a"); got != DefaultAttempts {
		t.Errorf("attempt limit %d, want %d", got, DefaultAttempts)
	}
	if got := s.TimeLimit("a"); got != DefaultAttemptTime {
		t.Errorf("time limit %s, want %s", got, DefaultAttemptTime)
	}
	if got := s.CostLimit(); got != 0 {
		t.Errorf("cost limit %v, want none", got)
	}
}

// TestBudgetAnswers: cost.spent adds up; "retry" and "raise_limit" on a
// budget question send the item to ready for its next attempt with one
// more attempt, raise also raises the limit by the unit's budget, and
// retry on a cost question lets that next attempt start over the limit.
func TestBudgetAnswers(t *testing.T) {
	tests := []struct {
		kind, answer    string
		attempts        int
		time            time.Duration
		costLimit       float64
		overCostAttempt int
	}{
		{BudgetAttempts, AnswerRetry, 3, time.Hour, 4, 0},
		{BudgetAttempts, AnswerRaiseLimit, 5, time.Hour, 4, 0},
		{BudgetTime, AnswerRetry, 3, time.Hour, 4, 0},
		{BudgetTime, AnswerRaiseLimit, 3, 2 * time.Hour, 4, 0},
		{BudgetCost, AnswerRetry, 3, time.Hour, 4, 2},
		{BudgetCost, AnswerRaiseLimit, 3, time.Hour, 8, 0},
	}
	for _, tt := range tests {
		t.Run(tt.kind+" "+tt.answer, func(t *testing.T) {
			s := NewRun("r1", testUnit())
			s.Unit.Settings.Budgets.Attempts = 2
			s.Unit.Settings.Budgets.AttemptTime = time.Hour
			s.Unit.Settings.Budgets.CostUSD = 4
			for i, e := range []eventlog.Event{
				started("a", 1), spent(1.5), spent(3),
				ev(EvBudgetExceeded, "a", BudgetExceededData{Kind: tt.kind, Limit: 1, Used: 1}),
				budgetAsked("Q-1", "a", tt.kind), answered("Q-1", tt.answer),
			} {
				e.Seq = int64(i + 1)
				if err := Apply(s, e); err != nil {
					t.Fatal(err)
				}
			}
			st := s.Items["a"]
			if st.State != ItemReady || st.Resume {
				t.Errorf("state %s resume %v, want ready for a new attempt", st.State, st.Resume)
			}
			if s.CostUSD != 4.5 {
				t.Errorf("cost %v, want 4.5", s.CostUSD)
			}
			if got := s.AttemptLimit("a"); got != tt.attempts {
				t.Errorf("attempt limit %d, want %d", got, tt.attempts)
			}
			if got := s.TimeLimit("a"); got != tt.time {
				t.Errorf("time limit %s, want %s", got, tt.time)
			}
			if got := s.CostLimit(); got != tt.costLimit {
				t.Errorf("cost limit %v, want %v", got, tt.costLimit)
			}
			if st.OverCostAttempt != tt.overCostAttempt {
				t.Errorf("over-cost attempt %d, want %d", st.OverCostAttempt, tt.overCostAttempt)
			}
		})
	}
}

// TestRaiseLimitOnOtherQuestion: "raise_limit" has no fixed meaning on a
// question that isn't about a budget; it resumes the item like any answer.
func TestRaiseLimitOnOtherQuestion(t *testing.T) {
	s := run(t, one(started("a", 1), ev(EvItemAsked, "a", ItemAskedData{QuestionID: "Q-1"}), asked("Q-1", "a"), answered("Q-1", AnswerRaiseLimit)))
	st := s.Items["a"]
	if st.State != ItemReady || !st.Resume || st.ExtraAttempts != 0 {
		t.Errorf("%+v, want ready to resume, no extra attempt", st)
	}
}
