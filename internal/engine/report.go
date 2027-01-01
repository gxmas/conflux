package engine

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/gxmas/conflux/internal/agentcli"
	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/eventlog"
	"github.com/gxmas/conflux/internal/model"
)

// The unit report, per the use case's "unit report" and
// docs/design/AUTOMATE-WORK-LOCAL-DESIGN.md: built only from a run's files
// (the event log, unit.json, the item reports, the merge records and the
// final check's output), so it can be written at unit.complete and again
// on demand by `conflux status --report`.

// Sections of an item report the unit report collects.
const (
	builtSection      = "Built"
	decisionsSection  = "Decisions"
	deviationsSection = "Deviations"
	leftOutSection    = "Left out"
	risksSection      = "Risks"
	forReviewSection  = "For review"
)

// noneText is what the report writes for a section with nothing in it,
// and what an item report writes in a section it has nothing for.
const noneText = "none"

// mergeRecordSuffix ends the file name of a merge record, <n>.json.
const mergeRecordSuffix = ".json"

// outsideActionsLine is the report's "Outside actions" section: this
// version never does any.
const outsideActionsLine = "No tracker was updated and no branch was pushed."

// runFiles is what a unit report is built from: the files of one run.
type runFiles struct {
	runID   string
	unit    *model.Unit
	state   *core.RunState
	started core.RunStartedData
	// finalFailures are the final_check.failed events, in log order.
	finalFailures []core.FinalCheckFailedData
	reports       map[string]string          // item ID -> report of its finishing attempt
	merges        []MergeRecord              // in the order they were written
	reviews       map[string][]reviewSession // repo -> its review sessions, in order
}

// reviewSession is one owned-file review session of the final check:
// its output folder, relative to the run's directory, and how it ended
// ("" when it left no outcome).
type reviewSession struct {
	out, outcome string
}

// WriteRunReport is WriteReport for run runID of home, and returns the
// report's path and the report. It fails, writing nothing, when runID is
// not one of home's runs (ListRuns).
func WriteRunReport(home, runID string) (path, text string, err error) {
	ids, err := ListRuns(home)
	if err != nil {
		return "", "", err
	}
	if err := checkRun(home, runID, ids); err != nil {
		return "", "", err
	}
	dir := RunDir(home, runID)
	text, err = WriteReport(dir)
	return filepath.Join(dir, ReportFile), text, err
}

// WriteReport builds the unit report of the run in runDir (Report) and
// writes it to runDir/report.md, replacing any earlier one. It returns
// the report.
func WriteReport(runDir string) (string, error) {
	text, err := Report(runDir)
	if err != nil {
		return "", err
	}
	return text, os.WriteFile(filepath.Join(runDir, ReportFile), []byte(text), 0o600)
}

// Report returns the unit report of the run in runDir, as Markdown, with
// the sections Risks, Summary per repo, Decisions, Conflicts resolved,
// Left out, Proposed follow-ups, Questions, Done outside the unit and
// Outside actions, in that order. It reads the run's event log, unit.json,
// the report of each item's finishing attempt, the merge records and the
// final check's review sessions, and never writes. It fails when the log,
// unit.json or a merge record can't be read or parsed, or the log doesn't
// replay; an item report or review outcome it can't read is left out.
func Report(runDir string) (string, error) {
	f, err := readRunFiles(runDir)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	f.writeHeader(&b)
	f.writeRisks(&b)
	f.writeSummary(&b)
	f.writeDecisions(&b)
	f.writeConflicts(&b)
	f.writeLeftOut(&b)
	f.writeProposals(&b)
	f.writeQuestions(&b)
	f.writeDoneOutside(&b)
	fmt.Fprintf(&b, "## Outside actions\n\n%s\n", outsideActionsLine)
	return b.String(), nil
}

