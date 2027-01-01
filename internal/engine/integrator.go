package engine

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gxmas/conflux/internal/agentcli"
	"github.com/gxmas/conflux/internal/config"
	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/gitx"
	"github.com/gxmas/conflux/internal/model"
)

// Names of the integrator's worktree and of the run report.
const (
	// IntegratorDir is the integrator's worktree of a repo, next to the
	// item worktrees: <worktrees>/<run>/<repo>/_integrator.
	IntegratorDir = "_integrator"
	// ReportFile, in a run's directory, is the unit report written when
	// the run completes.
	ReportFile = "report.md"
)

// errNotRecorded is returned by recordLive when the engine is stopping,
// the run is broken or it left the loop, so nothing more is recorded for
// the run.
var errNotRecorded = errors.New("engine stopping or run broken or gone: event not recorded")

// integratorPath is the integrator's worktree of repo repoName in run
// runID, under the same root as the run's item worktrees.
func integratorPath(home string, cfg *config.Config, runID, repoName string, r model.RepoRef) string {
	return worktreePath(home, cfg, runID, repoName, r, IntegratorDir)
}

// addIntegrators creates, for every repo of u, the integrator's worktree
// with a detached HEAD at the repo's unit branch tip in tips.
func addIntegrators(home string, cfg *config.Config, runID string, u *model.Unit, tips map[string]string) error {
	for _, name := range repoNames(u) {
		r := u.Repos[name]
		path := integratorPath(home, cfg, runID, name, r)
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			return fmt.Errorf("repo %s: %w", name, err)
		}
		if err := (gitx.Repo{Dir: r.Path}).AddDetachedWorktree(path, tips[name]); err != nil {
			return fmt.Errorf("repo %s: %w", name, err)
		}
	}
	return nil
}

// integrateLocked carries out a command of core.Decide other than
// StartItem: StartMerge merges a batch of a repo's queue, StartFinalCheck
// starts the final check and CompleteRun completes the run. l.mu must be
// held.
func (l *runLoop) integrateLocked(byID map[string]*activeRun, c core.Command) {
	var runID string
	var do func(*activeRun) error
	switch c := c.(type) {
	case core.StartMerge:
		runID = c.RunID
		do = func(r *activeRun) error { return l.startMergeLocked(r, c.Repo, c.Items) }
	case core.StartFinalCheck:
		runID = c.RunID
		do = l.startFinalCheckLocked
	case core.CompleteRun:
		runID = c.RunID
		do = l.completeRunLocked
	default:
		return
	}
	r := byID[runID]
	if r == nil || r.broken {
		return
	}
	if err := do(r); err != nil {
		l.e.log.Printf("run %s: %v", r.id, err)
	}
}

// batchItem is one item of a batch, read under l.mu when the batch starts,
// as an accepted proposal can add to the unit's items while it merges.
type batchItem struct {
	id               string
	branch, worktree string      // the item's branch and worktree
	base             string      // the commit the item started from
	attempt          int         // the item's attempt that finished
	commit           string      // the commit that attempt finished at
	spec             *model.Item // the item
	// failedTest is the item's last merge test failure, when its latest
	// item.failed came from one.
	failedTest core.FailedMergeTest
}

// batchJob is a batch of a repo's queue to merge into its unit branch, in
// order.
type batchJob struct {
	r     *activeRun
	repo  string
	items []batchItem
}

// mergeStep is an item of a batch merged on the candidate, and the
// candidate's commit once it is: its merge commit, or the commit before it
// when its branch added nothing.
type mergeStep struct {
	item   batchItem
	commit string
}

// outcome is an event that ends an item's part in a batch: item.merged,
// item.failed, item.queued, item.rework, or question.asked about the item
// (recordOutcomeLocked gives it its ID).
type outcome struct {
	item, typ string
	data      any
}

// startMergeLocked records batch.started for items, in order, and merges
// them in the background. l.mu must be held.
func (l *runLoop) startMergeLocked(r *activeRun, repo string, items []string) error {
	if err := r.record(core.EvBatchStarted, "", core.BatchStartedData{Repo: repo, Items: items}); err != nil {
		return err
	}
	j := batchJob{r: r, repo: repo}
	for _, id := range items {
		st := r.state.Items[id]
		j.items = append(j.items, batchItem{
			id: id, branch: st.Branch, worktree: st.Worktree, base: st.BaseCommit, attempt: st.Attempt, commit: st.Commit,
			spec: r.unit.Items[id], failedTest: st.FailedMergeTest,
		})
	}
	l.wg.Add(1)
	go l.merge(j)
	return nil
}

