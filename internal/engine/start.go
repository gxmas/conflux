package engine

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/gxmas/conflux/internal/agent"
	"github.com/gxmas/conflux/internal/agent/claude"
	"github.com/gxmas/conflux/internal/config"
	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/eventlog"
	"github.com/gxmas/conflux/internal/gitx"
	"github.com/gxmas/conflux/internal/graph"
	"github.com/gxmas/conflux/internal/model"
	"github.com/gxmas/conflux/internal/profile"
	"github.com/gxmas/conflux/internal/rpc"
	"github.com/gxmas/conflux/internal/source/folder"
)

// StartArgs are the arguments of the "start" command. Folder is the unit
// folder; the CLI sends it as an absolute path, since the engine's working
// directory is not the caller's.
type StartArgs struct {
	Folder string `json:"folder"`
}

// StartData is the reply to "start". Warnings are about the run's
// settings; the run starts anyway.
type StartData struct {
	RunID    string   `json:"run_id"`
	Warnings []string `json:"warnings"`
}

// Names used under the Conflux home and in a run's directory.
const (
	WorktreesDir = "worktrees"
	ItemsDir     = "items"
	// BinDir, in a run's directory, holds the conflux-agent and conflux-run
	// symlinks put first on every agent's PATH.
	BinDir         = "bin"
	PromptFile     = "prompt.md"
	TranscriptFile = "transcript.jsonl"
)

// DefaultAgent is the adapter used when the config names none.
const DefaultAgent = claude.Name

// initRuns sets up the run loop and the "start", "answer" and
// "export-proposed" commands. New calls it.
func (e *Engine) initRuns() {
	e.loop = newRunLoop(e)
	e.Handle(rpc.CmdStart, e.handleStart)
	e.Handle(rpc.CmdAnswer, e.handleAnswer)
	e.Handle(rpc.CmdExportProposed, e.handleExportProposed)
}

// RegisterAdapter makes adapter a available under name; config.Agent picks
// the adapter by name. "claude" is available without registering.
func (e *Engine) RegisterAdapter(name string, a agent.Adapter) {
	l := e.loop
	l.mu.Lock()
	defer l.mu.Unlock()
	l.adapters[name] = a
}

// SetConfig makes the engine use c instead of reading the config file at
// each start. Tests use it.
func (e *Engine) SetConfig(c *config.Config) {
	l := e.loop
	l.mu.Lock()
	defer l.mu.Unlock()
	l.cfg = c
}

// MinAgentSlots is the smallest default number of agent slots.
const MinAgentSlots = 2

// AgentSlots returns the machine-wide agent slots for c: the config's
// slots.agents, else half the cores, at least MinAgentSlots.
func AgentSlots(c *config.Config) int {
	if c != nil && c.Slots.Agents > 0 {
		return c.Slots.Agents
	}
	return max(MinAgentSlots, runtime.NumCPU()/2)
}

// handleStart serves "start": StartArgs in, StartData out.
func (e *Engine) handleStart(ctx context.Context, raw json.RawMessage) (any, error) {
	var args StartArgs
	if len(raw) > 0 {
		if err := json.Unmarshal(raw, &args); err != nil {
			return nil, fmt.Errorf("bad args: %w", err)
		}
	}
	if args.Folder == "" {
		return nil, errors.New("no unit folder given")
	}
	return e.Start(ctx, args.Folder)
}

