package engine

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"github.com/gxmas/conflux/internal/agentcli"
	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/gitx"
	"github.com/gxmas/conflux/internal/model"
	"github.com/gxmas/conflux/internal/prompt"
)

// The overlap review, per docs/design/AUTOMATE-WORK-LOCAL-DESIGN.md ("The
// merge loop, per repo", step 4): when an item's report names overlaps
// with items already merged, or merged earlier in its batch, an integrator
// session checks the merged item against them for consistency, even when
// git merged it cleanly, before the batch's checks. A consistency problem
// sends the item back as rework with notes.

// overlapSection is the item report's "##" section naming the items it
// shares code with.
const overlapSection = "Overlap"

// overlapLineRe matches a line of the "## Overlap" section that names an
// item, "- <item-id>: <what is shared>", capturing the item ID.
var overlapLineRe = regexp.MustCompile(`^- ([^\s:]+):`)

// overlapAnswerHelp ends a question about an item's overlap review.
const overlapAnswerHelp = "Answer retry to send the item back to its agent, drop to drop it, or anything else to merge it again, with your answer given to the integrator."

// reviewOverlap has integrator sessions review the merge of item it,
// committed at commit on head in integ after the steps earlier in its
// batch, against the merged items its report's "## Overlap" section names
// (overlapSides). It returns nil, with no session, when the report names
// none. A session ending with done returns the review; one ending with
// rework returns the review and sends the item back (reworkOutcome).
// After each session integ is reset to commit, dropping any edit the
// integrator made. maxIntegratorSessions sessions ending otherwise become
// a question; a session "pause now" stopped puts the item back in the
// queue. The outcome returned ends the item's part in its batch. An error
// means nothing more is to be recorded.
func (l *runLoop) reviewOverlap(j batchJob, integ, head, commit string, it batchItem, earlier []mergeStep) (*OverlapReview, *outcome, error) {
	named, err := l.overlapSides(j, it, earlier)
	if err != nil || len(named) == 0 {
		return nil, nil, err
	}
	diff, err := gitx.Repo{Dir: integ}.Diff(head, commit)
	if err != nil {
		// The prompt then says no diff was given.
		l.e.log.Printf("run %s: overlap review of %s: %v", j.r.id, it.id, err)
	}
	sides := append([]prompt.Side{l.side(j.r, it.spec, it.attempt, prompt.RoleBeingMerged)}, named...)
	ids := make([]string, len(named))
	for i, s := range named {
		ids[i] = s.Item
	}
	var failures []string
	for len(failures) < maxIntegratorSessions {
		out, ended, err := l.runIntegrator(j, integ, head, it, prompt.KindOverlap, diff, sides, failures)
		if errors.Is(err, errStopped) {
			return nil, queuedOutcome(it), nil
		}
		if err != nil {
			return nil, nil, err
		}
		if err := gitx.ResetHard(integ, commit); err != nil {
			return nil, failedOutcome(it, "merge: "+err.Error()), nil
		}
		o, oerr := readOutcome(out)
		if oerr != nil || (o.Kind != outcomeDone && o.Kind != outcomeRework) {
			failures = append(failures, "the integrator ended without conflux-agent done or rework: "+ended)
			continue
		}
		review := &OverlapReview{Items: ids, Outcome: o.Kind, Output: out}
		if o.Kind == outcomeDone {
			return review, nil, nil
		}
		end, err := l.reworkOutcome(j, it, out)
		return review, end, err
	}
	return nil, &outcome{it.id, core.EvQuestionAsked, mergeQuestion(it, fmt.Sprintf(
		"The integrator failed %d times to review the overlaps of item %s with %s.\n%s",
		len(failures), it.id, strings.Join(ids, ", "), overlapAnswerHelp), strings.Join(failures, "\n"))}, nil
}

// overlapSides returns the items the overlap review of item it weighs it
// against, in role prompt.RoleAlreadyMerged, in the order its report's
// "## Overlap" section names them: the named items that are merged or
// merged earlier in its batch. Named items of the unit that are neither
// are left out; names that are not items of the unit are left out and
// recorded in overlap.ignored. An error means nothing more is to be
// recorded.
func (l *runLoop) overlapSides(j batchJob, it batchItem, earlier []mergeStep) ([]prompt.Side, error) {
	type mergedItem struct {
		spec    *model.Item
		attempt int
	}
	report, _ := os.ReadFile(filepath.Join(AttemptDir(l.e.home, j.r.id, it.id, it.attempt), agentcli.ReportFile))
	var merged []mergedItem
	var unknown []string
	l.mu.Lock()
	for _, id := range overlapItems(string(report)) {
		spec, inUnit := j.r.unit.Items[id]
		st := j.r.state.Items[id]
		step := slices.IndexFunc(earlier, func(s mergeStep) bool { return s.item.id == id })
		switch {
		case !inUnit:
			unknown = append(unknown, id)
		case step >= 0:
			merged = append(merged, mergedItem{earlier[step].item.spec, earlier[step].item.attempt})
		case st != nil && st.State == core.ItemMerged:
			merged = append(merged, mergedItem{spec, st.Attempt})
		}
	}
	l.mu.Unlock()

	if len(unknown) > 0 {
		if err := l.recordLive(j.r, core.EvOverlapIgnored, it.id, core.OverlapIgnoredData{Items: unknown}); err != nil {
			return nil, err
		}
	}
	sides := make([]prompt.Side, len(merged))
	for i, m := range merged {
		sides[i] = l.side(j.r, m.spec, m.attempt, prompt.RoleAlreadyMerged)
	}
	return sides, nil
}

// overlapItems returns the item IDs report's "## Overlap" section names,
// in order, each once: the IDs of its lines "- <item-id>: ...". Other
// lines are skipped.
func overlapItems(report string) []string {
	var ids []string
	for _, line := range reportSection(report, overlapSection) {
		if m := overlapLineRe.FindStringSubmatch(line); m != nil && !slices.Contains(ids, m[1]) {
			ids = append(ids, m[1])
		}
	}
	return ids
}
