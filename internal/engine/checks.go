package engine

import (
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/gitx"
	"github.com/gxmas/conflux/internal/model"
	"github.com/gxmas/conflux/internal/profile"
)

// Folders of an attempt folder holding the full output of the checks the
// engine ran, one <k>.log per check, numbered from 1.
const (
	// ChecksDir holds the logs of the verifying step, run in the item's
	// worktree.
	ChecksDir = "checks"
	// MergeChecksDir holds the logs of the checks run on the merge
	// candidate in the integrator's worktree.
	MergeChecksDir = "merge-checks"
)

// targetsPlaceholder, in the profile's scoped test command, is replaced by
// the test targets, separated by spaces.
const targetsPlaceholder = "{targets}"

// safeTarget matches the failed test names the rerun rule passes to the
// scoped test command, which runs through sh -c unquoted.
var safeTarget = regexp.MustCompile(`^[\w./:@+=-]+$`)

// check is one command the engine runs, of a kind in core (CheckBuild...),
// with the rerun rule's choice for a merge test (core.RerunFull...).
type check struct {
	kind, command, rerun string
}

// checkList is the profile's build, then the own checks of items in
// order, then test; checks with an empty command are left out.
func checkList(p *profile.Profile, items []*model.Item, test check) []check {
	var cs []check
	if p.Build != "" {
		cs = append(cs, check{kind: core.CheckBuild, command: p.Build})
	}
	for _, it := range items {
		for _, c := range it.Checks {
			cs = append(cs, check{kind: core.CheckItem, command: c})
		}
	}
	if test.command != "" {
		cs = append(cs, test)
	}
	return cs
}

// scopedTestCommand is the command testing the changed files: the scoped
// test command with their targets, the full suite when a file matches no
// scope entry, or "" when no file needs a test.
func scopedTestCommand(p *profile.Profile, changed []string) string {
	targets, full := p.ScopedTargets(changed)
	if full {
		return p.Test.Full
	}
	if len(targets) == 0 {
		return ""
	}
	return scopedCommand(p, targets)
}

// scopedCommand is the profile's scoped test command run on targets.
func scopedCommand(p *profile.Profile, targets []string) string {
	return strings.ReplaceAll(p.Test.Scoped, targetsPlaceholder, strings.Join(targets, " "))
}

// mergeTestCommand is the profile's merge test for a candidate changing
// the changed files: the full suite, the scoped tests, or the profile's own
// command.
func mergeTestCommand(p *profile.Profile, changed []string) string {
	switch p.MergeTest {
	case profile.MergeTestFull:
		return p.Test.Full
	case profile.MergeTestScoped:
		return scopedTestCommand(p, changed)
	}
	return p.MergeTest
}

// startChecksLocked starts the verifying step of item, which item.finished
// has just moved to verifying. The item keeps its agent slot until the
// step ends. l.mu must be held.
func (l *runLoop) startChecksLocked(r *activeRun, item string) {
	l.sessions++
	l.wg.Add(1)
	go l.verify(r, r.unit.Items[item], *r.state.Items[item])
}