// merge merges j's batch, records the outcome of each item
// (recordOutcomeLocked), schedules again and removes the worktrees of
// merged items. Nothing is recorded once the engine is stopping.
func (l *runLoop) merge(j batchJob) {
	defer l.wg.Done()
	outcomes, err := l.mergeBatch(j)
	if err != nil {
		l.e.log.Printf("run %s: merge of %s stopped: %v", j.r.id, j.repo, err)
		return
	}

	l.mu.Lock()
	if !l.liveLocked(j.r) {
		l.mu.Unlock()
		return
	}
	var merged []string
	for _, o := range outcomes {
		if err = l.recordOutcomeLocked(j.r, o); err != nil {
			break
		}
		if o.typ == core.EvItemMerged {
			merged = append(merged, o.item)
		}
	}
	l.scheduleLocked()
	l.mu.Unlock()
	if err != nil {
		l.e.log.Printf("run %s: merge of %s: %v", j.r.id, j.repo, err)
	}
	g := gitx.Repo{Dir: j.r.unit.Repos[j.repo].Path}
	for _, it := range j.items {
		if !slices.Contains(merged, it.id) {
			continue
		}
		if err := g.RemoveWorktree(it.worktree); err != nil {
			l.e.log.Printf("run %s: item %s: %v", j.r.id, it.id, err)
		}
	}
}

// recordOutcomeLocked records outcome o of j's batch and follows it: a
// question is raised with the run's next question ID; a failed item is
// retried or asked about (failedMergeLocked); an item sent back for rework
// goes to retryLocked, which asks about it once it is out of attempts.
// l.mu must be held.
func (l *runLoop) recordOutcomeLocked(r *activeRun, o outcome) error {
	if q, ok := o.data.(core.QuestionAskedData); ok {
		q.ID = nextQuestionID(r.state)
		return l.raiseQuestionLocked(r, q)
	}
	if err := r.record(o.typ, o.item, o.data); err != nil {
		return err
	}
	switch o.typ {
	case core.EvItemFailed:
		return l.failedMergeLocked(r, o.item, o.data.(core.ItemFailedData))
	case core.EvItemRework:
		return l.retryLocked(r, o.item)
	}
	return nil
}

// mergeBatch merges j's items one by one on the unit branch tip in the
// integrator's worktree (mergeItems), runs the candidate's checks once,
// then records merge.candidate and moves the unit branch once. When the
// checks fail, it bisects the batch (bisect): the items before the first
// failing one are merged, that one fails with the failing check's log and
// the items after it go back to the queue. When the branch moved
// meanwhile, it merges the items of the candidate again on the new tip;
// the items that could not merge keep their outcome. It returns the
// events that end each item's part in the batch, in the order to record
// them. An error means nothing more is to be recorded (the engine is
// stopping).
func (l *runLoop) mergeBatch(j batchJob) ([]outcome, error) {
	repo := j.r.unit.Repos[j.repo]
	g := gitx.Repo{Dir: repo.Path}
	ref := "refs/heads/" + j.r.unit.UnitBranch
	integ := integratorPath(l.e.home, j.r.cfg, j.r.id, j.repo, repo)
	items := j.items
	var outcomes []outcome
	for {
		tip, err := g.RevParse(ref)
		if err != nil {
			return append(outcomes, failAll(items, "merge: "+err.Error())...), nil
		}
		steps, ended, err := l.mergeItems(j, items, integ, tip)
		if err != nil {
			return nil, err
		}
		outcomes = append(outcomes, ended...)
		good, failure, err := l.testBatch(j, integ, tip, steps)
		if err != nil {
			return nil, err
		}
		if good > 0 && steps[good-1].commit != tip {
			err := l.moveUnitBranch(j, g, ref, tip, steps[:good])
			if errors.Is(err, gitx.ErrRefMoved) {
				l.e.log.Printf("run %s: merge of %s: %v; merging again on the new tip", j.r.id, j.repo, err)
				items = stepItems(steps)
				continue
			}
			if errors.Is(err, errNotRecorded) {
				return nil, err
			}
			if err != nil {
				return append(outcomes, failAll(stepItems(steps), "merge: "+err.Error())...), nil
			}
		}
		for _, s := range steps[:good] {
			outcomes = append(outcomes, outcome{s.item.id, core.EvItemMerged, core.ItemMergedData{Commit: s.commit}})
		}
		if good < len(steps) {
			outcomes = append(outcomes, outcome{steps[good].item.id, core.EvItemFailed, *failure})
			for _, s := range steps[good+1:] {
				outcomes = append(outcomes, outcome{s.item.id, core.EvItemQueued, nil})
			}
		}
		return outcomes, nil
	}
}

