package engine_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gxmas/conflux/internal/agent"
	"github.com/gxmas/conflux/internal/agent/fake"
	"github.com/gxmas/conflux/internal/agentcli"
	"github.com/gxmas/conflux/internal/config"
	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/engine"
	"github.com/gxmas/conflux/internal/eventlog"
	"github.com/gxmas/conflux/internal/notify"
	"github.com/gxmas/conflux/internal/rpc"
)

// stubNotifier records what the engine sends; err is returned from every
// call.
type stubNotifier struct {
	err      error
	messages chan notify.Message
	closed   chan string // "<run> <question>"
}

// stubBuffer is more notifications than any test sends.
const stubBuffer = 16

func newStub(err error) *stubNotifier {
	return &stubNotifier{err: err, messages: make(chan notify.Message, stubBuffer), closed: make(chan string, stubBuffer)}
}

func (s *stubNotifier) Name() string { return "stub" }

func (s *stubNotifier) Notify(m notify.Message) error {
	s.messages <- m
	return s.err
}

func (s *stubNotifier) Closed(runID, questionID string) error {
	s.closed <- runID + " " + questionID
	return s.err
}

func (s *stubNotifier) nextMessage(t *testing.T) notify.Message {
	t.Helper()
	select {
	case m := <-s.messages:
		return m
	case <-time.After(waitTimeout):
		t.Fatal("no notification")
		return notify.Message{}
	}
}

func (s *stubNotifier) nextClosed(t *testing.T) string {
	t.Helper()
	select {
	case c := <-s.closed:
		return c
	case <-time.After(waitTimeout):
		t.Fatal("no Closed call")
		return ""
	}
}

// askScript asks "Which table?" with two options, recommending the second.
func askScript() []fake.Action {
	return []fake.Action{{Agent: []string{"ask",
		"--question", "Which table?",
		"--option", "users", "--option", "accounts",
		"--recommend", "2", "--tried", "read the schema"}}}
}

func callAnswer(t *testing.T, home string, args engine.AnswerArgs) engine.AnswerData {
	t.Helper()
	c, err := rpc.Dial(home, false)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	var out engine.AnswerData
	if err := c.Call(rpc.CmdAnswer, args, &out); err != nil {
		t.Fatal(err)
	}
	return out
}

// itemEvents returns the types of run runID's events about item, with
// question events counted for the item they name.
func itemEvents(t *testing.T, home, runID, item string) []string {
	t.Helper()
	events, err := eventlog.ReadAll(filepath.Join(engine.RunDir(home, runID), core.EventsFile))
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for _, ev := range events {
		if ev.Item == item {
			out = append(out, ev.Type)
		}
	}
	return out
}