// Start starts a run of the unit folder dir and returns its run ID, with
// a warning when the unit sets a cost limit the adapter can't enforce (it
// reports no cost). It refuses, with one message listing every problem, a
// unit whose graph has problems, that is a draft, or whose repos lack a
// profile. Then it creates the unit branches that don't exist yet and each
// repo's integrator worktree, writes unit.json and run.started, and
// schedules the ready items. Nothing is written inside the unit folder.
func (e *Engine) Start(ctx context.Context, dir string) (StartData, error) {
	l := e.loop
	cfg, err := l.config()
	if err != nil {
		return StartData{}, err
	}
	a, err := l.adapter(cfg)
	if err != nil {
		return StartData{}, err
	}

	u, problems, err := folder.New(cfg).Load(ctx, dir)
	if err != nil {
		return StartData{}, err
	}
	if u.Status == "draft" {
		problems = append(problems, graph.Problem{Field: "status", Message: `the unit is a draft; set status: ready in UNIT.md to start it`})
	}
	profiles, ps := loadProfiles(u, problems, config.ProfileDir())
	problems = append(problems, ps...)
	if len(problems) > 0 {
		graph.SortProblems(problems)
		lines := make([]string, len(problems))
		for i, p := range problems {
			lines[i] = "  - " + p.String()
		}
		return StartData{}, fmt.Errorf("unit %s can't start:\n%s", u.Key, strings.Join(lines, "\n"))
	}
	if id := l.activeRunOf(u.Key); id != "" {
		return StartData{}, fmt.Errorf("unit %s already has an active run: %s", u.Key, id)
	}

	runID, err := newRunID(e.home, u.Name)
	if err != nil {
		return StartData{}, err
	}

	// Unit branches: created from the base branch, or kept when they
	// already exist (a unit started before keeps its merged work).
	baseCommits := map[string]string{}
	for _, name := range repoNames(u) {
		r := u.Repos[name]
		g := gitx.Repo{Dir: r.Path}
		ok, err := g.BranchExists(u.UnitBranch)
		if err != nil {
			return StartData{}, fmt.Errorf("repo %s: %w", name, err)
		}
		if !ok {
			if err := g.CreateBranch(u.UnitBranch, r.Base); err != nil {
				return StartData{}, fmt.Errorf("repo %s: %w", name, err)
			}
		}
		tip, err := g.RevParse("refs/heads/" + u.UnitBranch)
		if err != nil {
			return StartData{}, fmt.Errorf("repo %s: %w", name, err)
		}
		baseCommits[name] = tip
	}
	if err := addIntegrators(e.home, cfg, runID, u, baseCommits); err != nil {
		return StartData{}, err
	}

	runDir := RunDir(e.home, runID)
	if err := WriteUnit(runDir, u); err != nil {
		return StartData{}, err
	}
	if err := l.makeBin(runDir); err != nil {
		return StartData{}, err
	}
	log, err := eventlog.Open(filepath.Join(runDir, core.EventsFile))
	if err != nil {
		return StartData{}, err
	}
	r := &activeRun{
		id:       runID,
		dir:      runDir,
		unit:     u,
		state:    core.NewRun(runID, u),
		log:      log,
		cfg:      cfg,
		profiles: profiles,
		held:     map[string]bool{},
	}
	specs := make(map[string]string, len(u.Items))
	for id, it := range u.Items {
		specs[id] = it.SpecHash
	}
	profileHashes := make(map[string]string, len(profiles))
	for name, p := range profiles {
		profileHashes[name] = p.Hash
	}
	if err := r.record(core.EvRunStarted, "", core.RunStartedData{
		Unit:          u.Name,
		SpecHashes:    specs,
		ProfileHashes: profileHashes,
		BaseCommits:   baseCommits,
	}); err != nil {
		log.Close()
		return StartData{}, err
	}
	if err := l.add(r); err != nil {
		log.Close()
		return StartData{}, err
	}
	e.watchUnit(runID, u.Key)
	e.log.Printf("run %s started for %s", runID, u.Key)
	warnings := startWarnings(u, a.Capabilities())
	for _, w := range warnings {
		e.log.Printf("run %s: warning: %s", runID, w)
	}
	return StartData{RunID: runID, Warnings: warnings}, nil
}

// startWarnings returns the warnings about starting a run of u with an
// adapter that has caps: a cost limit it can't enforce because it reports
// no cost. The list is empty, not nil, when there are none.
func startWarnings(u *model.Unit, caps agent.Capabilities) []string {
	warnings := []string{}
	if limit := u.Settings.Budgets.CostUSD; limit > 0 && !caps.CostReport {
		warnings = append(warnings, fmt.Sprintf("the unit's cost limit ($%.2f) is not enforced: the agent adapter reports no cost", limit))
	}
	return warnings
}