// readRunFiles reads the files of the run in runDir.
func readRunFiles(runDir string) (*runFiles, error) {
	f := &runFiles{runID: filepath.Base(runDir)}
	events, err := eventlog.ReadAll(filepath.Join(runDir, core.EventsFile))
	if err != nil {
		return nil, err
	}
	if f.unit, err = ReadUnit(runDir); err != nil {
		return nil, err
	}
	if f.state, err = core.Replay(f.runID, f.unit, events); err != nil {
		return nil, err
	}
	for _, e := range events {
		switch e.Type {
		case core.EvRunStarted:
			if err := json.Unmarshal(e.Data, &f.started); err != nil {
				return nil, fmt.Errorf("event %d: %w", e.Seq, err)
			}
		case core.EvFinalCheckFailed:
			var d core.FinalCheckFailedData
			if err := json.Unmarshal(e.Data, &d); err != nil {
				return nil, fmt.Errorf("event %d: %w", e.Seq, err)
			}
			f.finalFailures = append(f.finalFailures, d)
		}
	}
	f.reports = readReports(runDir, f.state)
	if f.merges, err = readMergeRecords(filepath.Join(runDir, MergesDir)); err != nil {
		return nil, err
	}
	f.reviews = map[string][]reviewSession{}
	for repo := range f.unit.Repos {
		if f.reviews[repo], err = readReviews(runDir, repo); err != nil {
			return nil, err
		}
	}
	return f, nil
}

// readReviews returns the owned-file review sessions of repo's final check
// in the run in runDir, in order.
func readReviews(runDir, repo string) ([]reviewSession, error) {
	dir := filepath.Join(FinalCheckDir, repo)
	names, err := numberedEntries(filepath.Join(runDir, dir), reviewOutPrefix, "")
	if err != nil {
		return nil, err
	}
	var sessions []reviewSession
	for _, name := range names {
		out := filepath.Join(dir, name)
		o, _ := readOutcome(filepath.Join(runDir, out))
		sessions = append(sessions, reviewSession{out: out, outcome: o.Kind})
	}
	return sessions, nil
}

// readMergeRecords reads the merge records in dir, in the order they were
// written. A missing dir is no records.
func readMergeRecords(dir string) ([]MergeRecord, error) {
	names, err := numberedEntries(dir, "", mergeRecordSuffix)
	if err != nil {
		return nil, err
	}
	records := make([]MergeRecord, 0, len(names))
	for _, name := range names {
		path := filepath.Join(dir, name)
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		var rec MergeRecord
		if err := json.Unmarshal(data, &rec); err != nil {
			return nil, fmt.Errorf("merge record %s: %w", path, err)
		}
		records = append(records, rec)
	}
	return records, nil
}

// numberedEntries returns the names in dir of the form
// <prefix><n><suffix>, n a positive number, sorted by n. A missing dir
// has none.
func numberedEntries(dir, prefix, suffix string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	nums := map[string]int{}
	for _, e := range entries {
		n, ok := entryNumber(e.Name(), prefix, suffix)
		if ok {
			nums[e.Name()] = n
		}
	}
	return slices.SortedFunc(maps.Keys(nums), func(a, b string) int { return nums[a] - nums[b] }), nil
}

// entryNumber returns n when name is <prefix><n><suffix>, n a positive
// number.
func entryNumber(name, prefix, suffix string) (int, bool) {
	rest, ok := strings.CutPrefix(name, prefix)
	if !ok {
		return 0, false
	}
	rest, ok = strings.CutSuffix(rest, suffix)
	if !ok {
		return 0, false
	}
	n, err := strconv.Atoi(rest)
	return n, err == nil && n > 0
}

func (f *runFiles) writeHeader(b *strings.Builder) {
	fmt.Fprintf(b, "# Unit report: %s\n\n", f.unit.Name)
	fmt.Fprintf(b, "- Run: %s\n", f.runID)
	fmt.Fprintf(b, "- Final check: %s\n", finalCheckText(f.state.FinalCheck))
	fmt.Fprintf(b, "- Cost: $%.2f\n\n", f.state.CostUSD)
}

// finalCheckText describes a RunState.FinalCheck.
func finalCheckText(fc string) string {
	if fc == core.FinalCheckNone {
		return "not run"
	}
	return fc
}

// itemLabel is "<id>: <title>", or the ID of an item with no title.
func (f *runFiles) itemLabel(id string) string {
	if t := f.unit.Items[id].Title; t != "" {
		return id + ": " + t
	}
	return id
}

// itemSection returns the body of section name of item id's report, ""
// when the report has no such section or it says none.
func (f *runFiles) itemSection(id, name string) string {
	body := strings.TrimSpace(strings.Join(reportSection(f.reports[id], name), "\n"))
	if saysNone(body) {
		return ""
	}
	return body
}

// saysNone reports whether a section body is empty or only says there is
// nothing, by the rule conflux-agent done applies (agentcli.IsNone): "None.",
// "- nothing" and the like.
func saysNone(body string) bool {
	s := strings.TrimSpace(strings.TrimPrefix(body, "- "))
	return s == "" || agentcli.IsNone(s)
}

