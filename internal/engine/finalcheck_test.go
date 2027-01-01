package engine_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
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

// reviewScript is an owned-file review session that writes files in the
// integrator worktree, an untracked report among them, and finishes.
func reviewScript(files map[string]string) []fake.Action {
	if files == nil {
		files = map[string]string{}
	}
	files["review-report.md"] = itemReport
	return []fake.Action{
		{Write: files},
		{Agent: []string{"done", "--report", "review-report.md"}},
	}
}

// setFinalCheck gives the unit folder's UNIT.md the final_check command.
func setFinalCheck(t *testing.T, unit, command string) {
	t.Helper()
	path := filepath.Join(unit, "UNIT.md")
	doc, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	out := strings.Replace(string(doc), verifierOff, verifierOff+"  final_check: "+command+"\n", 1)
	if err := os.WriteFile(path, []byte(out), 0o644); err != nil {
		t.Fatal(err)
	}
}

// reviewOut is the output folder of run runID's k-th review session of
// repo.
func reviewOut(home, runID, repo string, k int) string {
	return filepath.Join(engine.RunDir(home, runID), engine.FinalCheckDir, repo, fmt.Sprintf("review-%d", k))
}

// waitFile waits until path exists.
func waitFile(t *testing.T, path string) {
	t.Helper()
	deadline := time.Now().Add(waitTimeout)
	for time.Now().Before(deadline) {
		if _, err := os.Stat(path); err == nil {
			return
		}
		time.Sleep(pollInterval)
	}
	t.Fatalf("%s never appeared", path)
}

// readEvents returns run runID's events.
func readEvents(t *testing.T, home, runID string) []eventlog.Event {
	t.Helper()
	events, err := eventlog.ReadAll(filepath.Join(engine.RunDir(home, runID), core.EventsFile))
	if err != nil {
		t.Fatal(err)
	}
	return events
}

// reviewUnit makes a repo whose profile owns CHANGELOG.md and a unit with
// item a, which adds a.go with a "for now" comment and a changelog entry.
func reviewUnit(t *testing.T) (repo, unit string, scripts map[string][]fake.Action) {
	t.Helper()
	repo = newRepo(t, true)
	setProfile(t, repo, changelogProfile)
	commitFile(t, repo, "CHANGELOG.md", baseChangelog)
	unit = newUnit(t, "demo", map[string]string{"app": repo}, map[string]string{"a": "app"})
	scripts = map[string][]fake.Action{
		"a/1": ownedAttempt(map[string]string{"a.go": "// Keep it in memory for now.\nvar x int\n"},
			"### CHANGELOG.md\n\n#### Added\n\n- Thing a"),
	}
	return repo, unit, scripts
}

// TestFinalCheckReviewCommitted: the review is shown the changed owned
// file and the "for now" line, rewrites both, and the engine commits its
// fix on the unit branch; then the final check passes and the unit
// completes.
func TestFinalCheckReviewCommitted(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	repo, unit, scripts := reviewUnit(t)
	reviewed := "# Changelog\n\n## Unreleased\n\n### Added\n\n- Thing a, reviewed\n\n## [1.0.0]\n\n### Added\n\n- Old thing"
	scripts["integrator/"] = reviewScript(map[string]string{"CHANGELOG.md": reviewed + "\n", "a.go": "// Kept on disk.\nvar x int\n"})
	startEngine(t, home, scripts)
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	events := waitEvent(t, home, runID, core.EvUnitComplete)

	var end []string
	for _, ev := range events {
		switch ev.Type {
		case core.EvFinalCheckStarted, core.EvFinalCheckPassed, core.EvFinalCheckFailed, core.EvUnitComplete:
			end = append(end, ev.Type)
		}
	}
	if got, want := strings.Join(end, " "), "final_check.started final_check.passed unit.complete"; got != want {
		t.Errorf("end of run events %q, want %q", got, want)
	}
	if got := gitT(t, repo, "log", "-1", "--format=%s", "conflux/demo"); got != "Review integrator-owned files" {
		t.Errorf("unit branch tip %q, want the review's commit", got)
	}
	if got := gitT(t, repo, "show", "conflux/demo:a.go"); got != "// Kept on disk.\nvar x int" {
		t.Errorf("a.go = %q", got)
	}
	if got := gitT(t, repo, "show", "conflux/demo:CHANGELOG.md"); got != reviewed {
		t.Errorf("CHANGELOG.md = %q", got)
	}
	if files := gitT(t, repo, "ls-tree", "--name-only", "conflux/demo"); strings.Contains(files, "review-report.md") {
		t.Errorf("the review's untracked report was committed: %s", files)
	}
	prompt, err := os.ReadFile(filepath.Join(reviewOut(home, runID, "app", 1), engine.PromptFile))
	if err != nil {
		t.Fatal(err)
	}
	for _, want := range []string{"CHANGELOG.md:\n# Changelog", "- Thing a", "a.go:1: // Keep it in memory for now.", "### a: Item a (already merged)"} {
		if !strings.Contains(string(prompt), want) {
			t.Errorf("review prompt lacks %q:\n%s", want, prompt)
		}
	}
}

