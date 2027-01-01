package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/gxmas/conflux/internal/agent"
	"github.com/gxmas/conflux/internal/agentcli"
	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/notify"
	"github.com/gxmas/conflux/internal/prompt"
)

// AnswerArgs are the arguments of the "answer" command.
type AnswerArgs struct {
	RunID      string `json:"run_id"`
	QuestionID string `json:"question_id"`
	Answer     string `json:"answer"`
	Channel    string `json:"channel"` // empty means ChannelCLI
}

// AnswerData is the reply to "answer". Reason says why an answer was not
// accepted.
type AnswerData struct {
	Accepted bool   `json:"accepted"`
	Reason   string `json:"reason"`
}

// ChannelCLI is the channel of answers given with `conflux answer`.
const ChannelCLI = "cli"

// questionPrefix starts every question ID: "Q-<n>", numbered per run.
const questionPrefix = "Q-"

// askedFilePrefix names the copy of an "ask" outcome kept in the attempt
// folder, as <prefix><question ID>.json, so a later session of the same
// attempt doesn't read it as its own outcome.
const askedFilePrefix = "question-"

// questionState is what an active run keeps, in memory, to resume items
// after an answer.
type questionState struct {
	// tokens holds each item's latest session resume token; "" when its
	// adapter can't resume.
	tokens map[string]string
	// answered holds, for an item whose attempt resumes, the answered
	// question its next session starts with.
	answered map[string]*core.Question
}

// keepResumeToken remembers the resume token of item's session.
func (q *questionState) keepResumeToken(item, token string) {
	if q.tokens == nil {
		q.tokens = map[string]string{}
	}
	q.tokens[item] = token
}

// keepAnswered remembers q as the answered question item resumes with.
func (q *questionState) keepAnswered(item string, answered *core.Question) {
	if q.answered == nil {
		q.answered = map[string]*core.Question{}
	}
	q.answered[item] = answered
}

// takeAnswered returns and forgets the answered question item resumes
// with, or nil.
func (q *questionState) takeAnswered(item string) *core.Question {
	a := q.answered[item]
	delete(q.answered, item)
	return a
}

// handleAnswer serves "answer": AnswerArgs in, AnswerData out.
func (e *Engine) handleAnswer(ctx context.Context, raw json.RawMessage) (any, error) {
	var args AnswerArgs
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &args); err != nil {
			return nil, fmt.Errorf("bad args: %w", err)
		}
	}
	return e.Answer(args.RunID, args.QuestionID, args.Answer, args.Channel)
}

// Answer records answer to question questionID of run runID, given through
// channel (empty means ChannelCLI), and schedules the run again: an item
// whose attempt resumes gets its session back when a slot is free, and a
// proposal answered accept joins the run's graph. The first answer wins: a
// question already answered, or one that doesn't exist, gives Accepted
// false with the reason. It returns an error for
// missing arguments, for a run this engine process doesn't hold open
// (wrapping ErrRunNotActive), when the event can't be recorded, and when an
// accepted proposal can't be added (the answer is recorded).
func (e *Engine) Answer(runID, questionID, answer, channel string) (AnswerData, error) {
	if runID == "" || questionID == "" || strings.TrimSpace(answer) == "" {
		return AnswerData{}, errors.New("run ID, question ID and answer are all required")
	}
	if channel == "" {
		channel = ChannelCLI
	}
	l := e.loop
	l.mu.Lock()
	defer l.mu.Unlock()
	r, err := l.schedulableLocked(runID)
	if err != nil {
		return AnswerData{}, err
	}
	d := core.QuestionAnsweredData{ID: questionID, Answer: answer, Channel: channel}
	if err := r.state.CheckAnswer(d); err != nil {
		return AnswerData{Reason: err.Error()}, nil
	}
	q := r.state.Questions[questionID]
	if err := r.record(core.EvQuestionAnswered, q.Item, d); err != nil {
		return AnswerData{}, err
	}
	l.notify.closed(l.e, runID, questionID)
	if err := l.answeredProposalLocked(r, q); err != nil {
		return AnswerData{}, fmt.Errorf("answer recorded, but %w", err)
	}
	if st := r.state.Items[q.Item]; st != nil && st.Resume {
		r.questions.keepAnswered(q.Item, q)
	}
	l.scheduleLocked()
	return AnswerData{Accepted: true}, nil
}

