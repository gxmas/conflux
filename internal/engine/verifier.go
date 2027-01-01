package engine

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/gxmas/conflux/internal/agent"
	"github.com/gxmas/conflux/internal/agentcli"
	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/gitx"
	"github.com/gxmas/conflux/internal/model"
	"github.com/gxmas/conflux/internal/profile"
	"github.com/gxmas/conflux/internal/prompt"
)

// The verifier agent, per docs/design/AUTOMATE-WORK-LOCAL-DESIGN.md
// ("Decision: the verifier agent"): once an item's checks pass, a fresh
// agent judges the item against its spec's Acceptance section, in a
// read-only worktree at the item's commit. The item keeps its agent slot
// until the verdict.

const (
	// VerifierDir, in an attempt folder, is the verifier's output folder
	// ($CONFLUX_OUT): its prompt and system files, transcript, findings
	// and outcome.
	VerifierDir = "verifier"
	// RejectionFile, in an attempt folder, holds why the verifier failed
	// the attempt: its findings, or how it ended without a verdict.
	// verify.failed points at it and the next attempt's prompt shows it.
	RejectionFile = "verify-failed.md"
)

// verifyWorktreePrefix names an item's verifier worktree,
// <worktrees>/<run>/<repo>/<prefix><item>, next to the item worktrees.
const verifyWorktreePrefix = "_verify-"

// errPausedNow is returned by runVerifier when the run is paused now.
var errPausedNow = errors.New("run is paused now; the item verifies again on resume")

// verdictPass is the verdict of a verifier that passes the item.
const verdictPass = "pass"

// verifierOn reports whether u's items are verified by an agent: yes
// unless the unit sets verifier to false.
func verifierOn(u *model.Unit) bool {
	return u.Settings.Verifier == nil || *u.Settings.Verifier
}

// runVerifier records verify.started for item it, whose status was st when
// it finished and whose checks passed, then runs the verifier session in a
// detached worktree at st.Commit, registered as the item's live session so
// "pause now" and "cancel" stop it, records the session's cost
// (cost.spent), and removes that worktree when the session ends. It returns how the session ended, for when it wrote no
// verdict; a verifier that can't start ends that way too. An error means
// nothing more is to be recorded; errPausedNow means the run is paused now
// and the item was put back to verify again on resume.
func (l *runLoop) runVerifier(r *activeRun, it *model.Item, st core.ItemStatus, checks []check) (string, error) {
	item := it.ID
	out := filepath.Join(AttemptDir(l.e.home, r.id, item, st.Attempt), VerifierDir)

	l.mu.Lock()
	if !l.liveLocked(r) {
		l.mu.Unlock()
		return "", errNotRecorded
	}
	if r.state.PausedNow {
		l.interruptedLocked(r, item)
		l.mu.Unlock()
		return "", errPausedNow
	}
	repo := r.unit.Repos[it.Repo]
	g := gitx.Repo{Dir: repo.Path}
	wt := worktreePath(l.e.home, r.cfg, r.id, it.Repo, repo, verifyWorktreePrefix+item)
	if err := r.record(core.EvVerifyStarted, item, nil); err != nil {
		l.mu.Unlock()
		return "", err
	}
	s, err := l.startVerifierLocked(r, it, st, g, wt, out, checks)
	if err == nil {
		r.addSession(item, s)
	}
	l.mu.Unlock()
	var ended string
	if err != nil {
		ended = "the verifier did not start: " + err.Error()
	} else {
		for range s.Events() {
		}
		exit, werr := s.Wait()
		ended = exitSummary(exit, werr)
		l.mu.Lock()
		if l.liveLocked(r) {
			if err := r.spend(item, exit.CostUSD); err != nil {
				l.e.log.Printf("run %s: verifier of %s: %v", r.id, item, err)
			}
		}
		l.mu.Unlock()
	}
	if err := removeVerifyWorktree(g, wt); err != nil {
		l.e.log.Printf("run %s: verifier of %s: %v", r.id, item, err)
	}
	return ended, nil
}