// reportIDs returns the IDs of the items with a report, sorted.
func (f *runFiles) reportIDs() []string {
	return slices.Sorted(maps.Keys(f.reports))
}

// writeItemBodies writes section name of every item report that says
// something, under the item's label, and reports whether it wrote any.
func (f *runFiles) writeItemBodies(b *strings.Builder, name string) bool {
	wrote := false
	for _, id := range f.reportIDs() {
		if body := f.itemSection(id, name); body != "" {
			fmt.Fprintf(b, "### %s\n\n%s\n\n", f.itemLabel(id), body)
			wrote = true
		}
	}
	return wrote
}

// writeNoneUnless writes noneText as a section's body unless the section
// wrote something.
func writeNoneUnless(b *strings.Builder, wrote bool) {
	if !wrote {
		fmt.Fprintf(b, "%s\n\n", noneText)
	}
}

// writeRisks writes every item report's risks.
func (f *runFiles) writeRisks(b *strings.Builder) {
	b.WriteString("## Risks\n\n")
	writeNoneUnless(b, f.writeItemBodies(b, risksSection))
}

// writeSummary writes, per repo, the unit branch, the final check's
// failures and review sessions there, and each of the repo's items with
// its state and what its report says it built. Items done outside the
// unit and proposals not added are left to their own sections.
func (f *runFiles) writeSummary(b *strings.Builder) {
	b.WriteString("## Summary per repo\n\n")
	for _, repo := range slices.Sorted(maps.Keys(f.unit.Repos)) {
		fmt.Fprintf(b, "### %s\n\n- Unit branch: %s", repo, f.unit.UnitBranch)
		if base := f.started.BaseCommits[repo]; base != "" {
			fmt.Fprintf(b, ", from %s", base)
		}
		b.WriteString("\n")
		for _, fail := range f.finalFailures {
			if fail.Repo == repo {
				fmt.Fprintf(b, "- Final check failed: %s\n", fail.Log)
			}
		}
		for _, rs := range f.reviews[repo] {
			fmt.Fprintf(b, "- Owned-file review %s: %s\n", rs.out, outcomeText(rs.outcome))
		}
		b.WriteString("\n")
		for _, id := range slices.Sorted(maps.Keys(f.unit.Items)) {
			it, st := f.unit.Items[id], f.state.Items[id]
			if it.Repo != repo || it.Done || st == nil {
				continue
			}
			f.writeSummaryItem(b, id, it, st)
		}
	}
}

// outcomeText describes how a session ended.
func outcomeText(kind string) string {
	if kind == "" {
		return "ended without an outcome"
	}
	return kind
}

func (f *runFiles) writeSummaryItem(b *strings.Builder, id string, it *model.Item, st *core.ItemStatus) {
	fmt.Fprintf(b, "#### %s\n\n- State: %s", f.itemLabel(id), st.State)
	if st.State == core.ItemMerged {
		fmt.Fprintf(b, " at %s", st.Commit)
	}
	fmt.Fprintf(b, ", attempt %d\n", st.Attempt)
	if it.Proposed {
		b.WriteString("- Added during the run from a proposal\n")
	}
	if built := f.itemSection(id, builtSection); built != "" {
		fmt.Fprintf(b, "\n%s\n", built)
	}
	b.WriteString("\n")
}

// writeDecisions writes each item report's decisions, deviations and
// design choices for review.
func (f *runFiles) writeDecisions(b *strings.Builder) {
	b.WriteString("## Decisions\n\n")
	wrote := false
	for _, id := range f.reportIDs() {
		var parts []string
		if d := f.itemSection(id, decisionsSection); d != "" {
			parts = append(parts, d)
		}
		for _, name := range []string{deviationsSection, forReviewSection} {
			if body := f.itemSection(id, name); body != "" {
				parts = append(parts, "#### "+name+"\n\n"+body)
			}
		}
		if len(parts) == 0 {
			continue
		}
		fmt.Fprintf(b, "### %s\n\n%s\n\n", f.itemLabel(id), strings.Join(parts, "\n\n"))
		wrote = true
	}
	writeNoneUnless(b, wrote)
}