// AskQuestion asks the human question d about run runID for the engine
// itself (not an item agent): it gives the question the run's next ID,
// records question.asked and notifies. d.ID is ignored. It returns the
// question's ID, ErrRunNotActive (wrapped) for a run this engine process
// doesn't hold open, or the error of recording the event.
func (e *Engine) AskQuestion(runID string, d core.QuestionAskedData) (string, error) {
	l := e.loop
	l.mu.Lock()
	defer l.mu.Unlock()
	r, err := l.schedulableLocked(runID)
	if err != nil {
		return "", err
	}
	d.ID = nextQuestionID(r.state)
	return d.ID, l.raiseQuestionLocked(r, d)
}

// schedulableLocked returns run runID when this engine process schedules
// it: active, not broken, and the engine not stopping. Otherwise it returns
// ErrRunNotActive, wrapped. l.mu must be held.
func (l *runLoop) schedulableLocked(runID string) (*activeRun, error) {
	r := l.active[runID]
	if r == nil || l.closed || r.broken {
		return nil, fmt.Errorf("%s: %w", runID, ErrRunNotActive)
	}
	return r, nil
}

// nextQuestionID returns the ID of the run's next question.
func nextQuestionID(s *core.RunState) string {
	return fmt.Sprintf("%s%d", questionPrefix, len(s.Questions)+1)
}

// askLocked handles an item agent's "ask" outcome: item.asked puts the item
// in waiting (its session has ended and its slot is free), question.asked
// records the question and the notifiers get it. The outcome file is
// renamed after the question. l.mu must be held.
func (l *runLoop) askLocked(r *activeRun, item, out string, o agentcli.Outcome) error {
	id := nextQuestionID(r.state)
	if err := r.record(core.EvItemAsked, item, core.ItemAskedData{QuestionID: id}); err != nil {
		return err
	}
	if err := l.raiseQuestionLocked(r, core.QuestionAskedData{
		ID:             id,
		Item:           item,
		Text:           o.Question,
		Options:        o.Options,
		Recommendation: recommendation(o),
		Tried:          o.Tried,
	}); err != nil {
		return err
	}
	return os.Rename(filepath.Join(out, agentcli.OutcomeFile), filepath.Join(out, askedFilePrefix+id+".json"))
}

// recommendation is the option an "ask" outcome recommends, or "".
func recommendation(o agentcli.Outcome) string {
	if o.Recommend < 1 || o.Recommend > len(o.Options) {
		return ""
	}
	return o.Options[o.Recommend-1]
}

// raiseQuestionLocked records question.asked with d, whose ID is set, and
// sends it to the notifiers. l.mu must be held.
func (l *runLoop) raiseQuestionLocked(r *activeRun, d core.QuestionAskedData) error {
	if err := r.record(core.EvQuestionAsked, d.Item, d); err != nil {
		return err
	}
	l.notify.send(l.e, questionMessage(r.id, d))
	return nil
}

// questionMessage is the notification for question d of run runID: the
// question, its options and the command that answers it.
func questionMessage(runID string, d core.QuestionAskedData) notify.Message {
	var b strings.Builder
	if d.Item != "" {
		fmt.Fprintf(&b, "Item %s asks: ", d.Item)
	}
	b.WriteString(strings.TrimSpace(d.Text))
	for i, o := range d.Options {
		fmt.Fprintf(&b, "\n%d. %s", i+1, o)
	}
	if d.Recommendation != "" {
		fmt.Fprintf(&b, "\nRecommended: %s", d.Recommendation)
	}
	fmt.Fprintf(&b, "\nAnswer with: %s", notify.AnswerCommand(runID, d.ID))
	return notify.Message{
		RunID:      runID,
		Kind:       notify.KindQuestion,
		Title:      fmt.Sprintf("Conflux question %s (%s)", d.ID, runID),
		Body:       b.String(),
		QuestionID: d.ID,
	}
}