// TestAskWaitsAndAnswerStartsFreshSession: with two slots, a asks and
// waits while c takes its slot; the answer starts a fresh session of the
// same attempt (the fake adapter can't resume) with the question and answer
// in its prompt; a second answer is refused; the notifier gets the question
// and the Closed call.
func TestAskWaitsAndAnswerStartsFreshSession(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	repo := newRepo(t, true)
	unit := newUnit(t, "demo", map[string]string{"app": repo}, map[string]string{"a": "app", "b": "app", "c": "app"})
	sleepB := []fake.Action{{Sleep: longSleep}}
	e := startEngine(t, home, map[string][]fake.Action{
		"a/1": askScript(),
		"b/1": sleepB,
		"c/1": doneScript("c.txt"),
	})
	cfg := &config.Config{Agent: fake.Name}
	cfg.Slots.Agents = 2
	e.SetConfig(cfg)
	stub := newStub(nil)
	e.SetNotifiers(stub)

	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	waitStates(t, home, runID, map[string]string{"a": "waiting", "b": "running", "c": "queued"})

	m := stub.nextMessage(t)
	if m.Kind != notify.KindQuestion || m.RunID != runID || m.QuestionID != "Q-1" {
		t.Errorf("message %+v", m)
	}
	for _, want := range []string{"Item a asks: Which table?", "2. accounts", "Recommended: accounts", "conflux answer " + runID + " Q-1 <answer>"} {
		if !strings.Contains(m.Body, want) {
			t.Errorf("message body lacks %q:\n%s", want, m.Body)
		}
	}
	attempt := engine.AttemptDir(home, runID, "a", 1)
	if _, err := os.Stat(filepath.Join(attempt, "question-Q-1.json")); err != nil {
		t.Errorf("asked outcome not kept: %v", err)
	}
	if _, err := os.Stat(filepath.Join(attempt, agentcli.OutcomeFile)); !os.IsNotExist(err) {
		t.Errorf("outcome.json still there after the ask: %v", err)
	}

	// The fresh session of attempt 1 finishes.
	e.RegisterAdapter(fake.Name, fake.New(map[string][]fake.Action{"a/1": doneScript("a.txt"), "b/1": sleepB}))
	if got := callAnswer(t, home, engine.AnswerArgs{RunID: runID, QuestionID: "Q-1", Answer: "2"}); !got.Accepted {
		t.Fatalf("answer refused: %+v", got)
	}
	if c := stub.nextClosed(t); c != runID+" Q-1" {
		t.Errorf("Closed(%s)", c)
	}
	waitStates(t, home, runID, map[string]string{"a": "queued", "b": "running", "c": "queued"})

	got := callAnswer(t, home, engine.AnswerArgs{RunID: runID, QuestionID: "Q-1", Answer: "1", Channel: "test"})
	if got.Accepted || !strings.Contains(got.Reason, "already answered") {
		t.Errorf("second answer: %+v", got)
	}

	promptText, err := os.ReadFile(filepath.Join(attempt, engine.PromptFile))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"## Your question and its answer", "Which table?", "2 (option 2: accounts)"} {
		if !strings.Contains(string(promptText), want) {
			t.Errorf("prompt lacks %q:\n%s", want, promptText)
		}
	}
	want := []string{core.EvItemStarted, core.EvItemAsked, core.EvQuestionAsked, core.EvQuestionAnswered,
		core.EvItemStarted, core.EvItemFinished, core.EvItemQueued}
	if got := itemEvents(t, home, runID, "a"); !reflect.DeepEqual(got, want) {
		t.Errorf("events of a: %v, want %v", got, want)
	}
	st, err := engine.ReadStatus(home, runID)
	if err != nil {
		t.Fatal(err)
	}
	for _, it := range st.Runs[0].Items {
		if it.ID == "a" && it.Attempt != 1 {
			t.Errorf("a at attempt %d after the answer, want 1", it.Attempt)
		}
	}
}

// resumable wraps fake adapters as an adapter that can resume: sessions
// report a resume token, and a start with a token runs the resumed
// adapter's script.
type resumable struct {
	first, resumed agent.Adapter

	mu    sync.Mutex
	tasks []agent.Task
}

func (a *resumable) Name() string { return fake.Name }

func (a *resumable) Capabilities() agent.Capabilities { return agent.Capabilities{Resume: true} }

func (a *resumable) Start(ctx context.Context, t agent.Task) (agent.Session, error) {
	a.mu.Lock()
	a.tasks = append(a.tasks, t)
	a.mu.Unlock()
	ad := a.first
	if t.ResumeToken != "" {
		ad = a.resumed
	}
	s, err := ad.Start(ctx, t)
	if err != nil {
		return nil, err
	}
	return tokenSession{Session: s, token: "token-" + t.ItemID}, nil
}

func (a *resumable) started() []agent.Task {
	a.mu.Lock()
	defer a.mu.Unlock()
	return append([]agent.Task(nil), a.tasks...)
}

type tokenSession struct {
	agent.Session
	token string
}

func (s tokenSession) ResumeToken() string { return s.token }

