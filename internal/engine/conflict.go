package engine

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gxmas/conflux/internal/agent"
	"github.com/gxmas/conflux/internal/agentcli"
	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/gitx"
	"github.com/gxmas/conflux/internal/model"
	"github.com/gxmas/conflux/internal/profile"
	"github.com/gxmas/conflux/internal/prompt"
)

// The integrator agent for text conflicts, per
// docs/design/AUTOMATE-WORK-LOCAL-DESIGN.md ("Decision: the integrator
// agent"): when an item's merge conflicts outside owned files, an
// integrator session in the repo's integrator worktree sorts and resolves
// the conflicts, then the engine builds, stages and commits the
// resolution. The session takes no agent slot, and no heavy-step slot
// either: the builds it runs through conflux-run take their own.

const (
	// MergesDir, in a run's directory, holds the merge records: one
	// <n>.json MergeRecord per integrator session the engine acted on,
	// numbered from 1.
	MergesDir = "merges"
	// ReworkFile, in an attempt folder, holds the notes of the integrator
	// that sent the item back. item.rework points at it and the next
	// attempt's prompt shows it.
	ReworkFile = "rework.md"
)

// integratorOutPrefix names the output folders of the integrator sessions
// on an item's merge, conflict and overlap review alike,
// <attempt folder>/<prefix><k>, numbered from 1.
const integratorOutPrefix = "integrator-"

// maxIntegratorSessions is how many integrator sessions may fail on one
// task, a conflict or an overlap review, before it becomes a question.
const maxIntegratorSessions = 2

// Outcome and resolution kinds the engine acts on.
const (
	outcomeDone   = "done"
	outcomeRework = "rework"
	kindIntent    = "intent"
)

// conflictMarkers start the lines git leaves around a conflict.
var conflictMarkers = [][]byte{[]byte("<<<<<<<"), []byte(">>>>>>>")}

// conflictAnswerHelp ends a question about an item's conflicts.
const conflictAnswerHelp = "Answer retry to send the item back to its agent, drop to drop it, or say which change wins: the item then merges again, with your answer given to the integrator."

// errStopped is returned by runIntegratorSession when "pause now" stopped
// the session.
var errStopped = errors.New("the integrator session was stopped by pause now")

// MergeRecord is a merge record, <run>/merges/<n>.json: what the
// integrator did merging Items into Repo's unit branch. Conflicts are the
// conflicts it recorded, and how it resolved each, or why it could not;
// empty when the merge had none. Overlap is the overlap review that
// followed the merge, resolved conflicts or not; nil when there was none.
// One merge has one record, holding both when it had both.
type MergeRecord struct {
	Repo      string                `json:"repo"`
	Items     []string              `json:"items"`
	Conflicts []agentcli.Resolution `json:"conflicts"`
	Overlap   *OverlapReview        `json:"overlap,omitempty"`
}

// OverlapReview is the overlap review of a merge record: the integrator
// checked the item against Items, the merged items its report names, and
// ended with Outcome, "done" or "rework", leaving its report or its notes
// in its output folder Output.
type OverlapReview struct {
	Items   []string `json:"items"`
	Outcome string   `json:"outcome"`
	Output  string   `json:"output"`
}

