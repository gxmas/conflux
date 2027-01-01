package engine

import (
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gxmas/conflux/internal/agent"
	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/eventlog"
	"github.com/gxmas/conflux/internal/gitx"
	"github.com/gxmas/conflux/internal/profile"
	"github.com/gxmas/conflux/internal/prompt"
)

// The end of a run, per docs/design/AUTOMATE-WORK-LOCAL-DESIGN.md
// ("Decision: end-of-run review of owned files" and "the final check
// across repos"): once every item is merged, done or dropped, an
// integrator session in each repo's integrator worktree reviews the
// integrator-owned files the unit changed and the leftover "for now" and
// "not yet" text it added, and the engine commits the fix on the unit
// branch once the build and merge test pass. Then each repo's full suite
// runs in its integrator worktree, and the unit's final_check command.
// final_check.started is recorded before the review, so a stop anywhere
// in the end of the run runs all of it again.

const (
	// FinalCheckDir, in a run's directory, holds the end of the run's
	// output: per repo, <repo>/review-<k> for the review sessions,
	// <repo>/checks for the logs of the checks and <repo>/<k>.log for the
	// other failures; checks for the logs of the unit's final_check
	// command.
	FinalCheckDir = "final-check"
	// reviewOutPrefix names the output folders of the review sessions,
	// numbered from 1.
	reviewOutPrefix = "review-"
	// reviewMessage is the message of the commit holding a review's fix.
	reviewMessage = "Review integrator-owned files"
)

// reviewPhrases are the phrases the review looks for in the unit's
// changes, matched without regard to case.
var reviewPhrases = []string{"for now", "not yet"}

// finalCheckAnswerHelp ends the question about a failed final check.
const finalCheckAnswerHelp = "Fix the unit branch if it needs it, then answer retry: the review and the final check run again, with your answer given to the reviewing integrator."

// finalFailure is why the final check failed: in repo, with the failure's
// log at log.
type finalFailure struct {
	repo, reason, log string
}

// startFinalCheckLocked records final_check.started for r and runs the
// final check in the background. l.mu must be held.
func (l *runLoop) startFinalCheckLocked(r *activeRun) error {
	if err := r.record(core.EvFinalCheckStarted, "", nil); err != nil {
		return err
	}
	l.runFinalCheckLocked(r)
	return nil
}

// resumeFinalCheckLocked runs r's final check again when r's state has it
// running but nothing runs it in this process, as a restart or "pause
// now" cut it short, and r is not paused. l.mu must be held.
func (l *runLoop) resumeFinalCheckLocked(r *activeRun) {
	if r.state.FinalCheck != core.FinalCheckRunning || r.finalChecking || r.state.Paused {
		return
	}
	l.runFinalCheckLocked(r)
}

// runFinalCheckLocked runs r's final check in the background. l.mu must
// be held.
func (l *runLoop) runFinalCheckLocked(r *activeRun) {
	r.finalChecking = true
	l.wg.Add(1)
	go l.finalCheck(r)
}

// finalCheck reviews the owned files of each repo of r (reviewRepo), runs
// the final check's checks (finalChecks), then records final_check.passed,
// or final_check.failed and a question to the human, and schedules again.
// A review "pause now" stopped runs again on resume. Nothing is recorded
// once the engine is stopping or the run left the loop.
func (l *runLoop) finalCheck(r *activeRun) {
	defer l.wg.Done()
	failure, err := l.endOfRun(r)

	l.mu.Lock()
	defer l.mu.Unlock()
	r.finalChecking = false
	if !l.liveLocked(r) {
		return
	}
	switch {
	case errors.Is(err, errStopped):
		l.resumeFinalCheckLocked(r)
		return
	case err != nil:
		l.e.log.Printf("run %s: final check stopped: %v", r.id, err)
		return
	case failure == nil:
		err = r.record(core.EvFinalCheckPassed, "", nil)
	default:
		err = l.finalCheckFailedLocked(r, failure)
	}
	if err != nil {
		l.e.log.Printf("run %s: final check: %v", r.id, err)
	}
	l.scheduleLocked()
}