// TestFinalCheckReviewRefusedOutsideOwned: a review that edits a line
// without the phrases outside owned files is refused twice; the final
// check fails with a question and the unit branch is left as merged.
func TestFinalCheckReviewRefusedOutsideOwned(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	repo, unit, scripts := reviewUnit(t)
	scripts["integrator/"] = reviewScript(map[string]string{"README": "rewritten\n"})
	startEngine(t, home, scripts)
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	events := waitEvent(t, home, runID, core.EvQuestionAsked)

	if countEvents(events, core.EvUnitComplete, "") != 0 {
		t.Fatalf("the unit completed:\n%v", eventTypes(events))
	}
	if got := gitT(t, repo, "log", "-1", "--format=%s", "conflux/demo"); got != "Merge a: Item a" {
		t.Errorf("unit branch tip %q, want the merge of a", got)
	}
	var failed core.FinalCheckFailedData
	for _, ev := range events {
		if ev.Type == core.EvFinalCheckFailed {
			if err := json.Unmarshal(ev.Data, &failed); err != nil {
				t.Fatal(err)
			}
		}
	}
	log, err := os.ReadFile(failed.Log)
	if failed.Repo != "app" || err != nil || !strings.Contains(string(log), "failed 2 times") || !strings.Contains(string(log), "README") {
		t.Errorf("final_check.failed %+v, log %q (%v)", failed, log, err)
	}
	second, err := os.ReadFile(filepath.Join(reviewOut(home, runID, "app", 2), engine.PromptFile))
	if err != nil || !strings.Contains(string(second), "## Earlier sessions on this task") {
		t.Errorf("second review prompt lacks the first failure (%v):\n%s", err, second)
	}
}

// TestFinalCheckFailureAsksThenRetries: with nothing to review, a failing
// final_check command records final_check.failed with its repo and log
// and asks the human; no unit.complete. Once the unit branch is fixed, the
// answer retry runs the final check again and the unit completes.
func TestFinalCheckFailureAsksThenRetries(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	repo := newRepo(t, true)
	unit := newUnit(t, "demo", map[string]string{"app": repo}, map[string]string{"a": "app"})
	setFinalCheck(t, unit, "test -f ok.txt")
	startEngine(t, home, map[string][]fake.Action{"a/1": doneScript("a.txt")})
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	events := waitEvent(t, home, runID, core.EvQuestionAsked)

	if countEvents(events, core.EvUnitComplete, "") != 0 {
		t.Fatalf("the unit completed:\n%v", eventTypes(events))
	}
	var failed core.FinalCheckFailedData
	var q core.QuestionAskedData
	for _, ev := range events {
		switch ev.Type {
		case core.EvFinalCheckFailed:
			if err := json.Unmarshal(ev.Data, &failed); err != nil {
				t.Fatal(err)
			}
		case core.EvQuestionAsked:
			if err := json.Unmarshal(ev.Data, &q); err != nil {
				t.Fatal(err)
			}
		}
	}
	if _, err := os.Stat(failed.Log); failed.Repo != "app" || err != nil {
		t.Errorf("final_check.failed %+v (%v)", failed, err)
	}
	if q.Item != "" || !strings.Contains(q.Text, "final_check failed: test -f ok.txt") || q.Recommendation != core.AnswerRetry {
		t.Errorf("question %+v", q)
	}
	if got := runState(t, home, runID); got != string(core.UnitWaiting) {
		t.Errorf("run state %q, want waiting", got)
	}

	gitT(t, repo, "checkout", "-q", "conflux/demo")
	commitFile(t, repo, "ok.txt", "ok\n")
	gitT(t, repo, "checkout", "-q", "main")
	if got := callAnswer(t, home, engine.AnswerArgs{RunID: runID, QuestionID: q.ID, Answer: core.AnswerRetry}); !got.Accepted {
		t.Fatalf("answer refused: %s", got.Reason)
	}
	events = waitEvent(t, home, runID, core.EvUnitComplete)
	if n := countEvents(events, core.EvFinalCheckStarted, ""); n != 2 {
		t.Errorf("%d final_check.started, want 2", n)
	}
}