// testBatch runs the checks of the candidate merging steps on tip and,
// when they fail, bisects it. It returns how many steps pass, and the
// failure of the step after them when that is not all of them. A candidate
// that adds no commit to tip is not checked. An error means nothing more
// is to be recorded.
func (l *runLoop) testBatch(j batchJob, integ, tip string, steps []mergeStep) (int, *core.ItemFailedData, error) {
	if len(steps) == 0 || steps[len(steps)-1].commit == tip {
		return len(steps), nil, nil
	}
	failure, err := l.checkCandidate(j, integ, tip, steps)
	if err != nil || failure == nil {
		return len(steps), nil, err
	}
	return l.bisect(j, integ, tip, steps, failure)
}

// mergeItems resets the integrator's worktree integ to tip and merges
// items, of j's batch, on it one by one, in order (mergeItem). It returns
// the items merged, in order, and the outcome of those that could not
// merge, which are left out of the candidate; a git failure that stops
// the whole batch fails every one of items. An error means nothing more
// is to be recorded.
func (l *runLoop) mergeItems(j batchJob, items []batchItem, integ, tip string) ([]mergeStep, []outcome, error) {
	if err := gitx.ResetHard(integ, tip); err != nil {
		return nil, failAll(items, "merge: "+err.Error()), nil
	}
	var steps []mergeStep
	var ended []outcome
	head := tip
	for _, it := range items {
		commit, end, err := l.mergeItem(j, integ, head, it, steps)
		if err != nil {
			return nil, nil, err
		}
		if end == nil {
			steps = append(steps, mergeStep{item: it, commit: commit})
			head = commit
			continue
		}
		ended = append(ended, *end)
		if err := gitx.ResetHard(integ, head); err != nil {
			return nil, failAll(items, "merge: "+err.Error()), nil
		}
	}
	return steps, ended, nil
}

// mergeItem merges item it of j with a merge commit on the candidate at
// head in the integrator's worktree integ, after the steps earlier in its
// batch, has the integrator agent resolve conflicts outside owned files
// (resolveConflicts), handles its owned files (applyOwned), has the
// integrator review the overlaps its report names (reviewOverlap), and
// returns the candidate's new commit: the merge commit, or head when the
// item's branch adds nothing (it finished with --no-change). It returns
// the outcome that ends the item's part in the batch instead when it
// can't merge, possibly leaving a merge in progress. A merge with a
// committed resolution or an overlap review writes one merge record
// holding both. An error means nothing more is to be recorded.
func (l *runLoop) mergeItem(j batchJob, integ, head string, it batchItem, earlier []mergeStep) (string, *outcome, error) {
	res, err := gitx.MergeNoFF(integ, it.branch, mergeMessage(it.spec))
	if errors.Is(err, gitx.ErrUpToDate) {
		return head, nil, nil
	}
	if err != nil {
		return "", failedOutcome(it, "merge: "+err.Error()), nil
	}
	rec := newMergeRecord(j, it, []agentcli.Resolution{})
	conflicted := !onlyOwned(j.r.profiles[j.repo], res.Conflicts)
	if conflicted {
		var end *outcome
		if res, rec.Conflicts, end, err = l.resolveConflicts(j, integ, head, it, earlier, res); end != nil || err != nil {
			return "", end, err
		}
	}
	commit, failure, err := l.applyOwned(j, it, integ, head, res)
	if err != nil {
		return "", nil, err
	}
	var end *outcome
	if failure != nil {
		end = &outcome{it.id, core.EvItemFailed, *failure}
	} else if rec.Overlap, end, err = l.reviewOverlap(j, integ, head, commit, it, earlier); err != nil {
		return "", nil, err
	}
	if conflicted || rec.Overlap != nil {
		if err := l.writeMergeRecord(j, rec); err != nil {
			return "", nil, err
		}
	}
	if end != nil {
		return "", end, nil
	}
	return commit, nil, nil
}

// bisect finds the first failing item of steps, whose candidate failed
// its checks with failure: it tests the candidate at the middle of the
// range still in doubt, recording bisect.step, until one merge commit
// separates the last passing candidate from the first failing one. It
// returns the number of steps that pass, which is the index of the failing
// step, and the failure of the candidate ending at that step. An error
// means nothing more is to be recorded.
func (l *runLoop) bisect(j batchJob, integ, tip string, steps []mergeStep, failure *core.ItemFailedData) (int, *core.ItemFailedData, error) {
	good, bad := 0, len(steps) // steps[:good] pass, steps[:bad] fail
	for bad-good > 1 {
		mid := (good + bad) / 2
		goodCommit := tip
		if good > 0 {
			goodCommit = steps[good-1].commit
		}
		if err := l.recordLive(j.r, core.EvBisectStep, "", core.BisectStepData{
			Repo: j.repo, Good: goodCommit, Bad: steps[bad-1].commit, Testing: steps[mid-1].commit,
		}); err != nil {
			return 0, nil, err
		}
		f, err := l.checkCandidate(j, integ, tip, steps[:mid])
		if err != nil {
			return 0, nil, err
		}
		if f == nil {
			good = mid
		} else {
			bad, failure = mid, f
		}
	}
	return good, failure, nil
}