// resolveConflicts has integrator sessions resolve the conflicts outside
// owned files of res, the merge of item it on head, after the steps
// earlier in its batch, left in progress in integ. A session that ends
// with done and passes checkResolution is committed (commitResolution):
// the merge result to go on with and the session's resolutions, for the
// caller's merge record, are returned. A rework outcome sends the item
// back (reworkOutcome); an intent resolution, or maxIntegratorSessions
// failed sessions, become a question; a rework or an intent writes a merge
// record. A session "pause now" stopped puts the item back in the queue.
// Otherwise the outcome returned ends the item's part in its batch. An
// error means nothing more is to be recorded.
func (l *runLoop) resolveConflicts(j batchJob, integ, head string, it batchItem, earlier []mergeStep, res gitx.MergeResult) (gitx.MergeResult, []agentcli.Resolution, *outcome, error) {
	prof := j.r.profiles[j.repo]
	conflicts := slices.DeleteFunc(slices.Clone(res.Conflicts), prof.IsOwned)
	sides := l.conflictSides(j, it, earlier)
	hunks, err := gitx.ConflictDiff(integ, conflicts)
	if err != nil {
		// The prompt then points the integrator at git status.
		l.e.log.Printf("run %s: merge of %s: %v", j.r.id, it.id, err)
	}
	var failures []string
	for len(failures) < maxIntegratorSessions {
		if len(failures) > 0 {
			// Each session starts from the conflicted merge.
			var err error
			if err = gitx.ResetHard(integ, head); err == nil {
				res, err = gitx.MergeNoFF(integ, it.branch, mergeMessage(it.spec))
			}
			if err != nil {
				return res, nil, failedOutcome(it, "merge: "+err.Error()), nil
			}
		}
		out, ended, err := l.runIntegrator(j, integ, head, it, prompt.KindConflict, hunks, sides, failures)
		if errors.Is(err, errStopped) {
			return res, nil, queuedOutcome(it), nil
		}
		if err != nil {
			return res, nil, nil, err
		}
		o, oerr := readOutcome(out)
		resolutions := readResolutions(out)
		if oerr == nil && o.Kind == outcomeRework {
			if err := l.writeMergeRecord(j, newMergeRecord(j, it, resolutions)); err != nil {
				return res, nil, nil, err
			}
			end, err := l.reworkOutcome(j, it, out)
			return res, nil, end, err
		}
		if intents := intentResolutions(resolutions); len(intents) > 0 {
			return res, nil, intentQuestion(it, intents), l.writeMergeRecord(j, newMergeRecord(j, it, resolutions))
		}
		failure := "the integrator ended without conflux-agent done: " + ended
		if oerr == nil && o.Kind == outcomeDone {
			if failure, err = l.checkResolution(j, integ, it.id, out, conflicts, resolutions); err != nil {
				return res, nil, nil, err
			}
		}
		if failure != "" {
			failures = append(failures, failure)
			continue
		}
		if res, err = commitResolution(integ, prof, mergeMessage(it.spec), res.Conflicts); err != nil {
			return res, nil, failedOutcome(it, "merge: "+err.Error()), nil
		}
		return res, resolutions, nil, nil
	}
	return res, nil, &outcome{it.id, core.EvQuestionAsked, mergeQuestion(it, fmt.Sprintf(
		"The integrator failed %d times to resolve the conflicts merging item %s, in %s.\n%s",
		len(failures), it.id, strings.Join(conflicts, ", "), conflictAnswerHelp), strings.Join(failures, "\n"))}, nil
}

// runIntegrator starts an integrator session of kind (prompt.KindConflict
// or prompt.KindOverlap) in integ, on the merge of item it on head there,
// through runIntegratorSession. Its prompt has material (the conflicting
// hunks or the merge's diff), sides, the unit goal, the human's answers to
// questions about the item, and failures, why the earlier sessions on the
// task failed. It returns the session's output folder and how the session
// ended; a session that can't start ends that way. It returns errStopped
// when "pause now" stopped the session; any other error means nothing more
// is to be recorded.
func (l *runLoop) runIntegrator(j batchJob, integ, head string, it batchItem, kind, material string, sides []prompt.Side, failures []string) (out, ended string, err error) {
	r := j.r
	attempt := AttemptDir(l.e.home, r.id, it.id, it.attempt)
	out, err = createNext(func(k int) string { return filepath.Join(attempt, fmt.Sprintf("%s%d", integratorOutPrefix, k)) },
		func(path string) error { return os.Mkdir(path, 0o700) })
	if err != nil {
		return "", "", err
	}
	ended, err = l.runIntegratorSession(r, it.id, func() (agent.Session, error) {
		system, text := prompt.IntegratorPrompt(kind, material, sides, r.unit.Goal)
		return l.startIntegratorLocked(r, j.repo, it.id, integ, head, out, system, text+integratorContext(answered(r.state, it.id), failures))
	})
	return out, ended, err
}

// runIntegratorSession starts an integrator session with start, called
// under l.mu, registers it as item's live session so "pause now" and
// "cancel" stop it, waits for it and records its cost for item
// (cost.spent); item is "" for a session about the whole run. It returns
// how the session ended; a session that can't start ends that way. It
// returns errStopped when "pause now" stopped the session or the run is
// paused now; any other error means nothing more is to be recorded.
func (l *runLoop) runIntegratorSession(r *activeRun, item string, start func() (agent.Session, error)) (string, error) {
	l.mu.Lock()
	if !l.liveLocked(r) {
		l.mu.Unlock()
		return "", errNotRecorded
	}
	if r.state.PausedNow {
		l.mu.Unlock()
		return "", errStopped
	}
	s, err := start()
	if err == nil {
		r.addSession(item, s)
	}
	l.mu.Unlock()
	if err != nil {
		return "the integrator did not start: " + err.Error(), nil
	}
	for range s.Events() {
	}
	exit, werr := s.Wait()

	l.mu.Lock()
	defer l.mu.Unlock()
	ls := r.endSession(item)
	if !l.liveLocked(r) {
		return "", errNotRecorded
	}
	if err := r.spend(item, exit.CostUSD); err != nil {
		return "", err
	}
	if ls.stopped {
		return "", errStopped
	}
	return exitSummary(exit, werr), nil
}

