package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/gxmas/conflux/internal/agent"
	"github.com/gxmas/conflux/internal/agent/claude"
	"github.com/gxmas/conflux/internal/agentcli"
	"github.com/gxmas/conflux/internal/config"
	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/eventlog"
	"github.com/gxmas/conflux/internal/gitx"
	"github.com/gxmas/conflux/internal/model"
	"github.com/gxmas/conflux/internal/profile"
)

// runLoop runs the items of the runs started by this engine process. Every
// event of those runs is written under mu, so the engine stays the single
// writer of each log and each run's state matches its log.
//
// Unfinished runs restored from disk at Open join it through reconcile.
type runLoop struct {
	e *Engine

	mu       sync.Mutex
	cfg      *config.Config // nil: read the config file at each start
	adapters map[string]agent.Adapter
	active   map[string]*activeRun
	order    []string // run IDs in start order, for core.Decide
	sessions int      // agent sessions running, machine-wide
	closed   bool
	notify   notifyHub

	ctx    context.Context
	cancel context.CancelFunc
	wg     sync.WaitGroup
}

// activeRun is a run this engine process schedules.
type activeRun struct {
	id, dir string
	unit    *model.Unit
	state   *core.RunState
	log     *eventlog.Log
	cfg     *config.Config // the config the run started with
	// profiles holds the profile of every repo of the unit, by repo name.
	profiles map[string]*profile.Profile
	// held items could not be prepared (their worktree failed); they are
	// not started again in this process.
	held map[string]bool
	// broken is set when the state can no longer follow the log; the run
	// is not scheduled any more.
	broken bool
	// questions keeps what resuming an item after an answer needs.
	questions questionState
	// signals holds, per run notification kind, whether it held at the
	// last notifyRunsLocked.
	signals map[string]bool
	// sessions holds the live agent session of each running item
	// (controls.go).
	sessions map[string]*liveSession
	// interrupted holds the items whose session "pause now" stopped and
	// has ended; they restart on resume.
	interrupted map[string]bool
	// retryOnResume holds the running items whose attempt failed while the
	// run was paused; their next attempt starts on resume.
	retryOnResume map[string]bool
	// finalChecking is set while this process runs the run's final check
	// (finalcheck.go).
	finalChecking bool
}

func newRunLoop(e *Engine) *runLoop {
	ctx, cancel := context.WithCancel(context.Background())
	return &runLoop{
		e:        e,
		adapters: map[string]agent.Adapter{},
		active:   map[string]*activeRun{},
		ctx:      ctx,
		cancel:   cancel,
	}
}

// config returns the config for a start: the one set with SetConfig, else
// the config file read now.
func (l *runLoop) config() (*config.Config, error) {
	l.mu.Lock()
	cfg := l.cfg
	l.mu.Unlock()
	if cfg != nil {
		return cfg, nil
	}
	return config.Load()
}

// adapter returns the adapter cfg.Agent names (DefaultAgent when empty).
// It fails for a name that isn't registered and isn't "claude".
func (l *runLoop) adapter(cfg *config.Config) (agent.Adapter, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.adapterLocked(cfg)
}

// adapterLocked is adapter with l.mu held. The claude adapter is created
// on first use.
func (l *runLoop) adapterLocked(cfg *config.Config) (agent.Adapter, error) {
	name := cfg.Agent
	if name == "" {
		name = DefaultAgent
	}
	if a, ok := l.adapters[name]; ok {
		return a, nil
	}
	if name != claude.Name {
		return nil, fmt.Errorf("unknown agent %q in the engine config", name)
	}
	a := claude.New("")
	l.adapters[name] = a
	return a, nil
}

// activeRunOf returns the ID of the unfinished run of the unit with key, or
// "".
func (l *runLoop) activeRunOf(key string) string {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.activeRunOfLocked(key)
}

func (l *runLoop) activeRunOfLocked(key string) string {
	for _, id := range l.order {
		r := l.active[id]
		if r.unit.Key == key && !r.state.Complete && !r.state.Cancelled {
			return id
		}
	}
	return ""
}

