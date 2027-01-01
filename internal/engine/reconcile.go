package engine

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gxmas/conflux/internal/agent"
	"github.com/gxmas/conflux/internal/agentcli"
	"github.com/gxmas/conflux/internal/config"
	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/eventlog"
	"github.com/gxmas/conflux/internal/gitx"
	"github.com/gxmas/conflux/internal/model"
	"github.com/gxmas/conflux/internal/profile"
)

// Resuming after a crash or a restart, per
// docs/design/AUTOMATE-WORK-LOCAL-DESIGN.md section "3." ("resuming after a
// crash, a restart or pause now"): every unfinished run restored at Open
// joins the run loop with its log open, merges cut short are settled
// against the unit branch, and items whose session was cut short restart
// in their kept worktree.

// interruptedMessage is the message a session resumed after a stop gets.
const interruptedMessage = "Conflux stopped while you were working and has restarted. Carry on with the task from where you stopped."

// mergeAgainAnswer is the recommended answer to the question about a merge
// cut short with the unit branch moved elsewhere. Like any answer but
// core.AnswerRetry and core.AnswerDrop, it puts the item back at the front
// of the merge queue.
const mergeAgainAnswer = "merge again"

// logScan is what reconcile needs from a run's log beyond the run's state.
type logScan struct {
	// candidates holds, by repo, the latest merge.candidate of the repo's
	// latest batch; a repo whose latest batch has none is absent.
	candidates map[string]*core.MergeCandidateData
	// interrupted lists, sorted, the items whose last event is
	// item.started: their session was running when the engine stopped.
	interrupted []string
	// tokens holds each item's resume token from its latest item.started.
	tokens map[string]string
	// answered holds, by item, the ID of the latest question answered
	// about it.
	answered map[string]string
}

// scanLog reads a logScan from events.
func scanLog(events []eventlog.Event) (logScan, error) {
	sc := logScan{
		candidates: map[string]*core.MergeCandidateData{},
		tokens:     map[string]string{},
		answered:   map[string]string{},
	}
	last := map[string]string{} // item -> type of its last event
	for _, ev := range events {
		if ev.Item != "" {
			last[ev.Item] = ev.Type
		}
		var err error
		switch ev.Type {
		case core.EvItemStarted:
			var d core.ItemStartedData
			err = json.Unmarshal(ev.Data, &d)
			sc.tokens[ev.Item] = d.ResumeToken
		case core.EvBatchStarted:
			var d core.BatchStartedData
			err = json.Unmarshal(ev.Data, &d)
			delete(sc.candidates, d.Repo)
		case core.EvMergeCandidate:
			var d core.MergeCandidateData
			err = json.Unmarshal(ev.Data, &d)
			sc.candidates[d.Repo] = &d
		case core.EvQuestionAnswered:
			var d core.QuestionAnsweredData
			err = json.Unmarshal(ev.Data, &d)
			if ev.Item != "" {
				sc.answered[ev.Item] = d.ID
			}
		}
		if err != nil {
			return sc, fmt.Errorf("event %d (%s): %w", ev.Seq, ev.Type, err)
		}
	}
	for _, item := range slices.Sorted(maps.Keys(last)) {
		if last[item] == core.EvItemStarted {
			sc.interrupted = append(sc.interrupted, item)
		}
	}
	return sc, nil
}