// startIntegratorLocked writes the integrator's instructions system and
// prompt text to its output folder out and starts the session in integ,
// the integrator worktree of repo, for item ("" for none), with the
// adapter the run's config names, the integrator model, the item policy
// for integ and the agent environment, with CONFLUX_BASE at head. l.mu
// must be held.
func (l *runLoop) startIntegratorLocked(r *activeRun, repo, item, integ, head, out, system, text string) (agent.Session, error) {
	a, err := l.adapterLocked(r.cfg)
	if err != nil {
		return nil, err
	}
	gitDir, err := (gitx.Repo{Dir: integ}).CommonDir()
	if err != nil {
		return nil, err
	}
	promptPath, systemPath, err := writePromptFiles(out, system, text)
	if err != nil {
		return nil, err
	}
	bin := filepath.Join(r.dir, BinDir)
	env := append(agentEnv(l.e.home, bin, out, integ, head), slotEnv(r.id, item)...)
	return a.Start(l.ctx, agent.Task{
		Role:           agent.RoleIntegrator,
		RunID:          r.id,
		ItemID:         item,
		Worktree:       integ,
		PromptFile:     promptPath,
		SystemFile:     systemPath,
		OutDir:         out,
		TranscriptPath: filepath.Join(out, TranscriptFile),
		PathPrepend:    bin,
		Model:          r.cfg.Models.Integrator,
		Env:            append(env, agentcli.EnvRole+"="+string(agent.RoleIntegrator)),
		Policy:         itemPolicy(prepared{worktree: integ, gitDir: gitDir}, r.profiles[repo], a.Capabilities().Hosts),
		TimeLimit:      r.unit.Settings.Budgets.AttemptTime,
	})
}

// answered returns the answered questions about item, other than budget
// questions, in ID order.
func answered(s *core.RunState, item string) []*core.Question {
	var qs []*core.Question
	for _, id := range slices.Sorted(maps.Keys(s.Questions)) {
		if q := s.Questions[id]; q.Item == item && q.Answered && q.Budget == "" {
			qs = append(qs, q)
		}
	}
	return qs
}

// integratorContext is the end of an integrator's prompt: the human's
// answers to qs, and failures, why the earlier sessions on the task
// failed; "" when there are neither.
func integratorContext(qs []*core.Question, failures []string) string {
	var b strings.Builder
	if len(qs) > 0 {
		b.WriteString("\n## Answers from the human\n\n")
		for _, q := range qs {
			fmt.Fprintf(&b, "- %s\n  Answer: %s\n", strings.Join(strings.Fields(q.Text), " "), q.Answer)
		}
	}
	if len(failures) > 0 {
		b.WriteString("\n## Earlier sessions on this task\n\n")
		for i, f := range failures {
			fmt.Fprintf(&b, "- Session %d failed: %s\n", i+1, f)
		}
	}
	return b.String()
}

// conflictSides returns the items the integrator weighs for the conflicts
// of item it: it, being merged, then the items of j's repo merged since its
// base commit, in ID order, then the steps earlier in its batch.
func (l *runLoop) conflictSides(j batchJob, it batchItem, earlier []mergeStep) []prompt.Side {
	type mergedItem struct {
		spec    *model.Item
		commit  string
		attempt int
	}
	l.mu.Lock()
	var merged []mergedItem
	for _, id := range slices.Sorted(maps.Keys(j.r.state.Items)) {
		st, spec := j.r.state.Items[id], j.r.unit.Items[id]
		if st.State == core.ItemMerged && spec.Repo == j.repo {
			merged = append(merged, mergedItem{spec, st.Commit, st.Attempt})
		}
	}
	l.mu.Unlock()

	g := gitx.Repo{Dir: j.r.unit.Repos[j.repo].Path}
	sides := []prompt.Side{l.side(j.r, it.spec, it.attempt, prompt.RoleBeingMerged)}
	for _, m := range merged {
		if base, err := g.MergeBase(m.commit, it.base); err == nil && base == m.commit {
			continue // merged before the item started
		}
		sides = append(sides, l.side(j.r, m.spec, m.attempt, prompt.RoleMergedSince))
	}
	for _, s := range earlier {
		sides = append(sides, l.side(j.r, s.item.spec, s.item.attempt, prompt.RoleMergedSince))
	}
	return sides
}