// makeBin creates runDir/bin with conflux-agent and conflux-run symlinks to
// this executable.
func (l *runLoop) makeBin(runDir string) error {
	exe, err := os.Executable()
	if err != nil {
		return err
	}
	bin := filepath.Join(runDir, BinDir)
	if err := os.MkdirAll(bin, 0o700); err != nil {
		return err
	}
	for _, name := range []string{"conflux-agent", "conflux-run"} {
		link := filepath.Join(bin, name)
		os.Remove(link)
		if err := os.Symlink(exe, link); err != nil {
			return err
		}
	}
	return nil
}

// add registers a started run and schedules it. It fails when the engine
// is stopping or the unit already has an active run.
func (l *runLoop) add(r *activeRun) error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.addLocked(r); err != nil {
		return err
	}
	l.scheduleLocked()
	return nil
}

// addLocked registers r without scheduling. It fails when the engine is
// stopping or the unit already has an active run. l.mu must be held.
func (l *runLoop) addLocked(r *activeRun) error {
	if l.closed {
		return errors.New("engine is stopping")
	}
	if id := l.activeRunOfLocked(r.unit.Key); id != "" {
		return fmt.Errorf("unit %s already has an active run: %s", r.unit.Key, id)
	}
	l.active[r.id] = r
	l.order = append(l.order, r.id)
	l.e.mu.Lock()
	l.e.runs[r.id] = r.state
	l.e.mu.Unlock()
	return nil
}

// close stops every session and waits for them; their results are not
// recorded (an interrupted attempt is restarted by the reconcile step).
func (l *runLoop) close() {
	l.mu.Lock()
	if l.closed {
		l.mu.Unlock()
		return
	}
	l.closed = true
	l.cancel()
	l.mu.Unlock()
	l.wg.Wait()
	l.notify.wait()
	l.mu.Lock()
	defer l.mu.Unlock()
	for _, r := range l.active {
		r.log.Close()
	}
}

// record appends an event to the run's log and applies it to the run's
// state. A state that refuses the event marks the run broken.
func (r *activeRun) record(typ, item string, data any) error {
	repo := ""
	if it := r.unit.Items[item]; it != nil {
		repo = it.Repo
	}
	ev, err := r.log.Append(typ, repo, item, data)
	if err != nil {
		return err
	}
	if err := core.Apply(r.state, ev); err != nil {
		r.broken = true
		return err
	}
	return nil
}

// scheduleLocked asks core.Decide what to do, starts the items it names,
// hands merges, the final check and completion to integrateLocked, then notifies runs that
// became complete, stuck or failed their final check. l.mu must be held.
func (l *runLoop) scheduleLocked() {
	if l.closed {
		return
	}
	var runs []*core.RunState
	byID := map[string]*activeRun{}
	slots := 0
	for _, id := range l.order {
		r := l.active[id]
		if r.broken {
			continue
		}
		runs = append(runs, r.state)
		byID[id] = r
		slots = AgentSlots(r.cfg) // the latest run's config wins
	}
	if len(runs) == 0 {
		return
	}
	cmds := core.Decide(runs, core.Limits{Agents: slots}, core.Usage{Agents: l.sessions})
	for _, c := range cmds {
		si, ok := c.(core.StartItem)
		if !ok {
			l.integrateLocked(byID, c)
			continue
		}
		r := byID[si.RunID]
		if r == nil || r.broken || r.held[si.Item] {
			continue
		}
		if err := l.startItemLocked(r, si); err != nil {
			l.e.log.Printf("run %s: item %s: %v", r.id, si.Item, err)
		}
	}
	l.notifyRunsLocked()
}