// TestAnswerResumesSession: with an adapter that can resume, the answer
// resumes the session with its token and the answer as the message. A
// failing notifier is logged and changes nothing.
func TestAnswerResumesSession(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	repo := newRepo(t, true)
	unit := newUnit(t, "demo", map[string]string{"app": repo}, map[string]string{"a": "app"})
	e := startEngine(t, home, nil)
	ad := &resumable{
		first:   fake.New(map[string][]fake.Action{"a/1": askScript()}),
		resumed: fake.New(map[string][]fake.Action{"a/1": doneScript("a.txt")}),
	}
	e.RegisterAdapter(fake.Name, ad)
	stub := newStub(nil)
	e.SetNotifiers(newStub(errors.New("notifier down")), stub)

	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	waitStates(t, home, runID, map[string]string{"a": "waiting"})
	stub.nextMessage(t)

	got, err := e.Answer(runID, "Q-1", "use users", "")
	if err != nil || !got.Accepted {
		t.Fatalf("Answer = %+v, %v", got, err)
	}
	waitStates(t, home, runID, map[string]string{"a": "queued"})

	tasks := ad.started()
	if len(tasks) != 2 {
		t.Fatalf("%d sessions started, want 2", len(tasks))
	}
	if tasks[0].ResumeToken != "" {
		t.Errorf("first session resumed %q", tasks[0].ResumeToken)
	}
	r := tasks[1]
	if r.ResumeToken != "token-a" || !strings.Contains(r.ResumeMessage, "Which table?") || !strings.Contains(r.ResumeMessage, "use users") {
		t.Errorf("resumed task: token %q, message:\n%s", r.ResumeToken, r.ResumeMessage)
	}
	promptText, err := os.ReadFile(r.PromptFile)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(promptText), "Your question and its answer") {
		t.Errorf("resumed session's prompt carries the answer:\n%s", promptText)
	}
	st, _ := e.Run(runID)
	if q := st.Questions["Q-1"]; q == nil || q.Channel != engine.ChannelCLI {
		t.Errorf("question %+v, want channel %q", q, engine.ChannelCLI)
	}
}

// TestAskQuestionAndRefusals: the engine asks a question of its own, which
// is notified and answerable; unknown questions are refused and unknown
// runs are errors.
func TestAskQuestionAndRefusals(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	repo := newRepo(t, true)
	unit := newUnit(t, "demo", map[string]string{"app": repo}, map[string]string{"a": "app"})
	e := startEngine(t, home, map[string][]fake.Action{"a/1": {{Sleep: longSleep}}})
	stub := newStub(nil)
	e.SetNotifiers(stub)
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}

	id, err := e.AskQuestion(runID, core.QuestionAskedData{ID: "ignored", Text: "Keep going?"})
	if err != nil || id != "Q-1" {
		t.Fatalf("AskQuestion = %q, %v", id, err)
	}
	if m := stub.nextMessage(t); m.QuestionID != "Q-1" || !strings.HasPrefix(m.Body, "Keep going?") {
		t.Errorf("message %+v", m)
	}
	if got, err := e.Answer(runID, "Q-7", "yes", ""); err != nil || got.Accepted || !strings.Contains(got.Reason, "unknown question") {
		t.Errorf("unknown question: %+v, %v", got, err)
	}
	if got, err := e.Answer(runID, "Q-1", "yes", ""); err != nil || !got.Accepted {
		t.Errorf("answer: %+v, %v", got, err)
	}
	if _, err := e.Answer("nope", "Q-1", "yes", ""); !errors.Is(err, engine.ErrRunNotActive) {
		t.Errorf("unknown run: %v", err)
	}
	if _, err := e.Answer(runID, "Q-1", " ", ""); err == nil {
		t.Error("blank answer accepted")
	}
	if _, err := e.AskQuestion("nope", core.QuestionAskedData{Text: "?"}); !errors.Is(err, engine.ErrRunNotActive) {
		t.Errorf("AskQuestion on unknown run: %v", err)
	}
}