// slowReview is a review session that sleeps for d, then edits the
// changelog and finishes.
func slowReview(d time.Duration) []fake.Action {
	return append([]fake.Action{{Sleep: d}}, reviewScript(map[string]string{"CHANGELOG.md": "# Changelog\n\nReviewed.\n"})...)
}

// TestFinalCheckPauseNowStopsReview: "pause now" stops the review session
// and nothing more is recorded; resume runs the review again and the unit
// completes with its fix.
func TestFinalCheckPauseNowStopsReview(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	repo, unit, scripts := reviewUnit(t)
	scripts["integrator/"] = slowReview(controlSleep)
	startEngine(t, home, scripts)
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	waitFile(t, filepath.Join(reviewOut(home, runID, "app", 1), engine.PromptFile))
	if err := callControl(t, home, rpc.CmdPause, engine.PauseArgs{RunID: runID, Now: true}); err != nil {
		t.Fatal(err)
	}
	time.Sleep(2 * controlSleep)
	events := readEvents(t, home, runID)
	if n := countEvents(events, core.EvFinalCheckPassed, "") + countEvents(events, core.EvFinalCheckFailed, ""); n != 0 {
		t.Fatalf("the final check ended while paused now:\n%v", eventTypes(events))
	}

	if err := callControl(t, home, rpc.CmdResume, engine.RunArgs{RunID: runID}); err != nil {
		t.Fatal(err)
	}
	waitEvent(t, home, runID, core.EvUnitComplete)
	if _, err := os.Stat(reviewOut(home, runID, "app", 2)); err != nil {
		t.Errorf("no second review session after resume: %v", err)
	}
	if got := gitT(t, repo, "show", "conflux/demo:CHANGELOG.md"); got != "# Changelog\n\nReviewed." {
		t.Errorf("CHANGELOG.md = %q", got)
	}
}

// TestFinalCheckRerunAfterRestart: the engine stops during the review; the
// next engine runs the review again and the unit completes, with one
// final_check.started.
func TestFinalCheckRerunAfterRestart(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	repo, unit, scripts := reviewUnit(t)
	scripts["integrator/"] = slowReview(longSleep)

	first := engine.New(home, nil)
	first.SetConfig(&config.Config{Agent: fake.Name})
	first.RegisterAdapter(fake.Name, fake.New(scripts))
	stop := serve(t, first)
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	waitFile(t, filepath.Join(reviewOut(home, runID, "app", 1), engine.PromptFile))
	stop()

	scripts["integrator/"] = slowReview(0)
	startEngine(t, home, scripts)
	events := waitEvent(t, home, runID, core.EvUnitComplete)
	if n := countEvents(events, core.EvFinalCheckStarted, ""); n != 1 {
		t.Errorf("%d final_check.started, want 1:\n%v", n, eventTypes(events))
	}
	if got := gitT(t, repo, "show", "conflux/demo:CHANGELOG.md"); got != "# Changelog\n\nReviewed." {
		t.Errorf("CHANGELOG.md = %q", got)
	}
}