// loadProfiles loads the profile of every repo of u that resolved to a
// directory (repos with a problem already are skipped). A repo with no
// base, an unknown base or no profile is a problem.
func loadProfiles(u *model.Unit, known []graph.Problem, overrideDir string) (map[string]*profile.Profile, []graph.Problem) {
	bad := map[string]bool{}
	for _, p := range known {
		if p.Item == "" && strings.HasPrefix(p.Field, "repos.") {
			bad[strings.TrimPrefix(p.Field, "repos.")] = true
		}
	}
	profiles := map[string]*profile.Profile{}
	var ps []graph.Problem
	for _, name := range repoNames(u) {
		r := u.Repos[name]
		if bad[name] || r.Path == "" {
			continue
		}
		field := "repos." + name
		if r.Base == "" {
			ps = append(ps, graph.Problem{Field: field, Message: fmt.Sprintf("repo %q has no base branch", name)})
			continue
		}
		if _, err := (gitx.Repo{Dir: r.Path}).RevParse(r.Base); err != nil {
			ps = append(ps, graph.Problem{Field: field, Message: fmt.Sprintf("repo %q: base %q not found in %s", name, r.Base, r.Path)})
			continue
		}
		p, err := profile.Load(r.Path, r.Base, name, overrideDir)
		if err != nil {
			ps = append(ps, graph.Problem{Field: field, Message: fmt.Sprintf("repo %q: %v", name, err)})
			continue
		}
		profiles[name] = p
	}
	return profiles, ps
}

func repoNames(u *model.Unit) []string {
	names := make([]string, 0, len(u.Repos))
	for name := range u.Repos {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// runIDTries bounds the random suffixes newRunID tries.
const runIDTries = 16

// newRunID returns "<unit>-<YYYYMMDD>-<4 hex>" for a run directory that
// doesn't exist yet.
func newRunID(home, unit string) (string, error) {
	for range runIDTries {
		var b [2]byte
		if _, err := rand.Read(b[:]); err != nil {
			return "", err
		}
		id := fmt.Sprintf("%s-%s-%s", unit, time.Now().Format("20060102"), hex.EncodeToString(b[:]))
		if _, err := os.Stat(RunDir(home, id)); os.IsNotExist(err) {
			return id, nil
		}
	}
	return "", errors.New("no free run ID")
}

// ItemBranch is the branch of an item's worktree:
// conflux/<run-id>/<item>. It carries the run ID, not the unit name, so it
// never clashes with the default unit branch conflux/<unit> (git can't
// hold both refs/heads/conflux/<unit> and refs/heads/conflux/<unit>/<item>)
// nor with the branches of an earlier run of the same unit.
func ItemBranch(runID, item string) string {
	return "conflux/" + runID + "/" + item
}

// AttemptDir is the output folder of an attempt:
// runs/<run>/items/<item>/attempt-<n>.
func AttemptDir(home, runID, item string, attempt int) string {
	return attemptDirIn(RunDir(home, runID), item, attempt)
}

// attemptDirIn is the output folder of an attempt of the run in runDir.
func attemptDirIn(runDir, item string, attempt int) string {
	return filepath.Join(runDir, ItemsDir, item, fmt.Sprintf("attempt-%d", attempt))
}

// worktreePath is <root>/<run>/<repo>/<item>, where root is the config's
// worktree location for the repo (by normalized remote, then by local
// path), else <home>/worktrees.
func worktreePath(home string, cfg *config.Config, runID, repoName string, r model.RepoRef, item string) string {
	root := filepath.Join(home, WorktreesDir)
	if cfg != nil {
		if key, ok := config.NormalizeRemote(r.Remote); ok && cfg.Worktrees[key] != "" {
			root = cfg.Worktrees[key]
		} else if d := cfg.Worktrees[r.Path]; d != "" {
			root = d
		}
	}
	return filepath.Join(root, runID, repoName, item)
}