// reconcile puts restored run id, of unit u and state s, into the run loop
// with its log open, so its events go through record, then settles what a
// stop left half done and schedules the run: merges cut short
// (settleMergeLocked), worktrees of merged items still on disk, items
// whose session or verifying step was cut short (restartLocked, or on
// resume while the unit is paused now), failed attempts with no next
// attempt yet (cutShortSteps), and a final check cut short, which runs
// again (on resume while the unit is paused). The run gets the engine's
// current config.
// It returns an error, and leaves the run out of the loop, when an item's
// repo has no usable profile, the log can't be read or opened, or the unit
// already has an active run.
func (l *runLoop) reconcile(id string, u *model.Unit, s *core.RunState) error {
	cfg, err := l.config()
	if err != nil {
		return err
	}
	profiles, err := restoredProfiles(u)
	if err != nil {
		return err
	}
	dir := RunDir(l.e.home, id)
	path := filepath.Join(dir, core.EventsFile)
	events, err := eventlog.ReadAll(path)
	if err != nil {
		return err
	}
	sc, err := scanLog(events)
	if err != nil {
		return err
	}
	// The links may point at the executable of an older engine.
	if err := l.makeBin(dir); err != nil {
		return err
	}
	log, err := eventlog.Open(path)
	if err != nil {
		return err
	}
	r := &activeRun{
		id:       id,
		dir:      dir,
		unit:     u,
		state:    s,
		log:      log,
		cfg:      cfg,
		profiles: profiles,
		held:     map[string]bool{},
	}
	for item, token := range sc.tokens {
		r.questions.keepResumeToken(item, token)
	}
	for item, qid := range sc.answered {
		if s.Items[item].Resume {
			r.questions.keepAnswered(item, s.Questions[qid])
		}
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	if err := l.addLocked(r); err != nil {
		log.Close()
		return err
	}
	for _, repo := range slices.Sorted(maps.Keys(s.Merging)) {
		if err := l.settleMergeLocked(r, repo, sc.candidates[repo]); err != nil {
			l.e.log.Printf("run %s: repo %s: merge cut short: %v", id, repo, err)
		}
	}
	l.removeMergedWorktreesLocked(r)
	verifying, failed := cutShortSteps(s, sc.interrupted)
	cutShort := append(slices.Clone(sc.interrupted), verifying...)
	if s.PausedNow {
		// Resume restarts them, as after a "pause now" in this process.
		r.interrupted = map[string]bool{}
		for _, item := range cutShort {
			r.interrupted[item] = true
		}
	} else {
		l.restartLocked(r, cutShort)
	}
	for _, item := range failed {
		if err := l.retryLocked(r, item); err != nil {
			l.e.log.Printf("run %s: item %s: %v", r.id, item, err)
		}
	}
	l.resumeFinalCheckLocked(r)
	l.scheduleLocked()
	return nil
}

// cutShortSteps lists, sorted, the items of s whose step a stop cut short
// with no session left to finish it: verifying items, whose checks and
// verifier run again, and running items not in interrupted, whose attempt
// failed and gets its next attempt.
func cutShortSteps(s *core.RunState, interrupted []string) (verifying, failed []string) {
	for _, item := range slices.Sorted(maps.Keys(s.Items)) {
		switch st := s.Items[item]; {
		case st.State == core.ItemVerifying:
			verifying = append(verifying, item)
		case st.State == core.ItemRunning && !slices.Contains(interrupted, item):
			failed = append(failed, item)
		}
	}
	return verifying, failed
}

// restoredProfiles loads the profile of every repo of u for a restored run.
// It fails when an item's repo has no usable profile, since the item's
// agent could not start.
func restoredProfiles(u *model.Unit) (map[string]*profile.Profile, error) {
	profiles, problems := loadProfiles(u, nil, config.ProfileDir())
	if len(problems) > 0 {
		lines := make([]string, len(problems))
		for i, p := range problems {
			lines[i] = p.String()
		}
		return nil, fmt.Errorf("repo profiles: %s", strings.Join(lines, "; "))
	}
	for _, id := range slices.Sorted(maps.Keys(u.Items)) {
		if repo := u.Items[id].Repo; profiles[repo] == nil {
			return nil, fmt.Errorf("item %s: repo %q has no profile", id, repo)
		}
	}
	return profiles, nil
}

// settleMergeLocked settles repo's batch, cut short by a stop, against the
// repo's unit branch. With no merge.candidate (cand nil), or with the
// branch still at the commit the candidate was built on (cand.Base), the
// items go back to the front of the queue. With the branch at the
// candidate, the candidate's items are merged, each at its own commit, and
// the rest of the batch goes back to the queue. With the branch anywhere
// else, the human is asked about each item. l.mu must be held.
func (l *runLoop) settleMergeLocked(r *activeRun, repo string, cand *core.MergeCandidateData) error {
	batch := slices.Clone(r.state.Merging[repo])
	if cand == nil {
		return r.requeue(batch)
	}
	tip, err := gitx.Repo{Dir: r.unit.Repos[repo].Path}.RevParse("refs/heads/" + r.unit.UnitBranch)
	if err != nil {
		return err
	}
	switch tip {
	case cand.Commit:
		for _, item := range cand.Items {
			if err := r.record(core.EvItemMerged, item, core.ItemMergedData{Commit: cand.Commits[item]}); err != nil {
				return err
			}
		}
		return r.requeue(slices.DeleteFunc(batch, func(item string) bool { return slices.Contains(cand.Items, item) }))
	case cand.Base:
		return r.requeue(batch)
	}
	for _, item := range batch {
		if err := l.raiseQuestionLocked(r, core.QuestionAskedData{
			ID:   nextQuestionID(r.state),
			Item: item,
			Text: fmt.Sprintf("The merge of %s into %s (repo %s) was cut short when Conflux stopped, and the branch has moved: it is at %s, not at the merge commit %s nor at the commit %s it was built on. Check the branch, then answer %q to merge the item on the branch as it is now, or %q to drop it.",
				item, r.unit.UnitBranch, repo, tip, cand.Commit, cand.Base, mergeAgainAnswer, core.AnswerDrop),
			Options:        []string{mergeAgainAnswer, core.AnswerDrop},
			Recommendation: mergeAgainAnswer,
		}); err != nil {
			return err
		}
	}
	return nil
}

// requeue records item.queued for each merging item, in order, which puts
// them back at the front of their repo's queue in that order.
func (r *activeRun) requeue(items []string) error {
	for _, item := range items {
		if err := r.record(core.EvItemQueued, item, nil); err != nil {
			return err
		}
	}
	return nil
}

// removeMergedWorktreesLocked removes the worktrees that merged items still
// have, as a merge does once item.merged is recorded. Failures are logged.
// l.mu must be held.
func (l *runLoop) removeMergedWorktreesLocked(r *activeRun) {
	for _, id := range slices.Sorted(maps.Keys(r.state.Items)) {
		st := r.state.Items[id]
		if st.State != core.ItemMerged || st.Worktree == "" || !isDir(st.Worktree) {
			continue
		}
		repo := r.unit.Repos[r.unit.Items[id].Repo]
		if err := (gitx.Repo{Dir: repo.Path}).RemoveWorktree(st.Worktree); err != nil {
			l.e.log.Printf("run %s: item %s: %v", r.id, id, err)
		}
	}
}

// restartLocked restarts those of items that are running, each in its kept
// worktree with its current attempt, which core counts in Interrupted and
// not as an attempt. An item whose session wrote its outcome before it was
// cut short gets that outcome recorded instead, and a failed one its next
// attempt (retryLocked). A verifying item runs its verifying step again,
// checks then verifier. It is for items whose session stopped without a
// result: after a restart (reconcile) or a "pause now". Failures are
// logged. l.mu must be held.
func (l *runLoop) restartLocked(r *activeRun, items []string) {
	for _, item := range items {
		st := r.state.Items[item]
		if st.State == core.ItemVerifying {
			l.startChecksLocked(r, item)
			continue
		}
		if st.State != core.ItemRunning {
			continue
		}
		out := AttemptDir(l.e.home, r.id, item, st.Attempt)
		var err error
		if existing(filepath.Join(out, agentcli.OutcomeFile)) != "" {
			err = l.finishLocked(r, item, out, st.Worktree, agent.Exit{}, nil)
			if err == nil {
				// Only a failed attempt leaves the item running.
				err = l.retryLocked(r, item)
			}
		} else {
			err = l.startItemLocked(r, core.StartItem{RunID: r.id, Item: item, Attempt: st.Attempt})
		}
		if err != nil {
			l.e.log.Printf("run %s: item %s: restart: %v", r.id, item, err)
		}
	}
}

// resumeInterrupted prepares task when si restarts an interrupted attempt
// (the item is still running with that attempt): the task resumes the
// attempt's last session when the adapter can resume and that session
// left a resume token; otherwise the prompt file gets a note pointing at
// the cut-short session's transcript. Other starts are left as they are.
func (r *activeRun) resumeInterrupted(si core.StartItem, task *agent.Task, caps agent.Capabilities) error {
	st := r.state.Items[si.Item]
	if st.State != core.ItemRunning || st.Attempt != si.Attempt {
		return nil
	}
	if token := r.questions.tokens[si.Item]; caps.Resume && token != "" {
		task.ResumeToken, task.ResumeMessage = token, interruptedMessage
		return nil
	}
	return appendFile(task.PromptFile, fmt.Sprintf(
		"\nThis attempt was started before and cut short when Conflux stopped. The transcript of that session is in %s; read it and carry on from where it stopped.\n",
		task.TranscriptPath))
}

// placeWorktree returns the worktree for an item on branch starting from
// tip, and the commit its work starts from, comparing what git holds with
// what the log lacks. A worktree of branch that git lists and that exists
// (made just before a stop, with no item.started) is reused, its work
// starting where branch left tip. A branch whose worktree is gone restarts
// at tip in a new worktree at path. Otherwise branch is created at tip
// with a new worktree at path.
func placeWorktree(g gitx.Repo, path, branch, tip string) (worktree, base string, err error) {
	wts, err := g.Worktrees()
	if err != nil {
		return "", "", err
	}
	for _, wt := range wts {
		if wt.Branch == branch && isDir(wt.Path) {
			base, err := g.MergeBase(tip, branch)
			return wt.Path, base, err
		}
	}
	exists, err := g.BranchExists(branch)
	if err != nil {
		return "", "", err
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return "", "", err
	}
	if exists {
		return path, tip, g.RecreateWorktree(path, branch, tip)
	}
	if err := g.AddWorktree(path, branch, tip); err != nil {
		return "", "", err
	}
	fault(FaultWorktreeAfterAdd)
	return path, tip, nil
}

// appendFile appends text to the existing file at path.
func appendFile(path, text string) error {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0)
	if err != nil {
		return err
	}
	_, werr := f.WriteString(text)
	if err := f.Close(); werr == nil {
		werr = err
	}
	return werr
}