// verify runs the verifying step of item it, whose status was st when it
// finished: the checks, then, when they pass and the unit has the
// verifier on, the verifier (runVerifier, judgeLocked). It records
// item.queued when all pass, or item.failed with the failing check's log,
// frees the item's agent slot, retries a failed item and schedules again.
// A verifier stopped by "pause now" leaves the item verifying, to verify
// again on resume (interruptedLocked). Nothing is recorded once the engine
// is stopping or the run left the loop.
func (l *runLoop) verify(r *activeRun, it *model.Item, st core.ItemStatus) {
	defer l.wg.Done()
	item := it.ID
	checks, failure, err := l.verifyChecks(r, it, st)
	verifier := err == nil && failure == nil && verifierOn(r.unit)
	var ended string
	if verifier {
		ended, err = l.runVerifier(r, it, st, checks)
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	l.sessions--
	stopped := verifier && r.endSession(item).stopped
	if err != nil {
		l.e.log.Printf("run %s: verifying of %s stopped: %v", r.id, item, err)
		return
	}
	if !l.liveLocked(r) {
		return
	}
	switch {
	case failure != nil:
		if err = r.record(core.EvItemFailed, item, *failure); err == nil {
			err = l.retryLocked(r, item)
		}
	case stopped:
		l.interruptedLocked(r, item)
	case verifier:
		err = l.judgeLocked(r, item, st.Attempt, ended)
	default:
		err = r.record(core.EvItemQueued, item, nil)
	}
	if err != nil {
		l.e.log.Printf("run %s: item %s: %v", r.id, item, err)
	}
	l.scheduleLocked()
}

// verifyChecks runs the profile's build, the checks of item it and the
// scoped tests for the files it changed since its base, in its worktree,
// under a check-class heavy slot. It returns the checks it ran, and the
// item.failed data of the first failure or nil when all pass. An error
// means nothing more is to be recorded.
func (l *runLoop) verifyChecks(r *activeRun, it *model.Item, st core.ItemStatus) ([]check, *core.ItemFailedData, error) {
	item := it.ID
	prof := r.profiles[it.Repo]
	changed, err := (gitx.Repo{Dir: st.Worktree}).ChangedFiles(st.BaseCommit, st.Commit)
	if err != nil {
		return nil, &core.ItemFailedData{Reason: "checks: " + err.Error()}, nil
	}
	checks := checkList(prof, []*model.Item{it}, check{kind: core.CheckTest, command: scopedTestCommand(prof, changed)})
	logDir := filepath.Join(AttemptDir(l.e.home, r.id, item, st.Attempt), ChecksDir)
	failure, err := l.runChecks(r, item, ClassCheck, st.Worktree, logDir, checks)
	return checks, failure, err
}

// checkCandidate resets the integrator's worktree integ to the candidate
// merging steps on tip, applies the repo's consumes there (consumeIn),
// and runs its checks there under a merge-class heavy slot: the profile's
// build, the checks of each step's item, then the profile's merge test for
// the files changed since tip. The checks are recorded on the last step's
// item, with their logs, and those of the consumes commands, in its
// attempt folder. It returns the item.failed data of the first failure, or nil
// when all pass. An error means nothing more is to be recorded.
func (l *runLoop) checkCandidate(j batchJob, integ, tip string, steps []mergeStep) (*core.ItemFailedData, error) {
	last := steps[len(steps)-1]
	if err := gitx.ResetHard(integ, last.commit); err != nil {
		return &core.ItemFailedData{Reason: "merge: " + err.Error()}, nil
	}
	prof := j.r.profiles[j.repo]
	changed, err := (gitx.Repo{Dir: integ}).ChangedFiles(tip, last.commit)
	if err != nil {
		return &core.ItemFailedData{Reason: "merge: " + err.Error()}, nil
	}
	logDir := filepath.Join(AttemptDir(l.e.home, j.r.id, last.item.id, last.item.attempt), MergeChecksDir)
	if f, err := l.consumeIn(j.r, j.repo, integ, logDir); f != nil || err != nil {
		return f, err
	}
	items := make([]*model.Item, len(steps))
	for i, s := range steps {
		items[i] = s.item.spec
	}
	test, rerun := candidateTest(gitx.Repo{Dir: integ}, prof, changed, steps)
	checks := checkList(prof, items, check{kind: core.CheckMergeTest, command: test, rerun: rerun})
	return l.runChecks(j.r, last.item.id, ClassMerge, integ, logDir, checks)
}

// candidateTest returns the merge test of the candidate merging steps,
// which changes the changed files, and the rerun rule's choice for it.
// When no step's item is back after a failed merge test, the rule doesn't
// apply: it returns the profile's merge test and "". When every step's
// item is back with a test-only fix (rerunTargets), it returns the scoped
// test command run on the failed tests plus the scoped targets of the
// fixes, and core.RerunFailedScoped. Otherwise, or when the fixes' files
// can't be scoped, it returns the profile's merge test and core.RerunFull.
func candidateTest(g gitx.Repo, p *profile.Profile, changed []string, steps []mergeStep) (string, string) {
	full := mergeTestCommand(p, changed)
	if !slices.ContainsFunc(steps, func(s mergeStep) bool { return s.item.failedTest.Commit != "" }) {
		return full, ""
	}
	var failed, fixed []string
	for _, s := range steps {
		names, files, ok := rerunTargets(g, p, s.item)
		if !ok {
			return full, core.RerunFull
		}
		failed = append(failed, names...)
		fixed = append(fixed, files...)
	}
	scoped, all := p.ScopedTargets(fixed)
	if all || p.Test.Scoped == "" {
		return full, core.RerunFull
	}
	var targets []string
	for _, t := range append(failed, scoped...) {
		if !slices.Contains(targets, t) {
			targets = append(targets, t)
		}
	}
	return scopedCommand(p, targets), core.RerunFailedScoped
}

// rerunTargets returns, for item it of a candidate, the tests that failed
// its last merge test, found in that test's log with the profile's
// failed_tests_regex, and the files its new commits since then change. ok
// is false unless it is back after a failed merge test with new commits
// that change only test files (the profile's test_paths), and the log
// names at least one failed test, each safe to pass to sh unquoted.
func rerunTargets(g gitx.Repo, p *profile.Profile, it batchItem) (failed, files []string, ok bool) {
	prev := it.failedTest
	if prev.Commit == "" || prev.Commit == it.commit {
		return nil, nil, false
	}
	files, err := g.ChangedFiles(prev.Commit, it.commit)
	if err != nil || !p.OnlyTests(files) {
		return nil, nil, false
	}
	output, err := os.ReadFile(prev.Log)
	if err != nil {
		return nil, nil, false
	}
	failed = p.FailedTests(output)
	unsafe := func(name string) bool { return !safeTarget.MatchString(name) }
	if len(failed) == 0 || slices.ContainsFunc(failed, unsafe) {
		return nil, nil, false
	}
	return failed, files, true
}

// runChecks runs checks in order in dir under a heavy slot of class, each
// through sh -c with its full output saved to the next free <k>.log in
// logDir, and records check.started then check.passed or check.failed for
// item; checks of the whole run (item "") record no events. It stops at the first failure and returns item.failed data naming
// the check, with its log as Output; it returns nil when all pass and
// takes no slot when there are none. An error means nothing more is to be
// recorded: the engine is stopping, the run is broken, or a log can't be
// written.
func (l *runLoop) runChecks(r *activeRun, item, class, dir, logDir string, checks []check) (*core.ItemFailedData, error) {
	if len(checks) == 0 {
		return nil, nil
	}
	if err := os.MkdirAll(logDir, 0o700); err != nil {
		return nil, err
	}
	entries, err := os.ReadDir(logDir)
	if err != nil {
		return nil, err
	}
	release, err := l.e.AcquireHeavy(l.ctx, class, r.id, item)
	if err != nil {
		return nil, err
	}
	defer release()
	record := func(typ string, data any) error {
		if item == "" {
			return nil
		}
		return l.recordLive(r, typ, item, data)
	}
	for i, c := range checks {
		if err := record(core.EvCheckStarted, core.CheckStartedData{Kind: c.kind, Command: c.command, Rerun: c.rerun}); err != nil {
			return nil, err
		}
		log := filepath.Join(logDir, fmt.Sprintf("%d.log", len(entries)+i+1))
		passed, err := l.runCommand(dir, c.command, log)
		if err != nil {
			return nil, err
		}
		result := core.CheckResultData{Kind: c.kind, Log: log}
		if !passed {
			if err := record(core.EvCheckFailed, result); err != nil {
				return nil, err
			}
			return &core.ItemFailedData{Reason: fmt.Sprintf("%s failed: %s", c.kind, c.command), Output: log, Check: c.kind}, nil
		}
		if err := record(core.EvCheckPassed, result); err != nil {
			return nil, err
		}
	}
	return nil, nil
}

// runCommand runs command through sh -c in dir with the engine's
// environment, writing its output and, when it fails, the reason to a new
// file at log. It reports whether the command succeeded. An error means
// the log couldn't be written or the engine is stopping.
func (l *runLoop) runCommand(dir, command, log string) (bool, error) {
	f, err := os.OpenFile(log, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
	if err != nil {
		return false, err
	}
	defer f.Close()
	cmd := exec.CommandContext(l.ctx, "sh", "-c", command)
	cmd.Dir = dir
	cmd.Stdout = f
	cmd.Stderr = f
	runErr := cmd.Run()
	if err := l.ctx.Err(); err != nil {
		return false, err
	}
	if runErr == nil {
		return true, nil
	}
	_, err = fmt.Fprintf(f, "\nconflux: %v\n", runErr)
	return false, err
}

// retryLocked follows item.failed for item. A running item kept its agent
// slot, so it gets a fresh agent on its next attempt at once, or on resume
// when the run is paused; a ready item waits for core.Decide to start it.
// Once the item has used all its attempts, it waits on an attempts budget
// question instead. l.mu must be held.
func (l *runLoop) retryLocked(r *activeRun, item string) error {
	st := r.state.Items[item]
	if st.State != core.ItemRunning && st.State != core.ItemReady {
		return nil
	}
	if limit := r.state.AttemptLimit(item); st.Attempt >= limit {
		return l.budgetExceededLocked(r, item, st.Attempt, core.BudgetExceededData{
			Kind:  core.BudgetAttempts,
			Limit: float64(limit),
			Used:  float64(st.Attempt),
		})
	}
	if st.State == core.ItemReady {
		return nil
	}
	if r.state.Paused {
		if r.retryOnResume == nil {
			r.retryOnResume = map[string]bool{}
		}
		r.retryOnResume[item] = true
		return nil
	}
	return l.startItemLocked(r, core.StartItem{RunID: r.id, Item: item, Attempt: st.Attempt + 1})
}

// retryPausedLocked starts the next attempt of every item of r whose
// attempt failed while r was paused. l.mu must be held.
func (l *runLoop) retryPausedLocked(r *activeRun) {
	for _, item := range slices.Sorted(maps.Keys(r.retryOnResume)) {
		delete(r.retryOnResume, item)
		if err := l.retryLocked(r, item); err != nil {
			l.e.log.Printf("run %s: retry of item %s: %v", r.id, item, err)
		}
	}
}
