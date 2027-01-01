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
	"github.com/gxmas/conflux/internal/config"
	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/engine"
	"github.com/gxmas/conflux/internal/eventlog"
	"github.com/gxmas/conflux/internal/rpc"
)

// verdictScript is a verifier that writes findings and gives verdict.
func verdictScript(verdict, findings string) []fake.Action {
	return []fake.Action{
		{Write: map[string]string{"findings.md": findings}},
		{Agent: []string{"verdict", verdict, "--findings", "findings.md"}},
	}
}

// verifyEvents lists, in order, the verify.* and item.started/queued
// events of item.
func verifyEvents(events []eventlog.Event, item string) []string {
	var out []string
	for _, ev := range events {
		if ev.Item != item {
			continue
		}
		switch ev.Type {
		case core.EvItemStarted, core.EvVerifyStarted, core.EvVerifyPassed, core.EvVerifyFailed, core.EvItemQueued:
			out = append(out, ev.Type)
		}
	}
	return out
}

// verifyFailed returns the data of the first verify.failed of item.
func verifyFailed(t *testing.T, events []eventlog.Event, item string) core.VerifyFailedData {
	t.Helper()
	for _, ev := range events {
		if ev.Type == core.EvVerifyFailed && ev.Item == item {
			var d core.VerifyFailedData
			if err := json.Unmarshal(ev.Data, &d); err != nil {
				t.Fatal(err)
			}
			return d
		}
	}
	t.Fatalf("no verify.failed for %s:\n%v", item, eventTypes(events))
	return core.VerifyFailedData{}
}

// readFile returns the content of path.
func readFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// verifierUnit is a one-item unit, item a in repo app, with the verifier
// on.
func verifierUnit(t *testing.T) (repo, unit string) {
	t.Helper()
	repo = newRepo(t, true)
	unit = newUnit(t, "demo", map[string]string{"app": repo}, map[string]string{"a": "app"})
	enableVerifier(t, unit)
	return repo, unit
}

// TestVerifierPass: a's checks pass, the verifier gets the spec, the diff
// and the report in a worktree at a's commit, passes a, and a merges. The
// verifier worktree is gone afterwards.
func TestVerifierPass(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	_, unit := verifierUnit(t)
	startEngine(t, home, map[string][]fake.Action{
		"a/1":        writeA("a\n"),
		"verifier/a": verdictScript("pass", "- done: met\n"),
	})
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	events := waitEvent(t, home, runID, core.EvUnitComplete)

	want := []string{core.EvItemStarted, core.EvVerifyStarted, core.EvVerifyPassed, core.EvItemQueued}
	if got := verifyEvents(events, "a"); !slices.Equal(got, want) {
		t.Errorf("events of a %v, want %v", got, want)
	}
	out := filepath.Join(engine.AttemptDir(home, runID, "a", 1), engine.VerifierDir)
	p := readFile(t, filepath.Join(out, engine.PromptFile))
	for _, s := range []string{"Do a.", "+++ b/a.txt", "## Built", "passed"} {
		if !strings.Contains(p, s) {
			t.Errorf("verifier prompt lacks %q:\n%s", s, p)
		}
	}
	if s := readFile(t, filepath.Join(out, engine.SystemFile)); !strings.Contains(s, "Your role: verifier") {
		t.Errorf("verifier system file:\n%s", s)
	}
	entries, err := os.ReadDir(filepath.Join(home, engine.WorktreesDir, runID, "app"))
	if err != nil {
		t.Fatal(err)
	}
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "_verify") {
			t.Errorf("verifier worktree %s left behind", e.Name())
		}
	}
}

// TestVerifierFailRetries: the verifier fails attempt 1; a gets attempt 2
// with the findings in its prompt, the verifier passes it and it merges.
func TestVerifierFailRetries(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	_, unit := verifierUnit(t)
	startEngine(t, home, map[string][]fake.Action{
		"a/1":          writeA("a\n"),
		"a/2":          writeA("a, fixed\n"),
		"verifier/a/1": verdictScript("fail", "- done: not met, a.txt lacks the fix\n"),
		"verifier/a/2": verdictScript("pass", "- done: met\n"),
	})
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	events := waitEvent(t, home, runID, core.EvUnitComplete)

	want := []string{
		core.EvItemStarted, core.EvVerifyStarted, core.EvVerifyFailed,
		core.EvItemStarted, core.EvVerifyStarted, core.EvVerifyPassed, core.EvItemQueued,
	}
	if got := verifyEvents(events, "a"); !slices.Equal(got, want) {
		t.Errorf("events of a %v, want %v", got, want)
	}
	failed := verifyFailed(t, events, "a")
	if want := filepath.Join(engine.AttemptDir(home, runID, "a", 1), engine.RejectionFile); failed.Findings != want {
		t.Errorf("verify.failed findings %q, want %q", failed.Findings, want)
	}
	p := readFile(t, filepath.Join(engine.AttemptDir(home, runID, "a", 2), engine.PromptFile))
	for _, s := range []string{"Attempt 2 of 3", "#### Verifier findings", "a.txt lacks the fix", "### The previous report"} {
		if !strings.Contains(p, s) {
			t.Errorf("attempt 2 prompt lacks %q:\n%s", s, p)
		}
	}
}