// side is item it of r, with the report of its finished attempt, as the
// integrator sees it in role.
func (l *runLoop) side(r *activeRun, it *model.Item, attempt int, role string) prompt.Side {
	report, _ := os.ReadFile(filepath.Join(AttemptDir(l.e.home, r.id, it.ID, attempt), agentcli.ReportFile))
	return prompt.Side{Item: it.ID, Title: it.Title, Role: role, Spec: it.Spec, Report: string(report)}
}

// readResolutions returns the resolutions the integrator session with
// output folder out recorded, in order, with cleaned paths; an empty list
// when it recorded none.
func readResolutions(out string) []agentcli.Resolution {
	resolutions := []agentcli.Resolution{}
	data, _ := os.ReadFile(filepath.Join(out, agentcli.ResolutionsFile))
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		var r agentcli.Resolution
		if json.Unmarshal(sc.Bytes(), &r) == nil {
			r.File = filepath.Clean(r.File)
			resolutions = append(resolutions, r)
		}
	}
	return resolutions
}

// intentResolutions returns the intent conflicts of resolutions.
func intentResolutions(resolutions []agentcli.Resolution) []agentcli.Resolution {
	return slices.DeleteFunc(slices.Clone(resolutions), func(r agentcli.Resolution) bool { return r.Kind != kindIntent })
}

// checkResolution returns why the resolution of conflicts, the files
// conflicted outside owned files, that the integrator session with output
// folder out left in integ fails, or "" when it passes: a conflict it
// recorded no resolution for, conflict markers left in a file, or the
// profile's build failing. The build runs under a merge-class heavy slot,
// recorded for item, with its log under out. An error means nothing more
// is to be recorded.
func (l *runLoop) checkResolution(j batchJob, integ, item, out string, conflicts []string, resolutions []agentcli.Resolution) (string, error) {
	var unrecorded, marked []string
	for _, f := range conflicts {
		if !slices.ContainsFunc(resolutions, func(r agentcli.Resolution) bool { return r.File == f }) {
			unrecorded = append(unrecorded, f)
		}
		if hasConflictMarkers(filepath.Join(integ, f)) {
			marked = append(marked, f)
		}
	}
	if len(unrecorded) > 0 {
		return "no resolution was recorded for " + strings.Join(unrecorded, ", "), nil
	}
	if len(marked) > 0 {
		return "conflict markers are left in " + strings.Join(marked, ", "), nil
	}
	failure, err := l.runChecks(j.r, item, ClassMerge, integ, filepath.Join(out, ChecksDir), checkList(j.r.profiles[j.repo], nil, check{}))
	if failure == nil || err != nil {
		return "", err
	}
	return fmt.Sprintf("%s after the resolution (log: %s)", failure.Reason, failure.Output), nil
}

// hasConflictMarkers reports whether the file at path has a line starting
// with a conflict marker; a missing file has none.
func hasConflictMarkers(path string) bool {
	data, _ := os.ReadFile(path)
	for line := range bytes.Lines(data) {
		if slices.ContainsFunc(conflictMarkers, func(m []byte) bool { return bytes.HasPrefix(line, m) }) {
			return true
		}
	}
	return false
}

// commitResolution stages the integrator's resolution in integ, whose
// merge left conflicts: every tracked change but the conflicts in owned
// files of prof. It commits the merge with message unless such conflicts
// remain, for applyOwned to settle and commit. It returns the merge
// result to go on with.
func commitResolution(integ string, prof *profile.Profile, message string, conflicts []string) (gitx.MergeResult, error) {
	owned := keepOwned(prof, slices.Clone(conflicts))
	changed, err := gitx.TrackedChanges(integ)
	if err != nil {
		return gitx.MergeResult{}, err
	}
	stage := slices.DeleteFunc(slices.Concat(conflicts, changed), func(f string) bool { return slices.Contains(owned, f) })
	if err := gitx.Stage(integ, slices.Compact(slices.Sorted(slices.Values(stage)))); err != nil {
		return gitx.MergeResult{}, err
	}
	if len(owned) > 0 {
		return gitx.MergeResult{Conflicts: owned}, nil
	}
	commit, err := gitx.CommitMerge(integ, message)
	return gitx.MergeResult{Commit: commit}, err
}