// endOfRun reviews every repo of r, in name order, then runs the final
// check's checks, stopping at the first failure, which it returns. An
// error means nothing more is to be recorded, or errStopped.
func (l *runLoop) endOfRun(r *activeRun) (*finalFailure, error) {
	for _, repo := range repoNames(r.unit) {
		if f, err := l.reviewRepo(r, repo); f != nil || err != nil {
			return f, err
		}
	}
	return l.finalChecks(r)
}

// finalCheckFailedLocked records final_check.failed for f and asks the
// human about it. l.mu must be held.
func (l *runLoop) finalCheckFailedLocked(r *activeRun, f *finalFailure) error {
	if err := r.record(core.EvFinalCheckFailed, "", core.FinalCheckFailedData{Repo: f.repo, Log: f.log}); err != nil {
		return err
	}
	return l.raiseQuestionLocked(r, core.QuestionAskedData{
		ID:             nextQuestionID(r.state),
		Text:           fmt.Sprintf("The final check of run %s failed in repo %s: %s (log: %s).\n%s", r.id, f.repo, f.reason, f.log, finalCheckAnswerHelp),
		Options:        []string{core.AnswerRetry},
		Recommendation: core.AnswerRetry,
	})
}

// finalChecks runs, in each repo's integrator worktree reset to its unit
// branch tip with its consumes applied, the profile's build and full
// suite, then the unit's final_check command in the integrator worktree of
// the first repo by name. It returns the first failure. An error means nothing more is to
// be recorded.
func (l *runLoop) finalChecks(r *activeRun) (*finalFailure, error) {
	repos := repoNames(r.unit)
	for _, repo := range repos {
		prof := r.profiles[repo]
		f, err := l.runFinalChecks(r, repo, filepath.Join(r.dir, FinalCheckDir, repo, ChecksDir),
			checkList(prof, nil, check{kind: core.CheckTest, command: prof.Test.Full}))
		if f != nil || err != nil {
			return f, err
		}
	}
	if r.unit.Settings.FinalCheck == "" {
		return nil, nil
	}
	return l.runFinalChecks(r, repos[0], filepath.Join(r.dir, FinalCheckDir, ChecksDir),
		[]check{{kind: core.CheckFinal, command: r.unit.Settings.FinalCheck}})
}

// runFinalChecks runs checks in repo's integrator worktree, reset to the
// unit branch tip with the repo's consumes applied at the other repos'
// unit branch tips (consumeIn), under a merge-class heavy slot, with their
// logs and those of the consumes commands in logDir, and returns the
// failure. An error means nothing more is to be recorded.
func (l *runLoop) runFinalChecks(r *activeRun, repo, logDir string, checks []check) (*finalFailure, error) {
	integ, tip, f := l.resetIntegrator(r, repo)
	if f != nil {
		return f, nil
	}
	failure, err := l.consumeIn(r, repo, integ, logDir)
	if failure == nil && err == nil {
		failure, err = l.runChecks(r, "", ClassMerge, integ, logDir, checks)
	}
	if failure == nil || err != nil {
		return nil, err
	}
	return &finalFailure{repo: repo, reason: failure.Reason + " at " + tip, log: failure.Output}, nil
}

// resetIntegrator resets repo's integrator worktree to its unit branch tip
// and returns the worktree and the tip, or the failure when git fails.
func (l *runLoop) resetIntegrator(r *activeRun, repo string) (integ, tip string, f *finalFailure) {
	ref := r.unit.Repos[repo]
	integ = integratorPath(l.e.home, r.cfg, r.id, repo, ref)
	tip, err := gitx.Repo{Dir: ref.Path}.RevParse("refs/heads/" + r.unit.UnitBranch)
	if err == nil {
		err = gitx.ResetHard(integ, tip)
	}
	if err != nil {
		return "", "", failureNote(r, repo, err.Error())
	}
	return integ, tip, nil
}