// TestVerifierNoVerdict: a verifier that exits without a verdict fails the
// attempt; the next prompt says so.
func TestVerifierNoVerdict(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	_, unit := verifierUnit(t)
	startEngine(t, home, map[string][]fake.Action{
		"a/1":          writeA("a\n"),
		"a/2":          writeA("a again\n"),
		"verifier/a/1": {{Exit: 3}},
		"verifier/a/2": verdictScript("pass", "- done: met\n"),
	})
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	events := waitEvent(t, home, runID, core.EvUnitComplete)

	verifyFailed(t, events, "a")
	p := readFile(t, filepath.Join(engine.AttemptDir(home, runID, "a", 2), engine.PromptFile))
	if !strings.Contains(p, "without a verdict (agent exited with code 3)") {
		t.Errorf("attempt 2 prompt lacks the missing verdict:\n%s", p)
	}
}

// TestVerifierDisabled: with verifier: false, a goes from its checks
// straight to the queue; no verifier script exists, so starting one would
// fail the attempt.
func TestVerifierDisabled(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	repo := newRepo(t, true)
	unit := newUnit(t, "demo", map[string]string{"app": repo}, map[string]string{"a": "app"})
	startEngine(t, home, map[string][]fake.Action{"a/1": writeA("a\n")})
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	events := waitEvent(t, home, runID, core.EvUnitComplete)

	want := []string{core.EvItemStarted, core.EvItemQueued}
	if got := verifyEvents(events, "a"); !slices.Equal(got, want) {
		t.Errorf("events of a %v, want %v", got, want)
	}
}

// TestPauseNowStopsVerifier: pause --now stops a's verifier; a stays
// verifying and resume verifies it again.
func TestPauseNowStopsVerifier(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	_, unit := verifierUnit(t)
	startEngine(t, home, map[string][]fake.Action{
		"a/1":        writeA("a\n"),
		"verifier/a": append([]fake.Action{{Sleep: controlSleep}}, verdictScript("pass", "- done: met\n")...),
	})
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	waitEvent(t, home, runID, core.EvVerifyStarted)
	if err := callControl(t, home, rpc.CmdPause, engine.PauseArgs{RunID: runID, Now: true}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * controlSleep)
	waitStates(t, home, runID, map[string]string{"a": "verifying"})

	if err := callControl(t, home, rpc.CmdResume, engine.RunArgs{RunID: runID}); err != nil {
		t.Fatal(err)
	}
	events := waitEvent(t, home, runID, core.EvUnitComplete)
	want := []string{core.EvItemStarted, core.EvVerifyStarted, core.EvVerifyStarted, core.EvVerifyPassed, core.EvItemQueued}
	if got := verifyEvents(events, "a"); !slices.Equal(got, want) {
		t.Errorf("events of a %v, want %v", got, want)
	}
}

// TestRestartRerunsCutShortVerifier: the engine stops while a's verifier
// runs; the next engine runs a's checks and verifier again and the unit
// completes with a on its first attempt.
func TestRestartRerunsCutShortVerifier(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	_, unit := verifierUnit(t)

	first := engine.New(home, nil)
	first.SetConfig(&config.Config{Agent: fake.Name})
	first.RegisterAdapter(fake.Name, fake.New(map[string][]fake.Action{
		"a/1":        writeA("a\n"),
		"verifier/a": {{Sleep: longSleep}},
	}))
	stop := serve(t, first)
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	waitEvent(t, home, runID, core.EvVerifyStarted)
	stop()

	startEngine(t, home, map[string][]fake.Action{"verifier/a": verdictScript("pass", "- done: met\n")})
	events := waitEvent(t, home, runID, core.EvUnitComplete)
	want := []string{core.EvItemStarted, core.EvVerifyStarted, core.EvVerifyStarted, core.EvVerifyPassed, core.EvItemQueued}
	if got := verifyEvents(events, "a"); !slices.Equal(got, want) {
		t.Errorf("events of a %v, want %v", got, want)
	}
}

// TestVerifierCostCounted: the verifier session's cost is added to the
// run's cost, with the item's own session's.
func TestVerifierCostCounted(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	_, unit := verifierUnit(t)
	e := startEngine(t, home, nil)
	e.RegisterAdapter(fake.Name, &costly{
		Adapter: fake.New(map[string][]fake.Action{
			"a/1":        writeA("a\n"),
			"verifier/a": verdictScript("pass", "- done: met\n"),
		}),
		costUSD: 2,
	})
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	events := waitEvent(t, home, runID, core.EvUnitComplete)
	if got := countEvents(events, core.EvCostSpent, "a"); got != 2 {
		t.Errorf("cost.spent events %d, want 2 (item and verifier)", got)
	}
}