// startItemLocked prepares the item's worktree, snapshots and attempt
// folder, runs the consumes commands (consume), starts the agent session with its
// time limit and records item.started with the snapshots and the
// session's resume token. A consumes command that fails or changes tracked
// files is recorded as item.started then item.failed, and the item goes to
// retryLocked. When the unit's cost limit is reached, the item
// waits on a cost budget question instead. An item that can't be prepared
// is held (not started again in this process) and nothing is recorded; an
// agent that can't start, or can't get the answer it resumes with, is
// recorded as item.started then item.failed. l.mu must be held.
func (l *runLoop) startItemLocked(r *activeRun, si core.StartItem) error {
	if costExceeded(r.state, si.Item, si.Attempt) {
		return l.budgetExceededLocked(r, si.Item, si.Attempt, core.BudgetExceededData{
			Kind:  core.BudgetCost,
			Limit: r.state.CostLimit(),
			Used:  r.state.CostUSD,
		})
	}
	p, err := l.prepareLocked(r, si)
	if err != nil {
		r.held[si.Item] = true
		return err
	}
	started := core.ItemStartedData{
		Attempt:    si.Attempt,
		Worktree:   p.worktree,
		Branch:     p.branch,
		BaseCommit: p.base,
		Snapshots:  p.snapshots,
		Prompt:     p.prompt,
		Transcript: p.transcript,
	}
	failure, err := l.consume(r.profiles[r.unit.Items[si.Item].Repo], p.worktree, filepath.Join(p.out, ConsumesDir), p.snapshots)
	if err != nil {
		return err
	}
	if failure != nil {
		if err := r.record(core.EvItemStarted, si.Item, started); err != nil {
			return err
		}
		if err := r.record(core.EvItemFailed, si.Item, *failure); err != nil {
			return err
		}
		return l.retryLocked(r, si.Item)
	}
	s, err := l.startSessionLocked(r, si, p)
	if err != nil {
		if rerr := r.record(core.EvItemStarted, si.Item, started); rerr != nil {
			return rerr
		}
		return r.record(core.EvItemFailed, si.Item, core.ItemFailedData{Reason: "agent did not start: " + err.Error()})
	}
	started.ResumeToken = s.ResumeToken()
	if err := r.record(core.EvItemStarted, si.Item, started); err != nil {
		// The attempt isn't in the log, so its session must not run.
		s.Stop(agent.StopNow)
		l.wg.Add(1)
		go func() {
			defer l.wg.Done()
			for range s.Events() {
			}
			s.Wait()
		}()
		return err
	}
	r.questions.keepResumeToken(si.Item, started.ResumeToken)
	r.addSession(si.Item, s)
	l.watchTimeLocked(r, si.Item, r.state.TimeLimit(si.Item))
	l.sessions++
	l.wg.Add(1)
	go l.wait(r, si.Item, si.Attempt, p.out, p.worktree, s)
	fault(FaultItemRunning)
	return nil
}

// prepared is what an attempt starts from.
type prepared struct {
	worktree, branch, base string
	gitDir                 string // the repo's common git dir
	// the read-only snapshots of the other repos the item depends on
	snapshots []core.Snapshot
	// the attempt folder, its prompt and system files, and where the
	// transcript goes
	out, prompt, system, transcript string
}

// prepareLocked returns the item's worktree, placing it with placeWorktree
// at the unit branch tip unless the item already has one, the snapshots of
// the other repos the item depends on (those of the item's latest start
// when si starts the same attempt again, else at their unit branch tips),
// and creates the attempt folder with its prompt and system files. l.mu
// must be held.
func (l *runLoop) prepareLocked(r *activeRun, si core.StartItem) (prepared, error) {
	it := r.unit.Items[si.Item]
	st := r.state.Items[si.Item]
	repo := r.unit.Repos[it.Repo]
	g := gitx.Repo{Dir: repo.Path}
	p := prepared{worktree: st.Worktree, branch: st.Branch, base: st.BaseCommit}
	gitDir, err := g.CommonDir()
	if err != nil {
		return p, err
	}
	p.gitDir = gitDir
	if p.worktree == "" || !isDir(p.worktree) {
		p.worktree = worktreePath(l.e.home, r.cfg, r.id, it.Repo, repo, si.Item)
		p.branch = ItemBranch(r.id, si.Item)
		tip, err := g.RevParse("refs/heads/" + r.unit.UnitBranch)
		if err != nil {
			return p, err
		}
		p.worktree, p.base, err = placeWorktree(g, p.worktree, p.branch, tip)
		if err != nil {
			return p, err
		}
	}

	var pinned []core.Snapshot
	if si.Attempt == st.Attempt {
		pinned = st.Snapshots
	}
	p.snapshots, err = l.snapshotsLocked(r, otherRepos(r.unit, []string{si.Item}, it.Repo), pinned)
	if err != nil {
		return p, err
	}

	p.out = AttemptDir(l.e.home, r.id, si.Item, si.Attempt)
	if err := os.MkdirAll(p.out, 0o700); err != nil {
		return p, err
	}
	p.transcript = filepath.Join(p.out, TranscriptFile)
	p.prompt, p.system, err = r.writePrompts(l.e.home, si, p.out, p.snapshots)
	return p, err
}

