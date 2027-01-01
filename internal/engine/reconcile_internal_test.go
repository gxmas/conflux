package engine

import (
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gxmas/conflux/internal/agent"
	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/eventlog"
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

// TestSettleBatchAtCandidate: a stop cut short a batch of a, b and c after
// the unit branch moved to a candidate merging a alone (the batch was
// bisected). Settling merges a at its own commit and puts b and c back at
// the front of the queue, in order; the commit the candidate was built on
// puts the whole batch back.
func TestSettleBatchAtCandidate(t *testing.T) {
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	git := func(dir string, args ...string) string {
		t.Helper()
		out, err := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.invalid"}, args...)...).CombinedOutput()
		if err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
		return strings.TrimSpace(string(out))
	}
	for _, c := range []struct {
		name       string
		atBase     bool
		wantQueue  []string
		wantMerged bool
	}{
		{"branch at the candidate", false, []string{"b", "c"}, true},
		{"branch at the base", true, []string{"a", "b", "c"}, false},
	} {
		t.Run(c.name, func(t *testing.T) {
			repo := t.TempDir()
			git(repo, "init", "-q", "-b", "main")
			git(repo, "commit", "-q", "--allow-empty", "-m", "base")
			base := git(repo, "rev-parse", "HEAD")
			git(repo, "commit", "-q", "--allow-empty", "-m", "Merge a")
			merge := git(repo, "rev-parse", "HEAD")
			unitTip := merge
			if c.atBase {
				unitTip = base
			}
			git(repo, "branch", "unit", unitTip)

			ids := []string{"a", "b", "c"}
			u := &model.Unit{Name: "u", UnitBranch: "unit", Repos: map[string]model.RepoRef{"app": {Name: "app", Path: repo}}, Items: map[string]*model.Item{}}
			for _, id := range ids {
				u.Items[id] = &model.Item{ID: id, Repo: "app"}
			}
			log, err := eventlog.Open(filepath.Join(t.TempDir(), core.EventsFile))
			if err != nil {
				t.Fatal(err)
			}
			defer log.Close()
			r := &activeRun{id: "run", unit: u, state: core.NewRun("run", u), log: log}
			for _, id := range ids {
				for _, ev := range []struct {
					typ  string
					data any
				}{
					{core.EvItemStarted, core.ItemStartedData{Attempt: 1}},
					{core.EvItemFinished, core.ItemFinishedData{Commit: "x"}},
					{core.EvItemQueued, nil},
				} {
					if err := r.record(ev.typ, id, ev.data); err != nil {
						t.Fatal(err)
					}
				}
			}
			if err := r.record(core.EvBatchStarted, "", core.BatchStartedData{Repo: "app", Items: ids}); err != nil {
				t.Fatal(err)
			}

			l := &runLoop{}
			cand := &core.MergeCandidateData{Repo: "app", Commit: merge, Base: base, Items: []string{"a"}, Commits: map[string]string{"a": merge}}
			if err := l.settleMergeLocked(r, "app", cand); err != nil {
				t.Fatal(err)
			}
			if got := r.state.Queue["app"]; !slices.Equal(got, c.wantQueue) {
				t.Errorf("queue %v, want %v", got, c.wantQueue)
			}
			a := r.state.Items["a"]
			if merged := a.State == core.ItemMerged; merged != c.wantMerged || (merged && a.Commit != merge) {
				t.Errorf("a: %s at %q", a.State, a.Commit)
			}
			if len(r.state.Merging) != 0 {
				t.Errorf("still merging: %v", r.state.Merging)
			}
		})
	}
}
