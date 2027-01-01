package engine_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gxmas/conflux/internal/agent/fake"
	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/engine"
	"github.com/gxmas/conflux/internal/eventlog"
	"github.com/gxmas/conflux/internal/rpc"
)

// controlSleep is how long the controlled items' agents sleep before they
// finish: long enough for the test to pause them first.
const controlSleep = time.Second

// sleepThenDone sleeps controlSleep, then commits file and reports done.
func sleepThenDone(file string) []fake.Action {
	return append([]fake.Action{{Sleep: controlSleep}}, doneScript(file)...)
}

// callControl sends a control command (pause, resume, cancel, clean) to
// the engine in home.
func callControl(t *testing.T, home, cmd string, args any) error {
	t.Helper()
	c, err := rpc.Dial(home, false)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	return c.Call(cmd, args, nil)
}

// runState returns the run's unit state from its status.
func runState(t *testing.T, home, runID string) string {
	t.Helper()
	st, err := engine.ReadStatus(home, runID)
	if err != nil || len(st.Runs) != 1 {
		t.Fatalf("status of %s: %v %+v", runID, err, st)
	}
	return st.Runs[0].State
}

func countEvents(events []eventlog.Event, typ, item string) int {
	n := 0
	for _, ev := range events {
		if ev.Type == typ && ev.Item == item {
			n++
		}
	}
	return n
}

// TestPauseLetsRunningItemFinish pauses while a runs: a finishes and waits
// in the queue, it is not merged and b, which depends on it, doesn't
// start. Resume completes the unit.
func TestPauseLetsRunningItemFinish(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	repo := newRepo(t, true)
	unit := newUnit(t, "demo", map[string]string{"app": repo}, map[string]string{"a": "app", "b": "app"})
	setDeps(t, unit, "b", "a")
	e := startEngine(t, home, map[string][]fake.Action{
		"a/1": sleepThenDone("a.txt"),
		"b/1": doneScript("b.txt"),
	})
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	waitEvent(t, home, runID, core.EvItemStarted)
	if err := callControl(t, home, rpc.CmdPause, engine.PauseArgs{RunID: runID}); err != nil {
		t.Fatal(err)
	}
	waitEvent(t, home, runID, core.EvItemQueued)
	// A second pause is refused; it also waits for the scheduling that
	// followed item.queued, which holds the same lock.
	if err := e.Pause(runID, false); err == nil {
		t.Error("second pause accepted")
	}
	waitStates(t, home, runID, map[string]string{"a": "queued", "b": "blocked"})
	if got := runState(t, home, runID); got != string(core.UnitPaused) {
		t.Errorf("run state %q, want paused", got)
	}

	if err := callControl(t, home, rpc.CmdResume, engine.RunArgs{RunID: runID}); err != nil {
		t.Fatal(err)
	}
	events := waitEvent(t, home, runID, core.EvUnitComplete)
	if n := countEvents(events, core.EvItemStarted, "a"); n != 1 {
		t.Errorf("a started %d times, want 1:\n%v", n, eventTypes(events))
	}
	if err := callControl(t, home, rpc.CmdResume, engine.RunArgs{RunID: runID}); err == nil {
		t.Error("resume of a complete run accepted")
	}
}

// TestPauseNowAndResume stops a's session with pause --now: a stays
// running in its worktree and doesn't finish. Resume restarts the same
// attempt in the same worktree and the unit completes.
func TestPauseNowAndResume(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	repo := newRepo(t, true)
	unit := newUnit(t, "demo", map[string]string{"app": repo}, map[string]string{"a": "app"})
	startEngine(t, home, map[string][]fake.Action{"a/1": sleepThenDone("a.txt")})
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	waitEvent(t, home, runID, core.EvItemStarted)
	if err := callControl(t, home, rpc.CmdPause, engine.PauseArgs{RunID: runID, Now: true}); err != nil {
		t.Fatal(err)
	}
	// Past the time the session would have finished on its own.
	time.Sleep(2 * controlSleep)
	events, err := eventlog.ReadAll(filepath.Join(engine.RunDir(home, runID), core.EventsFile))
	if err != nil {
		t.Fatal(err)
	}
	if n := countEvents(events, core.EvItemFinished, "a") + countEvents(events, core.EvItemFailed, "a"); n != 0 {
		t.Fatalf("a ended while paused now:\n%v", eventTypes(events))
	}
	waitStates(t, home, runID, map[string]string{"a": "running"})
	if got := runState(t, home, runID); got != string(core.UnitPaused) {
		t.Errorf("run state %q, want paused", got)
	}

	if err := callControl(t, home, rpc.CmdResume, engine.RunArgs{RunID: runID}); err != nil {
		t.Fatal(err)
	}
	events = waitEvent(t, home, runID, core.EvUnitComplete)
	var starts []core.ItemStartedData
	for _, ev := range events {
		if ev.Type == core.EvItemStarted {
			var d core.ItemStartedData
			if err := json.Unmarshal(ev.Data, &d); err != nil {
				t.Fatal(err)
			}
			starts = append(starts, d)
		}
	}
	if len(starts) != 2 || starts[1].Attempt != 1 || starts[1].Worktree != starts[0].Worktree {
		t.Errorf("starts of a %+v, want attempt 1 twice in one worktree", starts)
	}
}