// moveUnitBranch records merge.candidate for steps, which merge on tip,
// and moves the unit branch ref of g from tip to the last step's commit.
// It returns gitx.ErrRefMoved when the branch is no longer at tip, and
// errNotRecorded when the engine is stopping.
func (l *runLoop) moveUnitBranch(j batchJob, g gitx.Repo, ref, tip string, steps []mergeStep) error {
	commit := steps[len(steps)-1].commit
	cand := core.MergeCandidateData{Repo: j.repo, Commit: commit, Base: tip, Commits: map[string]string{}}
	for _, s := range steps {
		cand.Items = append(cand.Items, s.item.id)
		cand.Commits[s.item.id] = s.commit
	}
	if err := l.recordLive(j.r, core.EvMergeCandidate, "", cand); err != nil {
		return err
	}
	fault(FaultMergeAfterCandidate)
	if err := g.UpdateRefCAS(ref, commit, tip); err != nil {
		return err
	}
	fault(FaultMergeAfterUpdateRef)
	return nil
}

// stepItems returns the items of steps, in order.
func stepItems(steps []mergeStep) []batchItem {
	items := make([]batchItem, len(steps))
	for i, s := range steps {
		items[i] = s.item
	}
	return items
}

// failedOutcome is item.failed with reason for it.
func failedOutcome(it batchItem, reason string) *outcome {
	return &outcome{it.id, core.EvItemFailed, core.ItemFailedData{Reason: reason}}
}

// queuedOutcome is item.queued for it.
func queuedOutcome(it batchItem) *outcome {
	return &outcome{it.id, core.EvItemQueued, nil}
}

// failAll returns item.failed with reason for each of items.
func failAll(items []batchItem, reason string) []outcome {
	out := make([]outcome, len(items))
	for i, it := range items {
		out[i] = *failedOutcome(it, reason)
	}
	return out
}

// mergeMessage is "Merge <item-id>: <title>", or "Merge <item-id>" for an
// item without a title.
func mergeMessage(it *model.Item) string {
	if it.Title == "" {
		return "Merge " + it.ID
	}
	return "Merge " + it.ID + ": " + it.Title
}

// recordLive records an event for r under l.mu. It returns errNotRecorded
// when the engine is stopping, the run is broken or it left the loop.
func (l *runLoop) recordLive(r *activeRun, typ, item string, data any) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if !l.liveLocked(r) {
		return errNotRecorded
	}
	return r.record(typ, item, data)
}

// completeRunLocked writes the run report, records unit.complete, drops
// the run (dropRunLocked) and removes its snapshot worktrees; failing to
// remove them is logged. l.mu must be held.
func (l *runLoop) completeRunLocked(r *activeRun) error {
	if err := writeReport(r); err != nil {
		return err
	}
	if err := r.record(core.EvUnitComplete, "", nil); err != nil {
		return err
	}
	l.dropRunLocked(r)
	if err := removeRunWorktrees(r.id, r.unit, isSnapshot); err != nil {
		l.e.log.Printf("run %s: removing snapshots: %v", r.id, err)
	}
	l.e.log.Printf("run %s complete", r.id)
	return nil
}

// dropRunLocked closes the log of r, which has ended (complete or
// cancelled), drops r from the loop and stops watching its unit folder.
// Nothing more is recorded for r. l.mu must be held.
func (l *runLoop) dropRunLocked(r *activeRun) {
	r.log.Close()
	delete(l.active, r.id)
	l.order = slices.DeleteFunc(l.order, func(id string) bool { return id == r.id })
	// The watcher may be waiting on l.mu to record source.changed, so it
	// is stopped once l.mu is released.
	l.wg.Add(1)
	go func() {
		defer l.wg.Done()
		l.e.unwatchUnit(r.id)
	}()
}

// writeReport writes the run's report.md: the merged items, in ID order,
// with their repo, title and merge commit.
func writeReport(r *activeRun) error {
	var b strings.Builder
	fmt.Fprintf(&b, "# Run %s\n\nUnit: %s\n\n## Merged items\n\n", r.id, r.unit.Key)
	merged := 0
	for _, id := range slices.Sorted(maps.Keys(r.unit.Items)) {
		st := r.state.Items[id]
		if st.State != core.ItemMerged {
			continue
		}
		it := r.unit.Items[id]
		fmt.Fprintf(&b, "- %s (%s): %s, %s\n", id, it.Repo, it.Title, st.Commit)
		merged++
	}
	if merged == 0 {
		b.WriteString("none\n")
	}
	return os.WriteFile(filepath.Join(r.dir, ReportFile), []byte(b.String()), 0o600)
}