// resumeTaskLocked passes the answer to task when this start of item
// resumes its attempt after an answer: the session is resumed with the
// question and answer as its message when the item's last session left a
// resume token, else they are appended to the fresh session's prompt file.
// Other starts are left as they are. l.mu must be held.
func (l *runLoop) resumeTaskLocked(r *activeRun, item string, task *agent.Task) error {
	q := r.questions.takeAnswered(item)
	if q == nil {
		return nil
	}
	msg := prompt.AnswerMessage(q)
	if token := r.questions.tokens[item]; token != "" {
		task.ResumeToken, task.ResumeMessage = token, msg
		return nil
	}
	f, err := os.OpenFile(task.PromptFile, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	_, werr := f.WriteString("\n" + msg)
	if err := f.Close(); werr == nil {
		werr = err
	}
	return werr
}

// signalText describes, per run notification kind, what happened to the
// run.
var signalText = map[string]string{
	notify.KindUnitComplete:     "is complete",
	notify.KindStuck:            "is stuck: nothing moves and nothing waits on you",
	notify.KindFinalCheckFailed: "failed its final check",
}

// runSignals returns, per run notification kind, whether it holds for s.
func runSignals(s *core.RunState) map[string]bool {
	return map[string]bool{
		notify.KindUnitComplete:     s.Complete,
		notify.KindStuck:            s.UnitState() == core.UnitStuck,
		notify.KindFinalCheckFailed: s.FinalCheck == core.FinalCheckFailed,
	}
}

// notifyRunsLocked sends a notification for each run that became
// complete, stuck or failed its final check since the last call. l.mu must
// be held.
func (l *runLoop) notifyRunsLocked() {
	for _, id := range l.order {
		r := l.active[id]
		if r.broken {
			continue
		}
		now := runSignals(r.state)
		for kind, on := range now {
			if on && !r.signals[kind] {
				l.notify.send(l.e, notify.Message{
					RunID: r.id,
					Kind:  kind,
					Title: "Conflux run " + r.id,
					Body:  fmt.Sprintf("Run %s %s. See: conflux status %s", r.id, signalText[kind], r.id),
				})
			}
		}
		r.signals = now
	}
}

// SetNotifiers makes the engine send its notifications to ns, replacing
// the notifiers set before. A new engine has none; `conflux serve` sets
// the configured ones.
func (e *Engine) SetNotifiers(ns ...notify.Notifier) {
	e.loop.notify.set(ns)
}

// notifyHub sends notifications without blocking the run loop: each call
// to a notifier runs in its own goroutine, and failures are logged, never
// returned.
type notifyHub struct {
	mu   sync.Mutex
	list []notify.Notifier
	wg   sync.WaitGroup
}

func (h *notifyHub) set(ns []notify.Notifier) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.list = ns
}

// send gives m to every notifier.
func (h *notifyHub) send(e *Engine, m notify.Message) {
	h.each(e, "notify "+m.Kind, func(n notify.Notifier) error { return n.Notify(m) })
}

// closed tells every notifier that question questionID of run runID is
// answered.
func (h *notifyHub) closed(e *Engine, runID, questionID string) {
	h.each(e, "close "+questionID, func(n notify.Notifier) error { return n.Closed(runID, questionID) })
}

func (h *notifyHub) each(e *Engine, what string, call func(notify.Notifier) error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, n := range h.list {
		h.wg.Add(1)
		go func() {
			defer h.wg.Done()
			if err := call(n); err != nil {
				e.log.Printf("notifier %s: %s: %v", n.Name(), what, err)
			}
		}()
	}
}

// wait returns when every notification sent so far is done.
func (h *notifyHub) wait() {
	h.wg.Wait()
}