// TestCancelThenClean cancels a run with two running items: branches and
// worktrees stay. Clean refuses the run while active, then removes its
// worktrees and run directory and nothing of another run in the same
// repo; the branches stay.
func TestCancelThenClean(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	repo := newRepo(t, true)
	other := newUnit(t, "other", map[string]string{"app": repo}, map[string]string{"x": "app"})
	unit := newUnit(t, "demo", map[string]string{"app": repo}, map[string]string{"a": "app", "b": "app"})
	sleepy := []fake.Action{{Sleep: longSleep}}
	startEngine(t, home, map[string][]fake.Action{"x/1": doneScript("x.txt"), "a/1": sleepy, "b/1": sleepy})

	otherID, err := callStart(t, home, other)
	if err != nil {
		t.Fatal(err)
	}
	waitEvent(t, home, otherID, core.EvUnitComplete)
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	waitStates(t, home, runID, map[string]string{"a": "running", "b": "running"})

	if err := callControl(t, home, rpc.CmdClean, engine.RunArgs{RunID: runID}); err == nil || !strings.Contains(err.Error(), "active") {
		t.Fatalf("clean of an active run: %v", err)
	}
	if err := callControl(t, home, rpc.CmdCancel, engine.RunArgs{RunID: runID}); err != nil {
		t.Fatal(err)
	}
	if got := runState(t, home, runID); got != string(core.UnitCancelled) {
		t.Errorf("run state %q, want cancelled", got)
	}
	if err := callControl(t, home, rpc.CmdResume, engine.RunArgs{RunID: runID}); err == nil || !strings.Contains(err.Error(), engine.ErrRunNotActive.Error()) {
		t.Errorf("resume of a cancelled run: %v", err)
	}

	branches := []string{"conflux/demo", engine.ItemBranch(runID, "a"), engine.ItemBranch(runID, "b")}
	runWorktrees := filepath.Join(home, engine.WorktreesDir, runID)
	for _, b := range branches {
		gitT(t, repo, "rev-parse", "--verify", "refs/heads/"+b)
	}
	for _, name := range []string{"a", "b", engine.IntegratorDir} {
		if _, err := os.Stat(filepath.Join(runWorktrees, "app", name)); err != nil {
			t.Errorf("worktree %s after cancel: %v", name, err)
		}
	}

	if err := callControl(t, home, rpc.CmdClean, engine.RunArgs{RunID: runID}); err != nil {
		t.Fatal(err)
	}
	for _, gone := range []string{runWorktrees, engine.RunDir(home, runID)} {
		if _, err := os.Stat(gone); !os.IsNotExist(err) {
			t.Errorf("%s after clean: %v", gone, err)
		}
	}
	if list := gitT(t, repo, "worktree", "list"); strings.Contains(list, runID) {
		t.Errorf("worktrees of the cleaned run still registered:\n%s", list)
	}
	for _, b := range branches {
		gitT(t, repo, "rev-parse", "--verify", "refs/heads/"+b)
	}
	for _, kept := range []string{engine.RunDir(home, otherID), filepath.Join(home, engine.WorktreesDir, otherID, "app", engine.IntegratorDir)} {
		if _, err := os.Stat(kept); err != nil {
			t.Errorf("other run's %s: %v", kept, err)
		}
	}
	if ids, err := engine.ListRuns(home); err != nil || !slices.Equal(ids, []string{otherID}) {
		t.Errorf("runs after clean %v (%v), want %v", ids, err, []string{otherID})
	}
}

// TestPausedFailureRetriesOnResume: a's first attempt fails (no outcome)
// while the run is paused; its next attempt doesn't start until resume,
// then the unit completes.
func TestPausedFailureRetriesOnResume(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	repo := newRepo(t, true)
	unit := newUnit(t, "demo", map[string]string{"app": repo}, map[string]string{"a": "app"})
	startEngine(t, home, map[string][]fake.Action{
		"a/1": {{Sleep: controlSleep}},
		"a/2": doneScript("a.txt"),
	})
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	waitEvent(t, home, runID, core.EvItemStarted)
	if err := callControl(t, home, rpc.CmdPause, engine.PauseArgs{RunID: runID}); err != nil {
		t.Fatal(err)
	}
	waitEvent(t, home, runID, core.EvItemFailed)
	time.Sleep(controlSleep)
	events, err := eventlog.ReadAll(filepath.Join(engine.RunDir(home, runID), core.EventsFile))
	if err != nil {
		t.Fatal(err)
	}
	if n := countEvents(events, core.EvItemStarted, "a"); n != 1 {
		t.Fatalf("a started %d times while paused, want 1:\n%v", n, eventTypes(events))
	}

	if err := callControl(t, home, rpc.CmdResume, engine.RunArgs{RunID: runID}); err != nil {
		t.Fatal(err)
	}
	events = waitEvent(t, home, runID, core.EvUnitComplete)
	if n := countEvents(events, core.EvItemStarted, "a"); n != 2 {
		t.Errorf("a started %d times, want 2:\n%v", n, eventTypes(events))
	}
}
