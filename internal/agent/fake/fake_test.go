package fake

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gxmas/conflux/internal/agent"
	"github.com/gxmas/conflux/internal/agentcli"
)

// TestMain lets the test binary act as conflux-agent when run through a
// symlink of that name, so the fake's Agent action runs the real command
// (agentcli.Run) without building cmd/conflux.
func TestMain(m *testing.M) {
	if filepath.Base(os.Args[0]) == "conflux-agent" {
		os.Exit(agentcli.Run(os.Args[1:], os.Stdout, os.Stderr))
	}
	os.Exit(m.Run())
}

const report = `# Report

## Built
- hello.txt

## Decisions
none

## Deviations
none

## Left out
none

## Overlap
none

## Risks
none

## For review
none

## Owned files
none

## Tests
none
`

// fixture is a git worktree with a base commit, a bin folder holding a
// conflux-agent symlink to this test binary, and an attempt output folder.
type fixture struct {
	worktree, bin, out, base string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	f := &fixture{
		worktree: t.TempDir(),
		bin:      t.TempDir(),
		out:      filepath.Join(t.TempDir(), "items", "a", "attempt-1"),
	}
	gitT(t, f.worktree, "init", "-q")
	if err := os.WriteFile(filepath.Join(f.worktree, "README"), []byte("base\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	gitT(t, f.worktree, "add", "-A")
	gitT(t, f.worktree, "-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-q", "-m", "base")
	f.base = strings.TrimSpace(gitT(t, f.worktree, "rev-parse", "HEAD"))
	if err := os.WriteFile(filepath.Join(f.worktree, ".git", "info", "exclude"), []byte("report.md\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(self, filepath.Join(f.bin, "conflux-agent")); err != nil {
		t.Fatal(err)
	}
	return f
}

func (f *fixture) task() agent.Task {
	return agent.Task{
		Role:           agent.RoleItem,
		RunID:          "r1",
		ItemID:         "a",
		Worktree:       f.worktree,
		OutDir:         f.out,
		TranscriptPath: filepath.Join(filepath.Dir(f.out), "transcript.jsonl"),
		PathPrepend:    f.bin,
		Env: []string{
			"PATH=" + os.Getenv("PATH"),
			"HOME=" + os.Getenv("HOME"),
			agentcli.EnvOut + "=" + f.out,
			agentcli.EnvWorktree + "=" + f.worktree,
			agentcli.EnvBase + "=" + f.base,
		},
	}
}

func gitT(t *testing.T, dir string, args ...string) string {
	t.Helper()
	out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

// run starts the task, collects its events and waits for the exit.
func run(t *testing.T, a agent.Adapter, task agent.Task) ([]agent.Event, agent.Exit, error) {
	t.Helper()
	s, err := a.Start(context.Background(), task)
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	var events []agent.Event
	for e := range s.Events() {
		events = append(events, e)
	}
	exit, err := s.Wait()
	return events, exit, err
}

func kinds(events []agent.Event) string {
	var ks []string
	for _, e := range events {
		ks = append(ks, e.Kind)
	}
	return strings.Join(ks, ",")
}

func TestWriteCommitDone(t *testing.T) {
	f := newFixture(t)
	a := New(map[string][]Action{
		"a/1": {
			{Write: map[string]string{"hello.txt": "hello\n", "report.md": report}, Commit: "Add hello"},
			{Agent: []string{"done", "--report", "report.md"}},
		},
	})
	events, exit, err := run(t, a, f.task())
	if err != nil {
		t.Fatalf("Wait: %v (events %+v)", err, events)
	}
	if exit != (agent.Exit{Code: 0}) {
		t.Errorf("exit = %+v", exit)
	}
	if got, want := kinds(events), "write,commit,agent,exit"; got != want {
		t.Errorf("event kinds = %s, want %s", got, want)
	}
	data, err := os.ReadFile(filepath.Join(f.out, agentcli.OutcomeFile))
	if err != nil {
		t.Fatalf("outcome.json: %v (events %+v)", err, events)
	}
	var o agentcli.Outcome
	if err := json.Unmarshal(data, &o); err != nil || o.Kind != "done" {
		t.Errorf("outcome = %s (%v)", data, err)
	}
	if got := strings.TrimSpace(gitT(t, f.worktree, "log", "-1", "--format=%s")); got != "Add hello" {
		t.Errorf("last commit = %q", got)
	}
	tr, err := os.ReadFile(f.task().TranscriptPath)
	if err != nil || strings.Count(string(tr), "\n") != 4 {
		t.Errorf("transcript = %q (%v)", tr, err)
	}
}

func TestRefusalIsAnEventAndScriptGoesOn(t *testing.T) {
	f := newFixture(t)
	a := New(map[string][]Action{
		"item/a": {
			{Write: map[string]string{"report.md": report}},
			{Agent: []string{"done", "--report", "report.md"}}, // no commit yet: refused
			{Write: map[string]string{"x.txt": "x"}, Commit: "x"},
		},
	})
	events, exit, err := run(t, a, f.task())
	if err != nil || exit.Code != 0 {
		t.Fatalf("exit %+v, err %v", exit, err)
	}
	if !strings.Contains(events[1].Text, "exit 2") {
		t.Errorf("agent event = %q, want the refusal and exit 2", events[1].Text)
	}
	if _, err := os.Stat(filepath.Join(f.out, agentcli.OutcomeFile)); !os.IsNotExist(err) {
		t.Errorf("outcome.json should be absent: %v", err)
	}
	if got := strings.TrimSpace(gitT(t, f.worktree, "log", "-1", "--format=%s")); got != "x" {
		t.Errorf("last commit = %q; the script should go on after a refusal", got)
	}
}

func TestScriptKeys(t *testing.T) {
	f := newFixture(t)
	task := f.task()
	if got := Keys(task); strings.Join(got, " ") != "a/1 item/a" {
		t.Errorf("Keys = %v", got)
	}
	a := New(map[string][]Action{
		"a/1":    {{Exit: 3}},
		"item/a": {{Exit: 4}},
	})
	if _, exit, _ := run(t, a, task); exit.Code != 3 {
		t.Errorf("attempt key not preferred: exit %d", exit.Code)
	}
	task.OutDir = filepath.Join(filepath.Dir(f.out), "attempt-2")
	if _, exit, _ := run(t, a, task); exit.Code != 4 {
		t.Errorf("role key not used for attempt 2: exit %d", exit.Code)
	}
	task.Role = agent.RoleVerifier
	if _, err := a.Start(context.Background(), task); err == nil || !strings.Contains(err.Error(), "a/2 or verifier/a") {
		t.Errorf("missing script: err = %v", err)
	}
	task.OutDir = filepath.Join(task.OutDir, "verifier")
	if got := Keys(task); strings.Join(got, " ") != "verifier/a/2 verifier/a" {
		t.Errorf("Keys for an output folder inside an attempt folder = %v", got)
	}
}

func TestExitEndsScript(t *testing.T) {
	f := newFixture(t)
	a := New(map[string][]Action{"a/1": {
		{Write: map[string]string{"one": "1"}, Exit: 7},
		{Write: map[string]string{"two": "2"}},
	}})
	_, exit, err := run(t, a, f.task())
	if err != nil || exit.Code != 7 || exit.Interrupted {
		t.Errorf("exit %+v, err %v", exit, err)
	}
	if _, err := os.Stat(filepath.Join(f.worktree, "two")); !os.IsNotExist(err) {
		t.Errorf("action after Exit ran")
	}
}

func TestBadWritePathFails(t *testing.T) {
	f := newFixture(t)
	a := New(map[string][]Action{"a/1": {{Write: map[string]string{"../escape": "x"}}}})
	_, exit, err := run(t, a, f.task())
	if err == nil || exit.Code != 1 {
		t.Errorf("exit %+v, err %v; want an error", exit, err)
	}
}

func TestStop(t *testing.T) {
	script := []Action{
		{Sleep: 300 * time.Millisecond},
		{Write: map[string]string{"after": "x"}},
	}
	for _, tc := range []struct {
		name      string
		mode      agent.StopMode
		minLength time.Duration
	}{
		{"now", agent.StopNow, 0},
		{"graceful", agent.StopGraceful, 300 * time.Millisecond},
	} {
		t.Run(tc.name, func(t *testing.T) {
			f := newFixture(t)
			s, err := New(map[string][]Action{"a/1": script}).Start(context.Background(), f.task())
			if err != nil {
				t.Fatal(err)
			}
			start := time.Now()
			<-s.Events() // the sleep has started
			s.Stop(tc.mode)
			s.Stop(tc.mode) // a second Stop is harmless
			exit, err := s.Wait()
			if err != nil || !exit.Interrupted || exit.Code != InterruptedCode {
				t.Errorf("exit %+v, err %v", exit, err)
			}
			if d := time.Since(start); d < tc.minLength || (tc.mode == agent.StopNow && d > 250*time.Millisecond) {
				t.Errorf("stopped after %v", d)
			}
			if _, err := os.Stat(filepath.Join(f.worktree, "after")); !os.IsNotExist(err) {
				t.Errorf("an action ran after Stop")
			}
			s.Stop(agent.StopNow) // after the end too
		})
	}
}

func TestContextAndTimeLimit(t *testing.T) {
	f := newFixture(t)
	a := New(map[string][]Action{"a/1": {{Sleep: 5 * time.Second}}})

	ctx, cancel := context.WithCancel(context.Background())
	s, err := a.Start(ctx, f.task())
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	if exit, err := s.Wait(); err != nil || !exit.Interrupted {
		t.Errorf("cancelled: exit %+v, err %v", exit, err)
	}

	task := f.task()
	task.TimeLimit = 50 * time.Millisecond
	if _, exit, err := run(t, a, task); err != nil || !exit.Interrupted {
		t.Errorf("time limit: exit %+v, err %v", exit, err)
	}
}

func TestAgentEnvironment(t *testing.T) {
	f := newFixture(t)
	// A stand-in conflux-agent earlier on PATH than the real one records
	// its environment.
	stub := t.TempDir()
	dump := filepath.Join(t.TempDir(), "env")
	script := "#!/bin/sh\nenv > " + dump + "\n"
	if err := os.WriteFile(filepath.Join(stub, "conflux-agent"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	task := f.task()
	task.PathPrepend = stub + string(os.PathListSeparator) + f.bin
	task.Env = append(task.Env, "ONLY_IN_TASK=1")
	t.Setenv("ONLY_IN_PROCESS", "1")
	if _, exit, err := run(t, New(map[string][]Action{"a/1": {{Agent: []string{"done"}}}}), task); err != nil || exit.Code != 0 {
		t.Fatalf("exit %+v, err %v", exit, err)
	}
	data, err := os.ReadFile(dump)
	if err != nil {
		t.Fatal(err)
	}
	env := string(data)
	if !strings.Contains(env, "\nPATH="+stub+string(os.PathListSeparator)+f.bin+string(os.PathListSeparator)) &&
		!strings.HasPrefix(env, "PATH="+stub) {
		t.Errorf("PATH does not start with PathPrepend:\n%s", env)
	}
	if !strings.Contains(env, "ONLY_IN_TASK=1") || strings.Contains(env, "ONLY_IN_PROCESS") {
		t.Errorf("environment is not the task's:\n%s", env)
	}
}

func TestCapabilitiesAndName(t *testing.T) {
	a := New(nil)
	if a.Name() != "fake" {
		t.Errorf("Name = %q", a.Name())
	}
	if c := a.Capabilities(); c.Resume || c.CostReport || c.NativeSandbox {
		t.Errorf("Capabilities = %+v", c)
	}
}