// reworkOutcome sends item it back to its agent with the notes of the
// integrator session whose output folder is out: it merges the unit
// branch into the item's worktree (mergeUnitTip), writes the notes and how
// that merge went to ReworkFile in the item's attempt folder, and returns
// item.rework pointing at it. An error means nothing more is to be
// recorded.
func (l *runLoop) reworkOutcome(j batchJob, it batchItem, out string) (*outcome, error) {
	notes, err := os.ReadFile(filepath.Join(out, agentcli.NotesFile))
	if err != nil {
		return nil, err
	}
	text := "## Integrator notes\n\n" + strings.TrimRight(string(notes), "\n") + "\n\n" + mergeUnitTip(j.r.unit.UnitBranch, it) + "\n"
	path := filepath.Join(AttemptDir(l.e.home, j.r.id, it.id, it.attempt), ReworkFile)
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		return nil, err
	}
	return &outcome{it.id, core.EvItemRework, core.ItemReworkData{Notes: path}}, nil
}

// mergeUnitTip merges the tip of unitBranch into item it's worktree,
// leaving any conflicts in progress for the item's agent, and says how it
// went, for the agent.
func mergeUnitTip(unitBranch string, it batchItem) string {
	tip, err := gitx.Repo{Dir: it.worktree}.RevParse("refs/heads/" + unitBranch)
	if err != nil {
		return fmt.Sprintf("The engine could not read the unit branch %s (%v); merge it into your branch yourself.", unitBranch, err)
	}
	res, err := gitx.MergeNoFF(it.worktree, tip, "Merge "+unitBranch+" into "+it.id)
	switch {
	case errors.Is(err, gitx.ErrUpToDate):
		return fmt.Sprintf("Your branch already has the unit branch %s.", unitBranch)
	case err != nil:
		return fmt.Sprintf("The engine could not merge the unit branch %s into your branch (%v); merge it yourself.", unitBranch, err)
	case len(res.Conflicts) > 0:
		return fmt.Sprintf("The engine started merging the unit branch %s (at %s) into your branch: resolve the conflicts in %s and commit the merge.",
			unitBranch, tip, strings.Join(res.Conflicts, ", "))
	}
	return fmt.Sprintf("The engine merged the unit branch %s (at %s) into your branch.", unitBranch, tip)
}

// intentQuestion asks the human which change wins in intents, the intent
// conflicts of item it's merge.
func intentQuestion(it batchItem, intents []agentcli.Resolution) *outcome {
	var b strings.Builder
	fmt.Fprintf(&b, "Merging item %s hit conflicts the integrator can't settle: nothing in the specs or the unit goal says which change wins.\n", it.id)
	for _, r := range intents {
		fmt.Fprintf(&b, "- %s: %s\n", r.File, r.Note)
	}
	b.WriteString(conflictAnswerHelp)
	return &outcome{it.id, core.EvQuestionAsked, mergeQuestion(it, b.String(), "")}
}

// mergeQuestion is a question about item it's merge, with text and tried,
// answered retry, drop or in the human's words; recordOutcomeLocked gives
// it its ID.
func mergeQuestion(it batchItem, text, tried string) core.QuestionAskedData {
	return core.QuestionAskedData{Item: it.id, Text: text, Options: []string{core.AnswerRetry, core.AnswerDrop}, Tried: tried}
}

// newMergeRecord is the merge record of item it of j with conflicts, the
// conflicts the integrator recorded, and no overlap review.
func newMergeRecord(j batchJob, it batchItem, conflicts []agentcli.Resolution) MergeRecord {
	return MergeRecord{Repo: j.repo, Items: []string{it.id}, Conflicts: conflicts}
}

// writeMergeRecord writes rec as the next merge record of j's run.
func (l *runLoop) writeMergeRecord(j batchJob, rec MergeRecord) error {
	data, err := json.MarshalIndent(rec, "", "  ")
	if err != nil {
		return err
	}
	dir := filepath.Join(j.r.dir, MergesDir)
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	_, err = createNext(func(n int) string { return filepath.Join(dir, fmt.Sprintf("%d.json", n)) }, func(path string) error {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err != nil {
			return err
		}
		_, err = f.Write(append(data, '\n'))
		return errors.Join(err, f.Close())
	})
	return err
}

// createNext calls create with name(1), name(2)... until it fails with
// anything but fs.ErrExist, and returns the last name and error: create
// makes a file or folder that must not exist yet.
func createNext(name func(int) string, create func(path string) error) (string, error) {
	for n := 1; ; n++ {
		path := name(n)
		if err := create(path); !errors.Is(err, fs.ErrExist) {
			return path, err
		}
	}
}
