package engine_test

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gxmas/conflux/internal/agent"
	"github.com/gxmas/conflux/internal/agent/fake"
	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/engine"
	"github.com/gxmas/conflux/internal/eventlog"
	"github.com/gxmas/conflux/internal/rpc"
)

// setBudgets sets the budgets of the unit folder to yaml, the lines of
// settings.budgets indented by four spaces.
func setBudgets(t *testing.T, unit, yaml string) {
	t.Helper()
	path := filepath.Join(unit, "UNIT.md")
	doc, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	budgets := "  budgets:\n" + yaml
	out := string(doc)
	if strings.Contains(out, "\nsettings:\n") {
		out = strings.Replace(out, "\nsettings:\n", "\nsettings:\n"+budgets, 1)
	} else {
		out = strings.Replace(out, "status: ready\n", "status: ready\nsettings:\n"+budgets, 1)
	}
	if err := os.WriteFile(path, []byte(out), 0o644); err != nil {
		t.Fatal(err)
	}
}

// noOutcome is an attempt that exits without reporting a result.
func noOutcome() []fake.Action {
	return []fake.Action{{Write: map[string]string{"x": "x"}}}
}

// budgetQuestion waits for the budget question about item and checks it
// follows budget.exceeded of kind; it returns the question's ID.
func budgetQuestion(t *testing.T, home, runID, item, kind string) string {
	t.Helper()
	waitStates(t, home, runID, map[string]string{item: string(core.ItemWaiting)})
	events := waitEvent(t, home, runID, core.EvQuestionAsked)
	for i, ev := range events {
		if ev.Type != core.EvBudgetExceeded || ev.Item != item {
			continue
		}
		var d core.BudgetExceededData
		if err := json.Unmarshal(ev.Data, &d); err != nil {
			t.Fatal(err)
		}
		if d.Kind != kind || d.Used < d.Limit {
			t.Errorf("budget.exceeded %+v, want kind %s with used >= limit", d, kind)
		}
		var q core.QuestionAskedData
		if i+1 == len(events) || events[i+1].Type != core.EvQuestionAsked {
			t.Fatalf("no question.asked right after budget.exceeded:\n%v", eventTypes(events))
		}
		if err := json.Unmarshal(events[i+1].Data, &q); err != nil {
			t.Fatal(err)
		}
		if q.Item != item || q.Budget != kind || !reflect.DeepEqual(q.Options, []string{core.AnswerRetry, core.AnswerDrop, core.AnswerRaiseLimit}) {
			t.Errorf("question %+v", q)
		}
		return q.ID
	}
	t.Fatalf("no budget.exceeded for %s:\n%v", item, eventTypes(events))
	return ""
}

// answerAndMerge answers question qid of run runID, waits for item to
// merge and returns the run's events.
func answerAndMerge(t *testing.T, e *engine.Engine, home, runID, qid, answer, item string) []eventlog.Event {
	t.Helper()
	if got, err := e.Answer(runID, qid, answer, ""); err != nil || !got.Accepted {
		t.Fatalf("Answer(%s) = %+v, %v", answer, got, err)
	}
	waitStates(t, home, runID, map[string]string{item: string(core.ItemMerged)})
	return waitEvent(t, home, runID, core.EvItemMerged)
}

// TestAttemptBudgetRetry: with one attempt, a failed attempt asks an
// attempts budget question; a budget question takes only its options, and
// "retry" grants a second attempt, which merges.
func TestAttemptBudgetRetry(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	repo := newRepo(t, true)
	unit := newUnit(t, "demo", map[string]string{"app": repo}, map[string]string{"a": "app"})
	setBudgets(t, unit, "    attempts: 1\n")
	e := startEngine(t, home, map[string][]fake.Action{
		"a/1": noOutcome(),
		"a/2": doneScript("a.txt"),
	})
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	qid := budgetQuestion(t, home, runID, "a", core.BudgetAttempts)
	if got, err := e.Answer(runID, qid, "try harder", ""); err != nil || got.Accepted {
		t.Errorf("free-text answer to a budget question = %+v, %v; want refused", got, err)
	}
	events := answerAndMerge(t, e, home, runID, qid, core.AnswerRetry, "a")
	if n := countEvents(events, core.EvItemStarted, "a"); n != 2 {
		t.Errorf("%d attempts, want 2", n)
	}
	st, _ := e.Run(runID)
	if got := st.AttemptLimit("a"); got != 2 {
		t.Errorf("attempt limit after retry: %d, want 2", got)
	}
}

// TestAttemptBudgetRaise: "raise_limit" adds the unit's attempt budget
// and one more attempt.
func TestAttemptBudgetRaise(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	repo := newRepo(t, true)
	unit := newUnit(t, "demo", map[string]string{"app": repo}, map[string]string{"a": "app"})
	setBudgets(t, unit, "    attempts: 1\n")
	e := startEngine(t, home, map[string][]fake.Action{
		"a/1": noOutcome(),
		"a/2": doneScript("a.txt"),
	})
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	qid := budgetQuestion(t, home, runID, "a", core.BudgetAttempts)
	answerAndMerge(t, e, home, runID, qid, core.AnswerRaiseLimit, "a")
	st, _ := e.Run(runID)
	if got := st.AttemptLimit("a"); got != 3 {
		t.Errorf("attempt limit after raise: %d, want 3", got)
	}
}