// failureNote returns the failure in repo for reason, with reason written
// to the next <k>.log of the repo's final check folder as its log.
func failureNote(r *activeRun, repo, reason string) *finalFailure {
	dir := filepath.Join(r.dir, FinalCheckDir, repo)
	log := nextLog(dir)
	err := os.MkdirAll(dir, 0o700)
	if err == nil {
		err = os.WriteFile(log, []byte(reason+"\n"), 0o600)
	}
	if err != nil {
		log = ""
	}
	return &finalFailure{repo: repo, reason: reason, log: log}
}

// reviewRepo has an integrator session of kind owned-review review the
// owned files and phrase hits of repo (reviewMaterial) in its integrator
// worktree at the unit branch tip; with none, there is nothing to review.
// When the session ends with done, its edits keep to owned files and
// lines with the phrases (reviewEdits), and the build and merge test pass,
// its edits are committed and the unit branch moved to that commit; when
// the branch moved meanwhile, the review starts again on the new tip.
// After maxIntegratorSessions failed sessions, it returns the failure. An
// error means nothing more is to be recorded, or errStopped.
func (l *runLoop) reviewRepo(r *activeRun, repo string) (*finalFailure, error) {
	prof := r.profiles[repo]
	g := gitx.Repo{Dir: r.unit.Repos[repo].Path}
	ref := "refs/heads/" + r.unit.UnitBranch
	base, err := l.runBase(r, repo)
	if err != nil {
		return nil, err
	}
	for {
		integ, tip, f := l.resetIntegrator(r, repo)
		if f != nil {
			return f, nil
		}
		material, err := reviewMaterial(g, prof, integ, base, tip)
		if err != nil {
			return failureNote(r, repo, err.Error()), nil
		}
		if material == "" {
			return nil, nil
		}
		commit, failure, err := l.reviewSessions(r, repo, integ, tip, material)
		if err != nil {
			return nil, err
		}
		if failure != "" {
			return failureNote(r, repo, failure), nil
		}
		if commit == "" {
			return nil, nil
		}
		err = g.UpdateRefCAS(ref, commit, tip)
		if errors.Is(err, gitx.ErrRefMoved) {
			l.e.log.Printf("run %s: review of %s: %v; reviewing again on the new tip", r.id, repo, err)
			continue
		}
		if err != nil {
			return failureNote(r, repo, err.Error()), nil
		}
		return nil, nil
	}
}

// reviewSessions runs review sessions in repo's integrator worktree
// integ, at tip, on material until one passes (reviewResult) or
// maxIntegratorSessions fail; each session starts from tip and is told why
// the earlier ones failed. It returns the commit of the passing session's
// fix, "" when it made no change, or why the review failed. An error means
// nothing more is to be recorded, or errStopped.
func (l *runLoop) reviewSessions(r *activeRun, repo, integ, tip, material string) (string, string, error) {
	dir := filepath.Join(r.dir, FinalCheckDir, repo)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", "", err
	}
	sides := l.reviewSides(r, repo)
	var failures []string
	for len(failures) < maxIntegratorSessions {
		if err := gitx.ResetHard(integ, tip); err != nil {
			return "", err.Error(), nil
		}
		out, err := createNext(func(k int) string { return filepath.Join(dir, fmt.Sprintf("%s%d", reviewOutPrefix, k)) },
			func(path string) error { return os.Mkdir(path, 0o700) })
		if err != nil {
			return "", "", err
		}
		ended, err := l.runIntegratorSession(r, "", func() (agent.Session, error) {
			system, text := prompt.IntegratorPrompt(prompt.KindOwnedReview, material, sides, r.unit.Goal)
			return l.startIntegratorLocked(r, repo, "", integ, tip, out, system, text+integratorContext(answered(r.state, ""), failures))
		})
		if err != nil {
			return "", "", err
		}
		commit, failure, err := l.reviewResult(r, repo, integ, out, ended)
		if failure == "" || err != nil {
			return commit, "", err
		}
		failures = append(failures, failure)
	}
	return "", fmt.Sprintf("the review of the owned files failed %d times:\n%s", len(failures), strings.Join(failures, "\n")), nil
}

