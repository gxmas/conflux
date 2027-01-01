package engine_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/gxmas/conflux/internal/agent/fake"
	"github.com/gxmas/conflux/internal/config"
	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/engine"
	"github.com/gxmas/conflux/internal/eventlog"
	"github.com/gxmas/conflux/internal/rpc"
)

// engineProcEnv names the engineProc file of the test binary started as an
// engine by crashEngine.
const engineProcEnv = "CONFLUX_TEST_ENGINE"

// agentHead is how long each item agent of the crash tests sleeps before it
// works, so an engine killed at "item.running" dies before the agent
// changes anything.
const agentHead = 200 * time.Millisecond

// engineProc describes the engine runEngineProc runs.
type engineProc struct {
	Home    string                   `json:"home"`
	Scripts map[string][]fake.Action `json:"scripts"`
}

// runEngineProc runs an engine for the engineProc in file spec, with the
// fake adapter, until SIGINT or SIGTERM (or the fault hook ends the
// process), and returns the exit code.
func runEngineProc(spec string) int {
	data, err := os.ReadFile(spec)
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	var p engineProc
	if err := json.Unmarshal(data, &p); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	e := engine.New(p.Home, os.Stderr)
	e.SetConfig(&config.Config{Agent: fake.Name})
	e.RegisterAdapter(fake.Name, fake.New(p.Scripts))
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	if err := e.ListenAndServe(ctx); err != nil {
		fmt.Fprintln(os.Stderr, err)
		return 1
	}
	return 0
}