// writeConflicts writes the merge records: the conflicts the integrator
// resolved, and how, and the overlap reviews.
func (f *runFiles) writeConflicts(b *strings.Builder) {
	b.WriteString("## Conflicts resolved\n\n")
	writeNoneUnless(b, len(f.merges) > 0)
	for i, rec := range f.merges {
		fmt.Fprintf(b, "### Merge %d: %s into %s\n\n", i+1, strings.Join(rec.Items, ", "), rec.Repo)
		for _, c := range rec.Conflicts {
			fmt.Fprintf(b, "- %s (%s): %s\n", c.File, c.Kind, c.Note)
		}
		if ov := rec.Overlap; ov != nil {
			fmt.Fprintf(b, "- Overlap review against %s: %s (%s)\n", strings.Join(ov.Items, ", "), ov.Outcome, ov.Output)
		}
		b.WriteString("\n")
	}
}

// writeLeftOut writes the dropped items, then each item report's "Left
// out" section.
func (f *runFiles) writeLeftOut(b *strings.Builder) {
	b.WriteString("## Left out\n\n")
	dropped := false
	for _, id := range slices.Sorted(maps.Keys(f.state.Items)) {
		if f.state.Items[id].State == core.ItemDropped {
			fmt.Fprintf(b, "- %s was dropped\n", f.itemLabel(id))
			dropped = true
		}
	}
	if dropped {
		b.WriteString("\n")
	}
	wrote := f.writeItemBodies(b, leftOutSection)
	writeNoneUnless(b, dropped || wrote)
}

// writeProposals writes the run's proposals, each once with every item
// that proposed it, and what became of it.
func (f *runFiles) writeProposals(b *strings.Builder) {
	b.WriteString("## Proposed follow-ups\n\n")
	if len(f.state.Proposals) == 0 {
		writeNoneUnless(b, false)
		return
	}
	for _, id := range slices.Sorted(maps.Keys(f.state.Proposals)) {
		p := f.state.Proposals[id]
		fmt.Fprintf(b, "- %s (%s), proposed by %s: %s\n", p.Title, p.ID, strings.Join(p.By, ", "), f.proposalOutcome(p))
	}
	b.WriteString("\n")
}

// proposalOutcome says what became of proposal p.
func (f *runFiles) proposalOutcome(p *core.Proposal) string {
	if p.Added {
		if st := f.state.Items[p.ID]; st != nil {
			return "added to the run, " + string(st.State)
		}
		return "added to the run"
	}
	q := f.state.Questions[p.QuestionID]
	switch {
	case q == nil:
		return "not added"
	case !q.Answered:
		return "waiting for an answer to " + q.ID
	case q.Answer == core.AnswerReject:
		return "rejected"
	}
	return "accepted, not added yet"
}

// writeQuestions writes every question asked, with its answer.
func (f *runFiles) writeQuestions(b *strings.Builder) {
	b.WriteString("## Questions\n\n")
	if len(f.state.Questions) == 0 {
		writeNoneUnless(b, false)
		return
	}
	ids := slices.SortedFunc(maps.Keys(f.state.Questions), func(a, b string) int {
		if questionLess(a, b) {
			return -1
		}
		return 1
	})
	for _, id := range ids {
		q := f.state.Questions[id]
		fmt.Fprintf(b, "### %s, about %s\n\n%s\n\n", q.ID, questionAbout(q), strings.TrimSpace(q.Text))
		if !q.Answered {
			b.WriteString("Not answered.\n\n")
			continue
		}
		fmt.Fprintf(b, "Answer: %s", q.Answer)
		if q.Channel != "" {
			fmt.Fprintf(b, " (from %s)", q.Channel)
		}
		b.WriteString("\n\n")
	}
}

// questionAbout says what question q is about.
func questionAbout(q *core.Question) string {
	switch {
	case q.Proposal != "":
		return "proposal " + q.Proposal
	case q.Budget != "":
		return "the " + q.Budget + " budget of item " + q.Item
	case q.Item != "":
		return "item " + q.Item
	}
	return "the unit"
}

// writeDoneOutside writes the items done outside the unit.
func (f *runFiles) writeDoneOutside(b *strings.Builder) {
	b.WriteString("## Done outside the unit\n\n")
	done := false
	for _, id := range slices.Sorted(maps.Keys(f.unit.Items)) {
		if it := f.unit.Items[id]; it.Done {
			fmt.Fprintf(b, "- %s (%s)\n", f.itemLabel(id), it.Repo)
			done = true
		}
	}
	if done {
		b.WriteString("\n")
	}
	writeNoneUnless(b, done)
}
