package engine_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"

	"github.com/gxmas/conflux/internal/agent"
	"github.com/gxmas/conflux/internal/agent/fake"
	"github.com/gxmas/conflux/internal/config"
	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/engine"
	"github.com/gxmas/conflux/internal/eventlog"
)

// recordingAdapter runs fake scripts, keeps every task it is given, and
// gives its sessions a resume token.
type recordingAdapter struct {
	agent.Adapter
	hosts []string

	mu    sync.Mutex
	tasks map[string]agent.Task // by item
}

func (a *recordingAdapter) Capabilities() agent.Capabilities {
	return agent.Capabilities{Hosts: a.hosts}
}

func (a *recordingAdapter) Start(ctx context.Context, t agent.Task) (agent.Session, error) {
	a.mu.Lock()
	a.tasks[t.ItemID] = t
	a.mu.Unlock()
	s, err := a.Adapter.Start(ctx, t)
	if err != nil {
		return nil, err
	}
	return tokenSession{s, "session-" + t.ItemID}, nil
}

func (a *recordingAdapter) task(item string) agent.Task {
	a.mu.Lock()
	defer a.mu.Unlock()
	return a.tasks[item]
}

type tokenSession struct {
	agent.Session
	token string
}

func (s tokenSession) ResumeToken() string { return s.token }

func realPath(t *testing.T, p string) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestItemAttemptPromptsPolicyAndEnv(t *testing.T) {
	isolateGit(t)
	t.Setenv("GH_TOKEN", "secret")
	t.Setenv("SSH_AUTH_SOCK", "/tmp/agent.sock")
	userHome := t.TempDir()
	t.Setenv("HOME", userHome)
	home := shortHome(t)

	repo := newRepo(t, false)
	profileText := profileYAML + "caches: [\"~/.cache/tool\", \"build-cache\"]\nnetwork: [\"proxy.golang.org\"]\n"
	if err := os.WriteFile(filepath.Join(repo, ".conflux.yaml"), []byte(profileText), 0o644); err != nil {
		t.Fatal(err)
	}
	gitT(t, repo, "add", "-A")
	gitT(t, repo, "commit", "-q", "-m", "profile")

	unit := newUnit(t, "demo", map[string]string{"app": repo}, map[string]string{"a": "app"})
	ad := &recordingAdapter{
		Adapter: fake.New(map[string][]fake.Action{"a/1": doneScript("a.txt")}),
		hosts:   []string{"api.example"},
		tasks:   map[string]agent.Task{},
	}
	var logs bytes.Buffer
	e := engine.New(home, &logs)
	cfg := &config.Config{Agent: "rec"}
	cfg.Models.Item = "item-model"
	e.SetConfig(cfg)
	e.RegisterAdapter("rec", ad)
	stop := serve(t, e)
	defer stop()

	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	waitStates(t, home, runID, map[string]string{"a": "queued"})

	task := ad.task("a")
	if task.Model != "item-model" {
		t.Errorf("model %q", task.Model)
	}
	system, err := os.ReadFile(task.SystemFile)
	if err != nil || !strings.Contains(string(system), "# Your role: item agent") {
		t.Errorf("system file %s: %v\n%s", task.SystemFile, err, system)
	}
	promptText, err := os.ReadFile(task.PromptFile)
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"## Your item", "Do a."} {
		if !strings.Contains(string(promptText), want) {
			t.Errorf("prompt lacks %q:\n%s", want, promptText)
		}
	}

	wantWrite := []string{
		task.Worktree,
		filepath.Join(realPath(t, repo), ".git"),
		filepath.Join(userHome, ".cache", "tool"),
		filepath.Join(task.Worktree, "build-cache"),
	}
	gotWrite := slices.Clone(task.Policy.WriteDirs)
	gotWrite[1] = filepath.Join(realPath(t, filepath.Dir(gotWrite[1])), ".git")
	if !slices.Equal(gotWrite, wantWrite) {
		t.Errorf("write dirs %q, want %q", task.Policy.WriteDirs, wantWrite)
	}
	if want := []string{"api.example", "proxy.golang.org"}; !slices.Equal(task.Policy.AllowHosts, want) {
		t.Errorf("hosts %q, want %q", task.Policy.AllowHosts, want)
	}
	if !slices.Equal(task.Policy.DenyCommands, engine.DenyCommands) {
		t.Errorf("deny %q", task.Policy.DenyCommands)
	}
	for _, kv := range task.Env {
		if strings.HasPrefix(kv, "GH_TOKEN=") || strings.HasPrefix(kv, "SSH_AUTH_SOCK=") {
			t.Errorf("env has %s", kv)
		}
	}

	events, err := eventlog.ReadAll(filepath.Join(engine.RunDir(home, runID), core.EventsFile))
	if err != nil {
		t.Fatal(err)
	}
	var started core.ItemStartedData
	for _, ev := range events {
		if ev.Type == core.EvItemStarted && ev.Item == "a" {
			if err := json.Unmarshal(ev.Data, &started); err != nil {
				t.Fatal(err)
			}
		}
	}
	out := engine.AttemptDir(home, runID, "a", 1)
	if started.ResumeToken != "session-a" || started.Prompt != filepath.Join(out, engine.PromptFile) ||
		started.Transcript != filepath.Join(out, engine.TranscriptFile) {
		t.Errorf("item.started %+v", started)
	}
}