// startVerifierLocked places the verifier worktree wt at st.Commit,
// replacing one a stop left behind, clears the output folder out and
// writes the verifier's prompt there, then starts the session with the
// adapter the run's config names, the verifier model and verifierPolicy.
// l.mu must be held.
func (l *runLoop) startVerifierLocked(r *activeRun, it *model.Item, st core.ItemStatus, g gitx.Repo, wt, out string, checks []check) (agent.Session, error) {
	a, err := l.adapterLocked(r.cfg)
	if err != nil {
		return nil, err
	}
	if err := removeVerifyWorktree(g, wt); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(filepath.Dir(wt), 0o700); err != nil {
		return nil, err
	}
	if err := g.AddDetachedWorktree(wt, st.Commit); err != nil {
		return nil, err
	}
	attempt := filepath.Dir(out)
	// A rejection from a verifier a stop cut short is not this verdict.
	if err := os.Remove(filepath.Join(attempt, RejectionFile)); err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	if err := os.RemoveAll(out); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(out, 0o700); err != nil {
		return nil, err
	}
	diff, err := g.Diff(st.BaseCommit, st.Commit)
	if err != nil {
		return nil, err
	}
	report, _ := os.ReadFile(filepath.Join(attempt, agentcli.ReportFile))
	system, text := prompt.VerifierPrompt(it.Spec, diff, string(report), checkResults(checks))
	promptPath, systemPath, err := writePromptFiles(out, system, text)
	if err != nil {
		return nil, err
	}
	bin := filepath.Join(r.dir, BinDir)
	return a.Start(l.ctx, agent.Task{
		Role:           agent.RoleVerifier,
		RunID:          r.id,
		ItemID:         it.ID,
		Worktree:       wt,
		PromptFile:     promptPath,
		SystemFile:     systemPath,
		OutDir:         out,
		TranscriptPath: filepath.Join(out, TranscriptFile),
		PathPrepend:    bin,
		Model:          r.cfg.Models.Verifier,
		Env:            append(agentEnv(l.e.home, bin, out, wt, st.BaseCommit), slotEnv(r.id, it.ID)...),
		Policy:         verifierPolicy(out, r.profiles[it.Repo], a.Capabilities().Hosts),
		TimeLimit:      r.unit.Settings.Budgets.AttemptTime,
	})
}

// verifierPolicy is a verifier's permission policy: it may write only to
// its output folder out, reach the adapter's hosts and the profile's
// network hosts, and run anything but DenyCommands. prof must not be nil.
func verifierPolicy(out string, prof *profile.Profile, adapterHosts []string) agent.Policy {
	return agent.Policy{
		WriteDirs:    []string{out},
		DenyCommands: DenyCommands,
		AllowHosts:   agentHosts(prof, adapterHosts),
	}
}

// removeVerifyWorktree removes the verifier worktree at wt when it exists.
func removeVerifyWorktree(g gitx.Repo, wt string) error {
	if !isDir(wt) {
		return nil
	}
	return g.ForceRemoveWorktree(wt)
}

// checkResults describes checks, which all passed, for the verifier's
// prompt; "" when there were none.
func checkResults(checks []check) string {
	var b strings.Builder
	for _, c := range checks {
		fmt.Fprintf(&b, "- %s `%s`: passed\n", c.kind, c.command)
	}
	return b.String()
}

// judgeLocked records the verdict the verifier of item's attempt wrote:
// verify.passed then item.queued on a pass; otherwise, a fail or no
// verdict (ended tells how the session ended), it writes RejectionFile,
// records verify.failed pointing at it and starts the next attempt
// through retryLocked. l.mu must be held.
func (l *runLoop) judgeLocked(r *activeRun, item string, attempt int, ended string) error {
	dir := AttemptDir(l.e.home, r.id, item, attempt)
	out := filepath.Join(dir, VerifierDir)
	verdict, findings := readVerdict(out)
	if verdict == verdictPass {
		if err := r.record(core.EvVerifyPassed, item, nil); err != nil {
			return err
		}
		return r.record(core.EvItemQueued, item, nil)
	}
	if verdict == "" {
		findings = fmt.Sprintf("The verifier ended without a verdict (%s), which counts as a fail.\n", ended)
	}
	rejection := "## Verifier findings\n\n" + findings
	path := filepath.Join(dir, RejectionFile)
	if err := os.WriteFile(path, []byte(rejection), 0o600); err != nil {
		return err
	}
	if err := r.record(core.EvVerifyFailed, item, core.VerifyFailedData{Findings: path}); err != nil {
		return err
	}
	return l.retryLocked(r, item)
}

// readVerdict returns the verdict the verifier wrote to its output folder
// out, with its findings; verdict is "" when it wrote none.
func readVerdict(out string) (verdict, findings string) {
	o, err := readOutcome(out)
	if err != nil || o.Kind != "verdict" {
		return "", ""
	}
	data, err := os.ReadFile(filepath.Join(out, agentcli.FindingsFile))
	if err != nil {
		return "", ""
	}
	return o.Verdict, string(data)
}

// readRejection returns what RejectionFile holds in the attempt folder
// dir, or "" when it has none.
func readRejection(dir string) string {
	data, _ := os.ReadFile(filepath.Join(dir, RejectionFile))
	return string(data)
}
