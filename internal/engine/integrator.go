package engine

import (
	"errors"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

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

// ConflictReason is the item.failed reason of an item whose merge
// conflicts with the unit branch.
const ConflictReason = "conflict"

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
// StartItem: StartMerge merges the first queued item of a repo (batches of
// one). StartFinalCheck and CompleteRun both complete the run, as there is
// no final check in this version. l.mu must be held.
func (l *runLoop) integrateLocked(byID map[string]*activeRun, c core.Command) {
	var runID string
	var do func(*activeRun) error
	switch c := c.(type) {
	case core.StartMerge:
		runID = c.RunID
		do = func(r *activeRun) error { return l.startMergeLocked(r, c.Repo, c.Items[0]) }
	case core.StartFinalCheck:
		runID = c.RunID
		do = l.completeRunLocked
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

// mergeJob is one item to merge into its repo's unit branch. message is
// taken under l.mu, as an accepted proposal can add to the unit's items
// while the merge runs.
type mergeJob struct {
	r                *activeRun
	repo, item       string
	branch, worktree string      // the item's branch and worktree
	attempt          int         // the item's attempt that finished
	spec             *model.Item // the item, read under l.mu when the merge starts
}

// startMergeLocked records batch.started for item alone and merges it in
// the background. l.mu must be held.
func (l *runLoop) startMergeLocked(r *activeRun, repo, item string) error {
	if err := r.record(core.EvBatchStarted, "", core.BatchStartedData{Repo: repo, Items: []string{item}}); err != nil {
		return err
	}
	st := r.state.Items[item]
	l.wg.Add(1)
	go l.merge(mergeJob{r: r, repo: repo, item: item, branch: st.Branch, worktree: st.Worktree, attempt: st.Attempt, spec: r.unit.Items[item]})
	return nil
}

// merge merges j's item, records item.merged or item.failed (asking about
// an item out of attempts or whose owned-file handler failed), schedules again and, once merged, removes the
// item's worktree. Nothing is recorded once the engine is stopping.
func (l *runLoop) merge(j mergeJob) {
	defer l.wg.Done()
	typ, data, err := l.mergeItem(j)
	if err != nil {
		l.e.log.Printf("run %s: merge of %s stopped: %v", j.r.id, j.item, err)
		return
	}

	l.mu.Lock()
	if !l.liveLocked(j.r) {
		l.mu.Unlock()
		return
	}
	err = j.r.record(typ, j.item, data)
	if err == nil && typ == core.EvItemFailed {
		err = l.failedMergeLocked(j.r, j.item, data.(core.ItemFailedData))
	}
	l.scheduleLocked()
	l.mu.Unlock()
	if err != nil {
		l.e.log.Printf("run %s: item %s: %v", j.r.id, j.item, err)
		return
	}
	if typ != core.EvItemMerged {
		return
	}
	repo := j.r.unit.Repos[j.repo]
	if err := (gitx.Repo{Dir: repo.Path}).RemoveWorktree(j.worktree); err != nil {
		l.e.log.Printf("run %s: item %s: %v", j.r.id, j.item, err)
	}
}

// mergeItem merges j's item on the unit branch tip in the integrator's
// worktree, handles its owned files (applyOwned), runs the candidate's
// checks, records merge.candidate and moves
// the unit branch to the merge commit. When the branch moved meanwhile, it
// starts again on the new tip. It returns the event that ends the merge:
// item.merged (at the tip itself when the item's branch adds nothing), or
// item.failed for a conflict, a failed handler or check (with its log) or
// a git failure. An error means nothing more is to be recorded (the engine is
// stopping).
func (l *runLoop) mergeItem(j mergeJob) (string, any, error) {
	repo := j.r.unit.Repos[j.repo]
	g := gitx.Repo{Dir: repo.Path}
	ref := "refs/heads/" + j.r.unit.UnitBranch
	integ := integratorPath(l.e.home, j.r.cfg, j.r.id, j.repo, repo)
	prof := j.r.profiles[j.repo]
	failed := func(reason string) (string, any, error) {
		return core.EvItemFailed, core.ItemFailedData{Reason: reason}, nil
	}
	for {
		tip, err := g.RevParse(ref)
		if err != nil {
			return failed("merge: " + err.Error())
		}
		if err := gitx.ResetHard(integ, tip); err != nil {
			return failed("merge: " + err.Error())
		}
		test, err := g.MergeTree(tip, j.branch)
		if err != nil {
			return failed("merge: " + err.Error())
		}
		// Conflicts in owned files are resolved by applyOwned.
		if !onlyOwned(prof, test.Conflicts) {
			return failed(ConflictReason)
		}
		res, err := gitx.MergeNoFF(integ, j.branch, mergeMessage(j.spec))
		if errors.Is(err, gitx.ErrUpToDate) {
			// An item finished with --no-change: its branch adds nothing,
			// so it is merged at the tip with no merge commit.
			return core.EvItemMerged, core.ItemMergedData{Commit: tip}, nil
		}
		if err != nil {
			return failed("merge: " + err.Error())
		}
		if !onlyOwned(prof, res.Conflicts) {
			return failed(ConflictReason)
		}
		commit, failure, err := l.applyOwned(j, integ, tip, res)
		if err != nil {
			return "", nil, err
		}
		if failure != nil {
			return core.EvItemFailed, *failure, nil
		}
		failure, err = l.checkCandidate(j, integ, tip, commit)
		if err != nil {
			return "", nil, err
		}
		if failure != nil {
			return core.EvItemFailed, *failure, nil
		}
		if err := l.recordLive(j.r, core.EvMergeCandidate, "", core.MergeCandidateData{
			Repo: j.repo, Commit: commit, Items: []string{j.item},
		}); err != nil {
			return "", nil, err
		}
		fault(FaultMergeAfterCandidate)
		err = g.UpdateRefCAS(ref, commit, tip)
		if errors.Is(err, gitx.ErrRefMoved) {
			l.e.log.Printf("run %s: merge of %s: %v; merging again on the new tip", j.r.id, j.item, err)
			continue
		}
		if err != nil {
			return failed("merge: " + err.Error())
		}
		fault(FaultMergeAfterUpdateRef)
		return core.EvItemMerged, core.ItemMergedData{Commit: commit}, nil
	}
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

// completeRunLocked writes the run report, records unit.complete and
// drops the run (dropRunLocked). l.mu must be held.
func (l *runLoop) completeRunLocked(r *activeRun) error {
	if err := writeReport(r); err != nil {
		return err
	}
	if err := r.record(core.EvUnitComplete, "", nil); err != nil {
		return err
	}
	l.dropRunLocked(r)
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