// TestTimeBudgetRetry: a session past its time limit is stopped, gently
// first, and the item waits on a time budget question instead of failing;
// "retry" starts a second attempt, which merges.
func TestTimeBudgetRetry(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	repo := newRepo(t, true)
	unit := newUnit(t, "demo", map[string]string{"app": repo}, map[string]string{"a": "app"})
	setBudgets(t, unit, "    attempt_time: 300ms\n")
	// Short steps, so StopGraceful ends the session between two of them.
	var slow []fake.Action
	for range 200 {
		slow = append(slow, fake.Action{Sleep: 50 * time.Millisecond})
	}
	e := startEngine(t, home, map[string][]fake.Action{
		"a/1": slow,
		"a/2": doneScript("a.txt"),
	})
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	qid := budgetQuestion(t, home, runID, "a", core.BudgetTime)
	events := answerAndMerge(t, e, home, runID, qid, core.AnswerRetry, "a")
	if n := countEvents(events, core.EvItemFailed, "a"); n != 0 {
		t.Errorf("%d item.failed, want none: a timeout is a question", n)
	}
	if n := countEvents(events, core.EvItemStarted, "a"); n != 2 {
		t.Errorf("%d attempts, want 2", n)
	}
}

// costly wraps a fake adapter as one that reports cost: every session
// costs costUSD. It keeps the tasks it starts.
type costly struct {
	agent.Adapter
	costUSD float64

	mu    sync.Mutex
	tasks []agent.Task
}

func (a *costly) Capabilities() agent.Capabilities { return agent.Capabilities{CostReport: true} }

func (a *costly) Start(ctx context.Context, t agent.Task) (agent.Session, error) {
	a.mu.Lock()
	a.tasks = append(a.tasks, t)
	a.mu.Unlock()
	s, err := a.Adapter.Start(ctx, t)
	if err != nil {
		return nil, err
	}
	return costSession{Session: s, costUSD: a.costUSD}, nil
}

func (a *costly) started() []agent.Task {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]agent.Task(nil), a.tasks...)
}

type costSession struct {
	agent.Session
	costUSD float64
}

func (s costSession) Wait() (agent.Exit, error) {
	exit, err := s.Session.Wait()
	exit.CostUSD = s.costUSD
	return exit, err
}

// TestCostBudgetRetry: the first attempt gets the whole cost budget and
// spends more than it; its retry can't start and asks a cost budget
// question; "retry" runs attempt 2 without a cost limit, and it merges.
func TestCostBudgetRetry(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	repo := newRepo(t, true)
	unit := newUnit(t, "demo", map[string]string{"app": repo}, map[string]string{"a": "app"})
	setBudgets(t, unit, "    cost_usd: 1.5\n")
	e := startEngine(t, home, nil)
	ad := &costly{
		Adapter: fake.New(map[string][]fake.Action{"a/1": noOutcome(), "a/2": doneScript("a.txt")}),
		costUSD: 2,
	}
	e.RegisterAdapter(fake.Name, ad)
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	qid := budgetQuestion(t, home, runID, "a", core.BudgetCost)
	answerAndMerge(t, e, home, runID, qid, core.AnswerRetry, "a")

	tasks := ad.started()
	if len(tasks) != 2 || tasks[0].CostLimitUSD != 1.5 || tasks[1].CostLimitUSD != 0 {
		var limits []float64
		for _, task := range tasks {
			limits = append(limits, task.CostLimitUSD)
		}
		t.Errorf("cost limits of the sessions: %v, want [1.5 0]", limits)
	}
	st, _ := e.Run(runID)
	if st.CostUSD != 4 {
		t.Errorf("run cost %v, want 4", st.CostUSD)
	}
}

// TestCostLimitWarning: a cost limit with an adapter that reports no cost
// gives a warning at start.
func TestCostLimitWarning(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	repo := newRepo(t, true)
	unit := newUnit(t, "demo", map[string]string{"app": repo}, map[string]string{"a": "app"})
	setBudgets(t, unit, "    cost_usd: 5\n")
	startEngine(t, home, map[string][]fake.Action{"a/1": doneScript("a.txt")})
	c, err := rpc.Dial(home, false)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	var out engine.StartData
	if err := c.Call(rpc.CmdStart, engine.StartArgs{Folder: unit}, &out); err != nil {
		t.Fatal(err)
	}
	if len(out.Warnings) != 1 || !strings.Contains(out.Warnings[0], "cost limit") {
		t.Errorf("warnings %q, want one about the cost limit", out.Warnings)
	}
}