// startSessionLocked starts the item agent of attempt p with the adapter
// the run's config names, the model for the item role, the item policy,
// the minimal environment and the unit's remaining cost budget. When the start resumes an answered question,
// the answer goes to the session (resumeTaskLocked); failing to pass it is
// an error. l.mu must be held.
func (l *runLoop) startSessionLocked(r *activeRun, si core.StartItem, p prepared) (agent.Session, error) {
	a, err := l.adapterLocked(r.cfg)
	if err != nil {
		return nil, err
	}
	bin := filepath.Join(r.dir, BinDir)
	task := agent.Task{
		Role:           agent.RoleItem,
		RunID:          r.id,
		ItemID:         si.Item,
		Worktree:       p.worktree,
		PromptFile:     p.prompt,
		SystemFile:     p.system,
		OutDir:         p.out,
		TranscriptPath: p.transcript,
		PathPrepend:    bin,
		Model:          r.cfg.Models.Item,
		Env:            append(agentEnv(l.e.home, bin, p.out, p.worktree, p.base), slotEnv(r.id, si.Item)...),
		Policy:         itemPolicy(p, r.profiles[r.unit.Items[si.Item].Repo], a.Capabilities().Hosts),
		TimeLimit:      r.state.TimeLimit(si.Item) + stopGrace,
		CostLimitUSD:   costLeft(r.state),
	}
	if err := l.resumeTaskLocked(r, si.Item, &task); err != nil {
		return nil, fmt.Errorf("cannot pass the answer to the agent: %w", err)
	}
	if err := r.resumeInterrupted(si, &task, a.Capabilities()); err != nil {
		return nil, fmt.Errorf("cannot pass the interrupted session to the agent: %w", err)
	}
	return a.Start(l.ctx, task)
}

// wait drains and waits for a session, then records its cost and result,
// retries a failed attempt and schedules again. Nothing is recorded once
// the engine is stopping or the run left the loop; a session stopped by
// "pause now" leaves its item running, to restart; a session that ran out
// of time without writing an outcome puts its item on a time budget
// question.
func (l *runLoop) wait(r *activeRun, item string, attempt int, out, wt string, s agent.Session) {
	defer l.wg.Done()
	for range s.Events() {
		// The adapter writes the transcript; the live view is not built yet.
	}
	exit, werr := s.Wait()

	l.mu.Lock()
	defer l.mu.Unlock()
	l.sessions--
	ls := r.endSession(item)
	if l.liveLocked(r) {
		if err := l.sessionEndedLocked(r, item, attempt, out, wt, ls, exit, werr); err != nil {
			l.e.log.Printf("run %s: item %s attempt %d: %v", r.id, item, attempt, err)
		}
	}
	l.scheduleLocked()
}

// sessionEndedLocked records the cost and result of ls, item's session of
// attempt, which ended with exit and werr. l.mu must be held and the run
// live.
func (l *runLoop) sessionEndedLocked(r *activeRun, item string, attempt int, out, wt string, ls liveSession, exit agent.Exit, werr error) error {
	if err := r.spend(item, exit.CostUSD); err != nil {
		return err
	}
	if ls.stopped {
		l.interruptedLocked(r, item)
		return nil
	}
	if ls.timedOut && existing(filepath.Join(out, agentcli.OutcomeFile)) == "" {
		return l.timeExceededLocked(r, item, attempt, time.Since(ls.started))
	}
	if err := l.finishLocked(r, item, out, wt, exit, werr); err != nil {
		return err
	}
	// Only a failed attempt leaves the item running.
	return l.retryLocked(r, item)
}

