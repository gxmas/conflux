package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gxmas/conflux/internal/agent"
	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/model"
)

func TestResumeInterrupted(t *testing.T) {
	u := &model.Unit{Name: "u", Items: map[string]*model.Item{"a": {ID: "a"}}}
	r := &activeRun{id: "run", unit: u, state: core.NewRun("run", u)}
	st := r.state.Items["a"]
	st.State, st.Attempt = core.ItemRunning, 1
	r.questions.keepResumeToken("a", "tok")
	newTask := func() agent.Task {
		p := filepath.Join(t.TempDir(), PromptFile)
		if err := os.WriteFile(p, []byte("prompt\n"), 0o600); err != nil {
			t.Fatal(err)
		}
		return agent.Task{PromptFile: p, TranscriptPath: "/attempt/transcript.jsonl"}
	}
	prompt := func(task agent.Task) string {
		data, err := os.ReadFile(task.PromptFile)
		if err != nil {
			t.Fatal(err)
		}
		return string(data)
	}

	task := newTask()
	if err := r.resumeInterrupted(core.StartItem{Item: "a", Attempt: 1}, &task, agent.Capabilities{Resume: true}); err != nil {
		t.Fatal(err)
	}
	if task.ResumeToken != "tok" || task.ResumeMessage != interruptedMessage || prompt(task) != "prompt\n" {
		t.Errorf("resumable: token %q, message %q, prompt %q", task.ResumeToken, task.ResumeMessage, prompt(task))
	}

	task = newTask()
	if err := r.resumeInterrupted(core.StartItem{Item: "a", Attempt: 1}, &task, agent.Capabilities{}); err != nil {
		t.Fatal(err)
	}
	if task.ResumeToken != "" || !strings.Contains(prompt(task), task.TranscriptPath) {
		t.Errorf("not resumable: token %q, prompt %q", task.ResumeToken, prompt(task))
	}

	task = newTask()
	if err := r.resumeInterrupted(core.StartItem{Item: "a", Attempt: 2}, &task, agent.Capabilities{Resume: true}); err != nil {
		t.Fatal(err)
	}
	if task.ResumeToken != "" || prompt(task) != "prompt\n" {
		t.Errorf("fresh attempt changed: token %q, prompt %q", task.ResumeToken, prompt(task))
	}
}