// reviewResult checks the review session with output folder out, which
// ended as ended in repo's integrator worktree integ, and commits its
// edits. It returns the commit, "" when the session changed nothing, or
// why the session fails: it did not end with done, its edits go beyond
// owned files and lines with the phrases, or the build or the merge test
// fails (their logs under out). An error means nothing more is to be
// recorded.
func (l *runLoop) reviewResult(r *activeRun, repo, integ, out, ended string) (commit, failure string, err error) {
	o, err := readOutcome(out)
	if err != nil {
		return "", "the integrator ended without conflux-agent done: " + ended, nil
	}
	if o.Kind != outcomeDone {
		return "", fmt.Sprintf("the integrator ended with %q, not done", o.Kind), nil
	}
	prof := r.profiles[repo]
	files, refused, err := reviewEdits(prof, integ)
	if err != nil {
		return "", err.Error(), nil
	}
	if refused != "" {
		return "", refused, nil
	}
	if len(files) == 0 {
		return "", "", nil
	}
	checks := checkList(prof, nil, check{kind: core.CheckMergeTest, command: mergeTestCommand(prof, files)})
	f, err := l.runChecks(r, "", ClassMerge, integ, filepath.Join(out, ChecksDir), checks)
	if err != nil {
		return "", "", err
	}
	if f != nil {
		return "", fmt.Sprintf("%s after the review (log: %s)", f.Reason, f.Output), nil
	}
	if err := gitx.Stage(integ, files); err != nil {
		return "", err.Error(), nil
	}
	commit, err = gitx.Commit(integ, reviewMessage)
	if err != nil {
		return "", err.Error(), nil
	}
	return commit, "", nil
}

// reviewSides returns the merged items of repo in r, in ID order, with
// their reports, for the review's prompt.
func (l *runLoop) reviewSides(r *activeRun, repo string) []prompt.Side {
	l.mu.Lock()
	var merged []string
	attempts := map[string]int{}
	for _, id := range slices.Sorted(maps.Keys(r.state.Items)) {
		if st := r.state.Items[id]; st.State == core.ItemMerged && r.unit.Items[id].Repo == repo {
			merged = append(merged, id)
			attempts[id] = st.Attempt
		}
	}
	l.mu.Unlock()
	sides := make([]prompt.Side, len(merged))
	for i, id := range merged {
		sides[i] = l.side(r, r.unit.Items[id], attempts[id], prompt.RoleAlreadyMerged)
	}
	return sides
}

// runBase returns the commit repo's unit branch was at when r started,
// from its run.started event.
func (l *runLoop) runBase(r *activeRun, repo string) (string, error) {
	// Events are appended under l.mu: holding it, no line is half written.
	l.mu.Lock()
	events, err := eventlog.ReadAll(filepath.Join(r.dir, core.EventsFile))
	l.mu.Unlock()
	if err != nil {
		return "", err
	}
	for _, ev := range events {
		if ev.Type != core.EvRunStarted {
			continue
		}
		var d core.RunStartedData
		if err := json.Unmarshal(ev.Data, &d); err != nil {
			return "", err
		}
		return d.BaseCommits[repo], nil
	}
	return "", errors.New("the log has no run.started")
}

