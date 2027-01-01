package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"time"

	"github.com/gxmas/conflux/internal/agent"
	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/gitx"
	"github.com/gxmas/conflux/internal/model"
	"github.com/gxmas/conflux/internal/rpc"
)

// PauseArgs are the arguments of the "pause" command.
type PauseArgs struct {
	RunID string `json:"run_id"`
	Now   bool   `json:"now"`
}

// RunArgs are the arguments of the "resume", "cancel" and "clean"
// commands.
type RunArgs struct {
	RunID string `json:"run_id"`
}

// liveSession is an agent session running for an item of an active run.
type liveSession struct {
	s agent.Session
	// stopped is set when "pause now" or "cancel" stopped the session, so
	// its end is not read as the attempt's result.
	stopped bool
	// started is when the session started. timer stops the session when
	// its time limit passes, which sets timedOut (watchTimeLocked).
	started  time.Time
	timer    *time.Timer
	timedOut bool
}

// initControls sets up the "pause", "resume", "cancel" and "clean"
// commands. New calls it.
func (e *Engine) initControls() {
	e.Handle(rpc.CmdPause, func(_ context.Context, raw json.RawMessage) (any, error) {
		var args PauseArgs
		if err := decodeArgs(raw, &args); err != nil {
			return nil, err
		}
		return nil, e.Pause(args.RunID, args.Now)
	})
	e.Handle(rpc.CmdResume, runHandler(e.Resume))
	e.Handle(rpc.CmdCancel, runHandler(e.Cancel))
	e.Handle(rpc.CmdClean, runHandler(e.Clean))
}

// runHandler serves a command whose arguments are RunArgs and whose reply
// has no data, by calling do with the run ID.
func runHandler(do func(runID string) error) HandlerFunc {
	return func(_ context.Context, raw json.RawMessage) (any, error) {
		var args RunArgs
		if err := decodeArgs(raw, &args); err != nil {
			return nil, err
		}
		return nil, do(args.RunID)
	}
}

// decodeArgs unmarshals a command's raw arguments into v; empty arguments
// leave v as it is.
func decodeArgs(raw json.RawMessage, v any) error {
	if len(raw) == 0 {
		return nil
	}
	if err := json.Unmarshal(raw, v); err != nil {
		return fmt.Errorf("bad args: %w", err)
	}
	return nil
}

// Pause records unit.paused for run runID: nothing new starts or merges.
// Without now, running items finish and wait in the merge queue. With now,
// their sessions are stopped at once and the items stay running with
// their worktrees kept; Resume restarts them. It returns ErrRunNotActive
// (wrapped) for a run this engine process doesn't schedule, and an error
// when the run is already paused that way or the event can't be recorded.
func (e *Engine) Pause(runID string, now bool) error {
	l := e.loop
	l.mu.Lock()
	defer l.mu.Unlock()
	r, err := l.schedulableLocked(runID)
	if err != nil {
		return err
	}
	if r.state.Paused && (r.state.PausedNow || !now) {
		return fmt.Errorf("run %s is already paused", runID)
	}
	if err := r.record(core.EvUnitPaused, "", core.UnitPausedData{Now: now}); err != nil {
		return err
	}
	if now {
		r.stopSessions()
	}
	return nil
}

// Resume records unit.resumed for paused run runID, restarts the items
// "pause now" stopped, starts the next attempt of items that failed while
// paused, runs again a final check "pause now" stopped, and schedules the
// run again. It returns
// ErrRunNotActive (wrapped) for a run this engine process doesn't
// schedule, and an error when the run isn't paused or the event can't be
// recorded.
func (e *Engine) Resume(runID string) error {
	l := e.loop
	l.mu.Lock()
	defer l.mu.Unlock()
	r, err := l.schedulableLocked(runID)
	if err != nil {
		return err
	}
	if !r.state.Paused {
		return fmt.Errorf("run %s is not paused", runID)
	}
	if err := r.record(core.EvUnitResumed, "", nil); err != nil {
		return err
	}
	l.restartInterruptedLocked(r)
	l.retryPausedLocked(r)
	l.resumeFinalCheckLocked(r)
	l.scheduleLocked()
	return nil
}

// Cancel records unit.cancelled for run runID, stops every session of the
// run at once and drops the run from the run loop. Branches and worktrees
// are kept; Clean removes the worktrees. It returns ErrRunNotActive
// (wrapped) for a run this engine process doesn't schedule, and an error
// when the event can't be recorded.
func (e *Engine) Cancel(runID string) error {
	l := e.loop
	l.mu.Lock()
	defer l.mu.Unlock()
	r, err := l.schedulableLocked(runID)
	if err != nil {
		return err
	}
	if err := r.record(core.EvUnitCancelled, "", nil); err != nil {
		return err
	}
	r.stopSessions()
	l.dropRunLocked(r)
	l.e.log.Printf("run %s cancelled", r.id)
	return nil
}