// crashEngine runs the test binary as an engine with the fault hook set to
// point, starts the unit folder on it, waits for the engine to exit with
// engine.FaultExitCode and returns the run's ID.
func crashEngine(t *testing.T, home, unit, point string, scripts map[string][]fake.Action) string {
	t.Helper()
	spec := filepath.Join(t.TempDir(), "engine.json")
	data, err := json.Marshal(engineProc{Home: home, Scripts: scripts})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(spec, data, 0o600); err != nil {
		t.Fatal(err)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(context.Background(), waitTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, exe)
	cmd.Env = append(os.Environ(), engineProcEnv+"="+spec, engine.FaultEnv+"="+point)
	var logs bytes.Buffer
	cmd.Stdout, cmd.Stderr = &logs, &logs
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	for {
		c, err := rpc.Dial(home, false)
		if err == nil {
			c.Close()
			break
		}
		if ctx.Err() != nil {
			t.Fatalf("crash engine never listened: %v\n%s", err, logs.String())
		}
		time.Sleep(pollInterval)
	}
	// The fault may end the engine before it replies.
	callStart(t, home, unit)
	var exit *exec.ExitError
	if err := cmd.Wait(); !errors.As(err, &exit) || exit.ExitCode() != engine.FaultExitCode {
		t.Fatalf("crash engine at %s ended with %v, want exit code %d\n%s", point, err, engine.FaultExitCode, logs.String())
	}
	ids, err := engine.ListRuns(home)
	if err != nil || len(ids) != 1 {
		t.Fatalf("runs after the crash: %v, %v", ids, err)
	}
	return ids[0]
}

// crashUnit makes a repo and a unit with independent items a and b, and
// their scripts. Batching is off, so each item merges in its own batch.
func crashUnit(t *testing.T) (repo, unit string, scripts map[string][]fake.Action) {
	t.Helper()
	repo = newRepo(t, true)
	unit = newUnit(t, "demo", map[string]string{"app": repo}, map[string]string{"a": "app", "b": "app"})
	turnBatchingOff(t, unit)
	scripts = map[string][]fake.Action{}
	for _, id := range []string{"a", "b"} {
		scripts[id+"/1"] = append([]fake.Action{{Sleep: agentHead}}, doneScript(id+".txt")...)
	}
	return repo, unit, scripts
}

// checkRecovered checks a run of crashUnit that completed: each item
// merged once on the unit branch with attempt 1, interrupted[item]
// restarts and its worktree removed, and wantCandidates merge.candidate
// events.
func checkRecovered(t *testing.T, home, repo, runID string, events []eventlog.Event, interrupted map[string]int, wantCandidates int) {
	t.Helper()
	var merges []string
	for _, subject := range strings.Split(gitT(t, repo, "log", "--first-parent", "--format=%s", "main..conflux/demo"), "\n") {
		if strings.HasPrefix(subject, "Merge ") {
			merges = append(merges, subject)
		}
	}
	if len(merges) != 2 || merges[0] == merges[1] {
		t.Errorf("merge commits on the unit branch %q, want one per item", merges)
	}
	u, err := engine.ReadUnit(engine.RunDir(home, runID))
	if err != nil {
		t.Fatal(err)
	}
	s, err := core.Replay(runID, u, events)
	if err != nil {
		t.Fatal(err)
	}
	candidates := 0
	for _, ev := range events {
		if ev.Type == core.EvMergeCandidate {
			candidates++
		}
	}
	if candidates != wantCandidates {
		t.Errorf("%d merge.candidate events, want %d:\n%v", candidates, wantCandidates, eventTypes(events))
	}
	for _, id := range []string{"a", "b"} {
		st := s.Items[id]
		if st.State != core.ItemMerged || st.Attempt != 1 || st.Interrupted != interrupted[id] {
			t.Errorf("item %s: %s, attempt %d, interrupted %d; want merged, attempt 1, interrupted %d",
				id, st.State, st.Attempt, st.Interrupted, interrupted[id])
		}
		waitGone(t, filepath.Join(home, engine.WorktreesDir, runID, "app", id))
	}
}

// waitGone polls until path no longer exists. A merged item's worktree is
// removed after item.merged is recorded, so after unit.complete too.
func waitGone(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(waitTimeout)
	for {
		_, err := os.Stat(path)
		if os.IsNotExist(err) {
			return
		}
		if time.Now().After(deadline) {
			t.Errorf("%s still there (%v)", path, err)
			return
		}
		time.Sleep(pollInterval)
	}
}

// TestCrashRecovery kills the engine at each fault point, starts a new one
// on the same home and checks that the unit completes with each item
// merged once and the right attempt counts.
func TestCrashRecovery(t *testing.T) {
	cases := []struct {
		point          string
		interrupted    map[string]int
		wantCandidates int
	}{
		// Item a (first by ID) is running when the engine dies; it
		// restarts in its worktree with the same attempt.
		{engine.FaultItemRunning, map[string]int{"a": 1}, 2},
		// The unit branch is still at the old commit: the item goes back
		// to the queue and is merged again.
		{engine.FaultMergeAfterCandidate, nil, 3},
		// The unit branch is at the candidate: the item is marked merged.
		{engine.FaultMergeAfterUpdateRef, nil, 2},
		// a's worktree exists with no item.started: it is reused.
		{engine.FaultWorktreeAfterAdd, nil, 2},
	}
	for _, c := range cases {
		t.Run(c.point, func(t *testing.T) {
			isolateGit(t)
			home := shortHome(t)
			repo, unit, scripts := crashUnit(t)
			runID := crashEngine(t, home, unit, c.point, scripts)

			startEngine(t, home, scripts)
			events := waitEvent(t, home, runID, core.EvUnitComplete)
			checkRecovered(t, home, repo, runID, events, c.interrupted, c.wantCandidates)
		})
	}
}

// TestCrashWorktreeMissing: the worktree of a running item is deleted
// while the engine is down; the item restarts from the unit branch.
func TestCrashWorktreeMissing(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	repo, unit, scripts := crashUnit(t)
	runID := crashEngine(t, home, unit, engine.FaultItemRunning, scripts)
	if err := os.RemoveAll(filepath.Join(home, engine.WorktreesDir, runID, "app", "a")); err != nil {
		t.Fatal(err)
	}

	startEngine(t, home, scripts)
	events := waitEvent(t, home, runID, core.EvUnitComplete)
	checkRecovered(t, home, repo, runID, events, map[string]int{"a": 1}, 2)
}

// TestCrashMergeBranchMoved: the unit branch moves while the engine is
// down after merge.candidate; the restarted engine asks the human, and
// "merge again" merges the item on the moved branch.
func TestCrashMergeBranchMoved(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	repo, unit, scripts := crashUnit(t)
	runID := crashEngine(t, home, unit, engine.FaultMergeAfterCandidate, scripts)
	tip := gitT(t, repo, "rev-parse", "conflux/demo")
	human := gitT(t, repo, "commit-tree", "-p", tip, "-m", "Human commit", tip+"^{tree}")
	gitT(t, repo, "update-ref", "refs/heads/conflux/demo", human)

	e := startEngine(t, home, scripts)
	events := waitEvent(t, home, runID, core.EvQuestionAsked)
	var q core.QuestionAskedData
	for _, ev := range events {
		if ev.Type == core.EvQuestionAsked {
			if err := json.Unmarshal(ev.Data, &q); err != nil {
				t.Fatal(err)
			}
		}
	}
	if q.Recommendation == "" || !strings.Contains(q.Text, human) {
		t.Fatalf("question %+v", q)
	}
	if got, err := e.Answer(runID, q.ID, q.Recommendation, ""); err != nil || !got.Accepted {
		t.Fatalf("answer: %+v, %v", got, err)
	}
	events = waitEvent(t, home, runID, core.EvUnitComplete)
	checkRecovered(t, home, repo, runID, events, nil, 3)
	if got := gitT(t, repo, "log", "--format=%s", "--grep=^Human commit$", "conflux/demo"); got != "Human commit" {
		t.Errorf("human commit on the unit branch: %q", got)
	}
}

// TestRestartRerunsCutShortChecks: the engine stops while item a's checks
// run, so a stays verifying; the next engine runs the checks again and the
// unit completes.
func TestRestartRerunsCutShortChecks(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	repo := newRepo(t, true)
	unit := newUnit(t, "demo", map[string]string{"app": repo}, map[string]string{"a": "app"})
	setChecks(t, unit, "a", "sleep 1")
	scripts := map[string][]fake.Action{"a/1": writeA("a\n")}

	first := engine.New(home, nil)
	first.SetConfig(&config.Config{Agent: fake.Name})
	first.RegisterAdapter(fake.Name, fake.New(scripts))
	stop := serve(t, first)
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	waitEvent(t, home, runID, core.EvCheckStarted)
	stop()

	startEngine(t, home, scripts)
	events := waitEvent(t, home, runID, core.EvUnitComplete)
	starts := 0
	for _, ev := range events {
		if ev.Item == "a" && ev.Type == core.EvItemStarted {
			starts++
		}
	}
	if starts != 1 {
		t.Errorf("a started %d times, want 1", starts)
	}
	kinds := checkKinds(t, events, "a")
	runs := 0
	for _, k := range kinds {
		if k == core.CheckItem {
			runs++
		}
	}
	// Twice while verifying (cut short, then again), once on the merge
	// candidate.
	if runs != 3 {
		t.Errorf("a's checks ran %d times, want 3: %v", runs, kinds)
	}
}

// TestPauseNowSurvivesRestart: the engine stops while the run is paused
// with "pause now"; the next engine keeps item a stopped until resume, then
// restarts it with the same attempt and the unit completes.
func TestPauseNowSurvivesRestart(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	repo := newRepo(t, true)
	unit := newUnit(t, "demo", map[string]string{"app": repo}, map[string]string{"a": "app"})
	scripts := map[string][]fake.Action{"a/1": sleepThenDone("a.txt")}

	first := engine.New(home, nil)
	first.SetConfig(&config.Config{Agent: fake.Name})
	first.RegisterAdapter(fake.Name, fake.New(scripts))
	stop := serve(t, first)
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	waitEvent(t, home, runID, core.EvItemStarted)
	if err := first.Pause(runID, true); err != nil {
		t.Fatal(err)
	}
	stop()

	e := startEngine(t, home, scripts)
	time.Sleep(controlSleep)
	if got := runState(t, home, runID); got != string(core.UnitPaused) {
		t.Fatalf("run state %q after restart, want paused", got)
	}
	if err := e.Resume(runID); err != nil {
		t.Fatal(err)
	}
	events := waitEvent(t, home, runID, core.EvUnitComplete)
	if n := countEvents(events, core.EvItemStarted, "a"); n != 2 {
		t.Errorf("a started %d times, want 2 (the start and the restart on resume):\n%v", n, eventTypes(events))
	}
}