// reviewMaterial returns what the review of repo, with profile prof and
// integrator worktree integ at tip, works on: the content of each owned
// file the unit changed since base, then the lines the unit added with a
// phrase of reviewPhrases, as <file>:<line>: <text>. It is "" when there
// are neither.
func reviewMaterial(g gitx.Repo, prof *profile.Profile, integ, base, tip string) (string, error) {
	changed, err := g.ChangedFiles(base, tip)
	if err != nil {
		return "", err
	}
	var owned strings.Builder
	var hits []string
	for _, f := range changed {
		if prof.IsOwned(f) {
			if data, err := os.ReadFile(filepath.Join(integ, f)); err == nil {
				fmt.Fprintf(&owned, "%s:\n%s\n", f, strings.TrimRight(string(data), "\n"))
			}
			continue
		}
		patch, err := g.HunkDiff(f, base, tip)
		if err != nil {
			return "", err
		}
		for _, h := range parseHunks(patch) {
			for i, line := range h.added {
				if hasPhrase(line) {
					hits = append(hits, fmt.Sprintf("%s:%d: %s", f, h.start+i, strings.TrimSpace(line)))
				}
			}
		}
	}
	if len(hits) == 0 {
		return owned.String(), nil
	}
	return owned.String() + "\nPhrase hits:\n" + strings.Join(hits, "\n") + "\n", nil
}

// reviewEdits returns the files a review session changed in integ against
// its HEAD, to commit: the tracked files it changed and the untracked owned
// files it added (other untracked files, such as its report, are left
// out). refused says why the edits are refused, "" when they keep to owned
// files and to lines with a phrase of reviewPhrases: every change to any
// other file must replace or remove such lines.
func reviewEdits(prof *profile.Profile, integ string) (files []string, refused string, err error) {
	tracked, err := gitx.TrackedChanges(integ)
	if err != nil {
		return nil, "", err
	}
	untracked, err := gitx.UntrackedFiles(integ)
	if err != nil {
		return nil, "", err
	}
	var outside []string
	for _, f := range tracked {
		if prof.IsOwned(f) {
			continue
		}
		patch, err := gitx.Repo{Dir: integ}.HunkDiff(f, "HEAD")
		if err != nil {
			return nil, "", err
		}
		if !phraseEdit(patch) {
			outside = append(outside, f)
		}
	}
	if len(outside) > 0 {
		return nil, "the review changed lines without \"for now\" or \"not yet\" outside owned files, in " + strings.Join(outside, ", "), nil
	}
	return append(tracked, keepOwned(prof, untracked)...), "", nil
}

// phraseEdit reports whether patch, with no context lines, only replaces
// or removes lines with a phrase of reviewPhrases: it has a hunk, and each
// hunk removes at least one line and only such lines.
func phraseEdit(patch string) bool {
	hunks := parseHunks(patch)
	if len(hunks) == 0 {
		return false
	}
	for _, h := range hunks {
		if len(h.removed) == 0 || slices.ContainsFunc(h.removed, func(line string) bool { return !hasPhrase(line) }) {
			return false
		}
	}
	return true
}

// hasPhrase reports whether line holds a phrase of reviewPhrases, in any
// case.
func hasPhrase(line string) bool {
	lower := strings.ToLower(line)
	return slices.ContainsFunc(reviewPhrases, func(p string) bool { return strings.Contains(lower, p) })
}

// hunk is a hunk of a patch of one file with no context lines: the lines
// it removes, and the lines it adds from line start of the new file on.
type hunk struct {
	start          int
	removed, added []string
}

// parseHunks returns the hunks of patch, a diff of one file with no
// context lines, in order, without their leading '-' or '+'.
func parseHunks(patch string) []hunk {
	var hunks []hunk
	for line := range strings.Lines(patch) {
		line = strings.TrimSuffix(line, "\n")
		if strings.HasPrefix(line, "@@ ") {
			hunks = append(hunks, hunk{start: hunkStart(line)})
			continue
		}
		if len(hunks) == 0 {
			continue // the file's header
		}
		h := &hunks[len(hunks)-1]
		if text, ok := strings.CutPrefix(line, "-"); ok {
			h.removed = append(h.removed, text)
		} else if text, ok := strings.CutPrefix(line, "+"); ok {
			h.added = append(h.added, text)
		}
	}
	return hunks
}

// hunkStart returns the new file's first line in the hunk header header,
// "@@ -<old> +<start>[,<count>] @@...", or 0 when it can't be read.
func hunkStart(header string) int {
	var old string
	var start int
	fmt.Sscanf(header, "@@ -%s +%d", &old, &start)
	return start
}
