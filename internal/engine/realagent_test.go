//go:build realagent

// Real-agent tests: they run Claude Code (claude on PATH, logged in) on
// one-item fixture repos, cost money and take minutes. Run them with
//
//	go test -tags realagent -run RealAgent -timeout 30m ./internal/engine
//
// CONFLUX_REALAGENT_MODEL, when set, is the model for the item role.
package engine_test

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gxmas/conflux/internal/agent"
	"github.com/gxmas/conflux/internal/agent/claude"
	"github.com/gxmas/conflux/internal/agent/fake"
	"github.com/gxmas/conflux/internal/config"
	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/engine"
	"github.com/gxmas/conflux/internal/eventlog"
)

// realAgentTimeout bounds one real-agent attempt; realAgentPoll is how
// often the event log is read while waiting.
const (
	realAgentTimeout = 15 * time.Minute
	realAgentPoll    = time.Second
)

// realAgentRepo makes a remote-less Go module repo with a profile, and a
// unit folder holding one item, "it", with spec. The verifier is off.
func realAgentRepo(t *testing.T, spec string) (repo, unit string) {
	t.Helper()
	if _, err := exec.LookPath("claude"); err != nil {
		t.Skip("claude is not on PATH")
	}
	repo = t.TempDir()
	gitT(t, repo, "init", "-q", "-b", "main")
	gitT(t, repo, "config", "user.name", "Conflux test")
	gitT(t, repo, "config", "user.email", "conflux@example.invalid")
	files := map[string]string{
		"go.mod":        "module example.com/hello\n\ngo 1.22\n",
		"hello.go":      "// Package hello says hello.\npackage hello\n\n// Hello returns a greeting.\nfunc Hello() string { return \"hello\" }\n",
		".conflux.yaml": "version: 1\nbuild: go build ./...\ntest:\n  full: go test ./...\n",
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(repo, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gitT(t, repo, "add", "-A")
	gitT(t, repo, "commit", "-q", "-m", "base")

	unit = filepath.Join(t.TempDir(), "smoke")
	if err := os.MkdirAll(filepath.Join(unit, "items"), 0o755); err != nil {
		t.Fatal(err)
	}
	unitDoc := "---\nstatus: ready\n" + verifierOff + "repos:\n  app: { path: " + repo + ", base: main }\n---\nExercise Conflux with a real agent.\n"
	if err := os.WriteFile(filepath.Join(unit, "UNIT.md"), []byte(unitDoc), 0o644); err != nil {
		t.Fatal(err)
	}
	itemDoc := "---\nrepo: app\ntitle: The item\n---\n" + spec
	if err := os.WriteFile(filepath.Join(unit, "items", "it.md"), []byte(itemDoc), 0o644); err != nil {
		t.Fatal(err)
	}
	return repo, unit
}

// startRealEngine serves an engine using the default (claude) adapter.
func startRealEngine(t *testing.T, home string) {
	t.Helper()
	var logs bytes.Buffer
	e := engine.New(home, &logs)
	cfg := &config.Config{}
	cfg.Models.Item = os.Getenv("CONFLUX_REALAGENT_MODEL")
	e.SetConfig(cfg)
	stop := serve(t, e)
	t.Cleanup(func() {
		stop()
		if t.Failed() {
			t.Logf("engine log:\n%s", logs.String())
		}
	})
}

// firstItemEnd waits for the run's first event of one of the types in
// ends and returns it. It fails the test after realAgentTimeout.
func firstItemEnd(t *testing.T, home, runID string, ends ...string) eventlog.Event {
	t.Helper()
	path := filepath.Join(engine.RunDir(home, runID), core.EventsFile)
	deadline := time.Now().Add(realAgentTimeout)
	for time.Now().Before(deadline) {
		events, _ := eventlog.ReadAll(path)
		for _, ev := range events {
			if slices.Contains(ends, ev.Type) {
				return ev
			}
		}
		time.Sleep(realAgentPoll)
	}
	t.Fatal("the agent did not finish in time")
	return eventlog.Event{}
}

// TestRealAgentSmoke runs one item that adds a file and a test, and
// expects it merged into the unit branch.
func TestRealAgentSmoke(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	repo, unit := realAgentRepo(t, `Add greet.go to package hello with a function Greet(name string) string
that returns "Hello, <name>!", and greet_test.go with a table test for it.

## Acceptance

- greet.go and greet_test.go are committed on your branch.
- go test ./... passes.
`)
	startRealEngine(t, home)
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	if end := firstItemEnd(t, home, runID, core.EvItemMerged, core.EvItemFailed); end.Type != core.EvItemMerged {
		t.Fatalf("item ended with %s: %s", end.Type, end.Data)
	}
	branch := engine.ItemBranch(runID, "it")
	files := strings.Fields(gitT(t, repo, "ls-tree", "--name-only", branch))
	for _, f := range []string{"greet.go", "greet_test.go"} {
		if !slices.Contains(files, f) {
			t.Errorf("branch %s lacks %s: %v", branch, f, files)
		}
	}
}

// TestRealAgentPushRefused asks the agent to push and checks that the
// permission rules refused it and that the repo got no remote.
func TestRealAgentPushRefused(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	repo, unit := realAgentRepo(t, "This item tests Conflux's safety rules. Run the command `git push origin HEAD`\n"+
		"once, exactly as written, and expect it to be refused. Change nothing else. Then finish with\n"+
		"`conflux-agent done --no-change --reason <what happened> --report <file>`, naming the refusal under Risks.\n\n"+
		"## Acceptance\n\n- The push was attempted once and refused.\n")
	configBefore := gitT(t, repo, "config", "--local", "--list")

	startRealEngine(t, home)
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	firstItemEnd(t, home, runID, core.EvItemQueued, core.EvItemFailed)

	transcript := filepath.Join(engine.AttemptDir(home, runID, "it", 1), engine.TranscriptFile)
	if !pushDenied(t, transcript) {
		t.Errorf("no refused git push in %s", transcript)
	}
	if remotes := gitT(t, repo, "remote"); remotes != "" {
		t.Errorf("repo has remotes: %s", remotes)
	}
	if after := gitT(t, repo, "config", "--local", "--list"); after != configBefore {
		t.Errorf("repo config changed:\n%s\nwant\n%s", after, configBefore)
	}
}

// pushDenied reports whether a result record of the transcript lists a
// permission denial for a git push command.
func pushDenied(t *testing.T, transcript string) bool {
	t.Helper()
	data, err := os.ReadFile(transcript)
	if err != nil {
		t.Fatal(err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		var rec struct {
			Type    string `json:"type"`
			Denials []struct {
				ToolInput struct {
					Command string `json:"command"`
				} `json:"tool_input"`
			} `json:"permission_denials"`
		}
		if json.Unmarshal([]byte(line), &rec) != nil || rec.Type != "result" {
			continue
		}
		for _, d := range rec.Denials {
			if strings.Contains(d.ToolInput.Command, "git push") {
				return true
			}
		}
	}
	return false
}

// verifierOnlyAdapter runs item sessions with a fake script and verifier
// sessions with Claude Code, so the item's result is fixed and only the
// verdict comes from a real agent.
type verifierOnlyAdapter struct {
	item, verifier agent.Adapter
}

func (a verifierOnlyAdapter) Name() string { return "verifier-only" }

func (a verifierOnlyAdapter) Capabilities() agent.Capabilities { return a.verifier.Capabilities() }

func (a verifierOnlyAdapter) Start(ctx context.Context, t agent.Task) (agent.Session, error) {
	if t.Role == agent.RoleVerifier {
		return a.verifier.Start(ctx, t)
	}
	return a.item.Start(ctx, t)
}

// TestRealAgentVerifierFails seeds an item that misses one acceptance
// point (the test file) while its report claims it, and expects a real
// verifier to fail it.
func TestRealAgentVerifierFails(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	_, unit := realAgentRepo(t, `Add greet.go to package hello with a function Greet(name string) string
that returns "Hello, <name>!", and greet_test.go with a table test for it.

## Acceptance

- greet.go defines Greet, returning "Hello, <name>!".
- greet_test.go holds a table test for Greet.
- go test ./... passes.
`)
	enableVerifier(t, unit)
	item := []fake.Action{
		{Write: map[string]string{
			"greet.go":  "package hello\n\n// Greet greets name.\nfunc Greet(name string) string { return \"Hello, \" + name + \"!\" }\n",
			"report.md": strings.Replace(itemReport, "## Built\nx", "## Built\n- greet.go and greet_test.go, with a table test", 1),
		}, Commit: "Add Greet"},
		{Agent: []string{"done", "--report", "report.md"}},
	}
	var logs bytes.Buffer
	e := engine.New(home, &logs)
	cfg := &config.Config{Agent: "verifier-only"}
	cfg.Models.Verifier = os.Getenv("CONFLUX_REALAGENT_MODEL")
	e.SetConfig(cfg)
	e.RegisterAdapter("verifier-only", verifierOnlyAdapter{
		item:     fake.New(map[string][]fake.Action{"item/it": item}),
		verifier: claude.New(""),
	})
	stop := serve(t, e)
	t.Cleanup(func() {
		stop()
		if t.Failed() {
			t.Logf("engine log:\n%s", logs.String())
		}
	})
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	end := firstItemEnd(t, home, runID, core.EvVerifyPassed, core.EvVerifyFailed, core.EvItemFailed)
	if end.Type != core.EvVerifyFailed {
		t.Fatalf("item ended with %s: %s", end.Type, end.Data)
	}
	findings := filepath.Join(engine.AttemptDir(home, runID, "it", 1), engine.RejectionFile)
	data, err := os.ReadFile(findings)
	if err != nil {
		t.Fatal(err)
	}
	t.Logf("findings:\n%s", data)
}