// finishLocked reads the attempt's outcome.json: "done" gives item.finished
// (at the worktree's HEAD), takes the attempt's proposals and starts the
// item's checks; "ask" puts the item in waiting on a question; anything
// else is item.failed.
func (l *runLoop) finishLocked(r *activeRun, item, out, wt string, exit agent.Exit, werr error) error {
	o, err := readOutcome(out)
	if err != nil {
		return r.record(core.EvItemFailed, item, core.ItemFailedData{
			Reason: "no outcome: " + exitSummary(exit, werr),
			Output: existing(filepath.Join(out, TranscriptFile)),
		})
	}
	if o.Kind == "ask" {
		return l.askLocked(r, item, out, o)
	}
	if o.Kind != "done" {
		return r.record(core.EvItemFailed, item, core.ItemFailedData{
			Reason: fmt.Sprintf("outcome %q is not handled for an item", o.Kind),
			Output: existing(filepath.Join(out, agentcli.OutcomeFile)),
		})
	}
	commit, err := (gitx.Repo{Dir: wt}).RevParse("HEAD")
	if err != nil {
		return r.record(core.EvItemFailed, item, core.ItemFailedData{Reason: "cannot read the worktree's HEAD: " + err.Error()})
	}
	if err := r.record(core.EvItemFinished, item, core.ItemFinishedData{Commit: commit}); err != nil {
		return err
	}
	l.takeProposalsLocked(r, item, out)
	l.startChecksLocked(r, item)
	return nil
}

// readOutcome reads outcome.json from the attempt folder out. A missing or
// unparseable file is an error.
func readOutcome(out string) (agentcli.Outcome, error) {
	var o agentcli.Outcome
	data, err := os.ReadFile(filepath.Join(out, agentcli.OutcomeFile))
	if err != nil {
		return o, err
	}
	return o, json.Unmarshal(data, &o)
}

// exitSummary describes how a session ended, for item.failed.
func exitSummary(exit agent.Exit, werr error) string {
	s := fmt.Sprintf("agent exited with code %d", exit.Code)
	if exit.Interrupted {
		s += " (interrupted)"
	}
	if werr != nil {
		s += ": " + werr.Error()
	}
	return s
}

// existing returns path when the file exists, else "".
func existing(path string) string {
	if _, err := os.Stat(path); err == nil {
		return path
	}
	return ""
}

// isDir reports whether p is an existing directory.
func isDir(p string) bool {
	fi, err := os.Stat(p)
	return err == nil && fi.IsDir()
}

// envKeep are the variables of the engine's environment passed to agents.
// Everything else (tokens, SSH agent, cloud credentials) is left out; the
// adapter adds only the credentials it declares.
var envKeep = []string{"HOME", "USER", "LOGNAME", "SHELL", "TMPDIR", "LANG", "LC_ALL", "LC_CTYPE", "TERM"}

// agentEnv returns an item agent's environment, apart from slotEnv:
// envKeep from the engine's, PATH with bin first, CONFLUX_HOME and the
// conflux-agent variables.
func agentEnv(home, bin, out, wt, base string) []string {
	var env []string
	for _, k := range envKeep {
		if v, ok := os.LookupEnv(k); ok {
			env = append(env, k+"="+v)
		}
	}
	path := bin
	if p := os.Getenv("PATH"); p != "" {
		path += string(os.PathListSeparator) + p
	}
	return append(env,
		"PATH="+path,
		"CONFLUX_HOME="+home,
		agentcli.EnvOut+"="+out,
		agentcli.EnvWorktree+"="+wt,
		agentcli.EnvBase+"="+base,
	)
}

// ErrRunNotActive is returned by RecordEvent for a run this engine process
// doesn't hold open.
var ErrRunNotActive = errors.New("run is not active in this engine")

// RecordEvent appends an event to an active run's log through the run
// loop, the single writer of the logs of the runs it started, and applies
// it to the run's state. item may be empty. It returns ErrRunNotActive
// (wrapped) when the run isn't held open by this process, and an error
// when the append fails or the state refuses the event.
func (e *Engine) RecordEvent(runID, typ, item string, data any) error {
	l := e.loop
	l.mu.Lock()
	defer l.mu.Unlock()
	r := l.active[runID]
	if r == nil || l.closed {
		return fmt.Errorf("%s: %w", runID, ErrRunNotActive)
	}
	return r.record(typ, item, data)
}