// Clean removes the worktrees of complete or cancelled run runID (the
// integrator's and the items', with any changes in them) and its run
// directory. Branches are kept. It refuses a run that is active in this
// engine process, unknown, or neither complete nor cancelled.
func (e *Engine) Clean(runID string) error {
	l := e.loop
	l.mu.Lock()
	_, active := l.active[runID]
	l.mu.Unlock()
	if active {
		return fmt.Errorf("run %s is active; cancel it first", runID)
	}
	s, ok := e.Run(runID)
	if !ok {
		return fmt.Errorf("unknown run %s", runID)
	}
	if !s.Complete && !s.Cancelled {
		return fmt.Errorf("run %s is %s; only a complete or cancelled run can be cleaned", runID, s.UnitState())
	}
	if err := removeRunWorktrees(runID, s.Unit, func(string) bool { return true }); err != nil {
		return err
	}
	if err := os.RemoveAll(RunDir(e.home, runID)); err != nil {
		return err
	}
	e.mu.Lock()
	delete(e.runs, runID)
	e.mu.Unlock()
	e.log.Printf("run %s cleaned", runID)
	return nil
}

// removeRunWorktrees force-removes, in every repo of u, the worktrees of
// run runID whose name match accepts, then the run's directories that held
// them once they are empty. A run's worktrees are found by their path,
// <root>/<run>/<repo>/<name>, so the config that placed them is not
// needed.
func removeRunWorktrees(runID string, u *model.Unit, match func(name string) bool) error {
	repoDirs := map[string]bool{}
	for _, name := range repoNames(u) {
		g := gitx.Repo{Dir: u.Repos[name].Path}
		wts, err := g.Worktrees()
		if err != nil {
			return fmt.Errorf("repo %s: %w", name, err)
		}
		for _, wt := range wts {
			repoDir := filepath.Dir(wt.Path)
			if filepath.Base(repoDir) != name || filepath.Base(filepath.Dir(repoDir)) != runID || !match(filepath.Base(wt.Path)) {
				continue
			}
			if err := g.ForceRemoveWorktree(wt.Path); err != nil {
				return fmt.Errorf("repo %s: %w", name, err)
			}
			repoDirs[repoDir] = true
		}
	}
	// os.Remove takes only empty directories: each repo's directory goes,
	// then the run's once the last repo's is gone.
	for dir := range repoDirs {
		os.Remove(dir)
		os.Remove(filepath.Dir(dir))
	}
	return nil
}

// stopSessions stops every live session of r at once. Their items stay
// running.
func (r *activeRun) stopSessions() {
	for _, ls := range r.sessions {
		ls.stopped = true
		ls.s.Stop(agent.StopNow)
	}
}

// addSession registers s as item's live session.
func (r *activeRun) addSession(item string, s agent.Session) {
	if r.sessions == nil {
		r.sessions = map[string]*liveSession{}
	}
	r.sessions[item] = &liveSession{s: s}
}

// endSession forgets item's live session, stops its time limit timer and
// returns it; the zero liveSession when item has none.
func (r *activeRun) endSession(item string) liveSession {
	ls := r.sessions[item]
	if ls == nil {
		return liveSession{}
	}
	delete(r.sessions, item)
	if ls.timer != nil {
		ls.timer.Stop()
	}
	return *ls
}

// liveLocked reports whether events may still be recorded for r: the
// engine isn't stopping, r isn't broken, and r is still in the loop (not
// complete or cancelled). l.mu must be held.
func (l *runLoop) liveLocked(r *activeRun) bool {
	return !l.closed && !r.broken && l.active[r.id] == r
}

// interruptedLocked notes that item's session, stopped by "pause now", has
// ended: the item stays running and restarts on resume, or now when the
// run was resumed while the session was ending. l.mu must be held.
func (l *runLoop) interruptedLocked(r *activeRun, item string) {
	if r.interrupted == nil {
		r.interrupted = map[string]bool{}
	}
	r.interrupted[item] = true
	if !r.state.Paused {
		l.restartInterruptedLocked(r)
	}
}

// restartInterruptedLocked starts again every item of r whose session
// "pause now" stopped and has ended, through restartLocked: in its kept
// worktree with the same attempt, or with the outcome the session wrote
// before it stopped. l.mu must be held.
func (l *runLoop) restartInterruptedLocked(r *activeRun) {
	items := slices.Sorted(maps.Keys(r.interrupted))
	clear(r.interrupted)
	l.restartLocked(r, items)
}
