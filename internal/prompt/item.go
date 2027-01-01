// Package prompt builds the role instructions (the system prompt addition)
// and the first message (prompt.md) for the three agent roles: item,
// verifier and integrator. See docs/design/AUTOMATE-WORK-LOCAL-DESIGN.md,
// section "7. Item handoff", and section "5. The integrator" for the
// verifier and integrator.
//
// The package only builds text. It does no I/O and starts no agent; the
// engine writes the results to system.md and prompt.md for each attempt.
// Output is deterministic: items are listed in ID order.
package prompt

import (
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/gxmas/conflux/internal/agentcli"
	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/model"
	"github.com/gxmas/conflux/internal/profile"
)

// Heading levels for embedded text. Prompt sections are "##"; text placed
// under a "##" section starts at sectionBody, text under a "###" heading at
// subBody, and text under a "####" heading at subSubBody.
const (
	sectionBody = 3
	subBody     = 4
	subSubBody  = 5
)

// Snapshot is a read-only checkout of another repo's unit branch that an
// item builds against.
type Snapshot struct {
	Repo     string // the repo's name in the unit
	Path     string // the snapshot folder
	Commit   string // the commit it is pinned to
	Consumes string // how the item's build uses it; empty means the profile's consumes[Repo]
}

// ItemInput is everything ItemPrompt needs for one attempt of one item.
type ItemInput struct {
	Run  *core.RunState
	Item string // the item's ID; it must be in Run.Unit.Items

	// Reports holds the reports of finished items, by item ID. Direct
	// dependencies are shown in full, indirect ones by their "## Built"
	// section only.
	Reports map[string]string

	Profile *profile.Profile // the item's repo profile; nil if none

	// Snapshots holds the snapshots of other repos the item depends on, by
	// repo name.
	Snapshots map[string]Snapshot

	Attempt, MaxAttempts int           // attempt n of N; MaxAttempts 0 means unknown
	TimeLimit            time.Duration // zero means none
	BudgetLeftUSD        float64       // zero means no cost limit

	// For retries: what failed (check output, verifier findings, merge test
	// failure or integrator notes) and the report of the previous attempt.
	PreviousFailure, PreviousReport string
}

// reportSections describes each required report section for the role
// instructions. Every name in agentcli.RequiredSections must have an entry.
var reportSections = map[string]string{
	"Built":       "what exists now that didn't before",
	"Decisions":   "choices you made where the spec was unclear, each with its reason",
	"Deviations":  "where the result differs from the spec, and why",
	"Left out":    "anything not done; each entry must name a proposed item (by its exact title) or a question",
	"Overlap":     "other items this one shares code with, one line each starting with \"- <item-id>:\", and what is shared",
	"Risks":       "findings the human should see even though nothing blocks",
	"For review":  "notable non-blocking design choices",
	"Owned files": "entries for integrator-owned files, in the format the prompt gives",
	"Tests":       "what you ran, through which command, and the result",
}

// itemSystem is the item role's instructions; the same for every item.
func itemSystem() string {
	var b strings.Builder
	b.WriteString(`# Your role: item agent

You are one of several coding agents working on a work unit run by Conflux.
You build one item of the unit, described in the prompt. Other agents build
other items at the same time, each in its own worktree, and Conflux merges
finished items into the unit branch one by one.

## Rules

- Work only in this worktree and commit your work on its branch (named in
  the prompt). Never push, never add or change remotes, never use ` + "`gh`" + `,
  and never change global git config.
- Don't edit integrator-owned files (listed in the prompt under "How to work
  in this repo"). Conflux drops item changes to them. Put the entries they
  need under "## Owned files" in your report, in the format the prompt gives.
- Run builds and tests through ` + "`conflux-run -- <command>`" + `, so heavy steps
  share the machine. Run the scoped tests the prompt names, not the full
  suite: Conflux runs the full suite when it merges.
- Do your item and nothing else. Don't do work that belongs to another item
  of the unit, even when it looks small; the prompt lists the other items.
- Never leave work out silently. For work your item needs that you can't or
  shouldn't do, propose a new item or ask the human, and name the proposal
  or the question under "## Left out" in your report.
- Finish with ` + "`conflux-agent done`" + `. An agent that exits without it has failed
  the attempt.

## Commands

- ` + "`conflux-run -- <command>`" + `: run a build or test command.
- ` + "`conflux-agent propose --title <title> --spec <file> [--depends-on <id>]... [--repo <repo>]`" + `:
  propose a new item. The spec file has the same shape as an item spec, with
  an "## Acceptance" section.
- ` + "`conflux-agent ask --question <text> --option <text>... --recommend <n> --tried <text>`" + `:
  ask the human when you can't go on without a decision. Give at least two
  options, recommend one (1-based), and say what you tried. Then end your
  session; you will be resumed with the answer.
- ` + "`conflux-agent done --report <file>`" + `: finish. It refuses uncommitted changes
  to tracked files and a branch with no new commits; if the item truly needs
  no change, add ` + "`--no-change --reason <text>`" + `. If it refuses the report,
  fix the report and run it again.

## The report

A Markdown file with these ` + "`##`" + ` sections, all required (write "None." when
a section has nothing):

`)
	for _, name := range agentcli.RequiredSections {
		fmt.Fprintf(&b, "- `## %s`: %s.\n", name, reportSections[name])
	}
	fmt.Fprintf(&b, "\nKeep it under about %d lines. Write the report file outside the\nworktree, or don't commit it.\n", agentcli.ReportSoftLimit)
	return b.String()
}

// ItemPrompt returns the item role's instructions and the prompt for one
// attempt of in.Item. It panics if in.Run or the item is missing, which is
// a programming error in the caller.
func ItemPrompt(in ItemInput) (system, prompt string) {
	if in.Run == nil || in.Run.Unit == nil {
		panic("prompt: ItemPrompt needs a run with a unit")
	}
	unit := in.Run.Unit
	item, ok := unit.Items[in.Item]
	if !ok {
		panic(fmt.Sprintf("prompt: item %q is not in the unit", in.Item))
	}
	direct, indirect := dependencies(unit, in.Item)

	var b strings.Builder
	fmt.Fprintf(&b, "# Item %s: %s\n\n", item.ID, item.Title)

	writeUnit(&b, unit)
	writeYourItem(&b, in.Run, item)
	writeRest(&b, in.Run, in.Item)
	writeDependencies(&b, in, direct, indirect)
	writeAlreadyMerged(&b, in.Run, item, direct, indirect)
	writeOtherRepos(&b, in, item, direct, indirect)
	writeHowToWork(&b, in.Profile)
	writeLimits(&b, in)
	writePrevious(&b, in)

	return itemSystem(), strings.TrimRight(b.String(), "\n") + "\n"
}

func writeUnit(b *strings.Builder, unit *model.Unit) {
	b.WriteString("## Unit\n\n")
	if unit.Name != "" {
		fmt.Fprintf(b, "Unit: %s\n\n", unit.Name)
	}
	if goal := strings.TrimSpace(unit.Goal); goal != "" {
		b.WriteString(demote(goal, sectionBody))
		b.WriteString("\n\n")
	} else {
		b.WriteString("The unit states no goal.\n\n")
	}
}

func writeYourItem(b *strings.Builder, run *core.RunState, item *model.Item) {
	b.WriteString("## Your item\n\n")
	fmt.Fprintf(b, "- ID: %s\n", item.ID)
	fmt.Fprintf(b, "- Title: %s\n", item.Title)
	if item.Repo != "" {
		fmt.Fprintf(b, "- Repo: %s\n", item.Repo)
	}
	fmt.Fprintf(b, "- Branch: %s\n", itemBranch(run, item))
	fmt.Fprintf(b, "- Touches: %s\n", codeList(item.Touches, "not stated"))
	fmt.Fprintf(b, "- Checks (run by Conflux when you finish): %s\n", codeList(item.Checks, "none"))
	b.WriteString("\n### Spec\n\n")
	b.WriteString(specOrNone(item.Spec))
	b.WriteString("\n\n")
}

// itemBranch returns the branch recorded for the item, or the design's
// default name conflux/<unit>/<item>.
func itemBranch(run *core.RunState, item *model.Item) string {
	if status := run.Items[item.ID]; status != nil && status.Branch != "" {
		return status.Branch
	}
	return fmt.Sprintf("conflux/%s/%s", run.Unit.Name, item.ID)
}

func writeRest(b *strings.Builder, run *core.RunState, self string) {
	b.WriteString("## The rest of the unit\n\n")
	others, active := 0, 0
	for _, id := range itemIDs(run.Unit) {
		if id == self {
			continue
		}
		others++
		item := run.Unit.Items[id]
		fmt.Fprintf(b, "- %s: %s (%s%s)", id, item.Title, repoPrefix(item.Repo), stateOf(run, id))
		if status := run.Items[id]; status != nil && status.State.Active() {
			active++
			fmt.Fprintf(b, "; touches %s", codeList(item.Touches, "not stated"))
		}
		b.WriteString("\n")
	}
	switch {
	case others == 0:
		b.WriteString("Your item is the only item of the unit.\n")
	case active > 0:
		b.WriteString("\nItems that show their touches are being worked on now. Leave their work to them.\n")
	}
	b.WriteString("\n")
}

func repoPrefix(repo string) string {
	if repo == "" {
		return ""
	}
	return repo + ", "
}

func stateOf(run *core.RunState, id string) string {
	status := run.Items[id]
	switch {
	case status == nil:
		return "unknown"
	case status.State == core.ItemDone:
		return "done outside the unit"
	case status.State == core.ItemDropped && run.Waived[id]:
		return "dropped; dependents run without it"
	}
	return string(status.State)
}

func dropped(run *core.RunState, id string) bool {
	status := run.Items[id]
	return status != nil && status.State == core.ItemDropped
}

func writeDependencies(b *strings.Builder, in ItemInput, direct, indirect []string) {
	b.WriteString("## Dependencies\n\n")
	if len(direct) == 0 {
		b.WriteString("Your item depends on no other item.\n\n")
		return
	}
	unit := in.Run.Unit
	b.WriteString("Your item depends on these items directly. Their work is on the unit branch your worktree started from, or in a snapshot for other repos.\n\n")
	for _, id := range direct {
		dep := unit.Items[id]
		fmt.Fprintf(b, "### %s: %s\n\n", id, dep.Title)
		switch {
		case dropped(in.Run, id):
			b.WriteString("Dropped from the run; the human chose to run your item without it. Its spec, for what it was meant to do:\n\n")
			b.WriteString(specOrNone(dep.Spec))
		case dep.Done:
			b.WriteString("Done outside the unit. Its spec:\n\n")
			b.WriteString(specOrNone(dep.Spec))
		default:
			if report := strings.TrimSpace(in.Reports[id]); report != "" {
				b.WriteString("Its report:\n\n")
				b.WriteString(demote(report, subBody))
			} else {
				b.WriteString("No report is available.")
			}
		}
		b.WriteString("\n\n")
	}
	if len(indirect) == 0 {
		return
	}
	b.WriteString("### Indirect dependencies\n\n")
	b.WriteString("Items your direct dependencies build on. Only what they built is shown.\n\n")
	for _, id := range indirect {
		dep := unit.Items[id]
		fmt.Fprintf(b, "#### %s: %s\n\n", id, dep.Title)
		switch {
		case dropped(in.Run, id):
			b.WriteString("Dropped from the run.")
		case dep.Done:
			b.WriteString("Done outside the unit.")
		default:
			if built, ok := section(in.Reports[id], "Built"); ok && built != "" {
				b.WriteString(demote(built, subSubBody))
			} else {
				b.WriteString("No \"Built\" section is available.")
			}
		}
		b.WriteString("\n\n")
	}
}

func specOrNone(spec string) string {
	if spec = strings.TrimSpace(spec); spec != "" {
		return demote(spec, subBody)
	}
	return "(no spec text)"
}

func writeAlreadyMerged(b *strings.Builder, run *core.RunState, self *model.Item, direct, indirect []string) {
	deps := map[string]bool{}
	for _, id := range direct {
		deps[id] = true
	}
	for _, id := range indirect {
		deps[id] = true
	}
	var lines []string
	for _, id := range itemIDs(run.Unit) {
		item := run.Unit.Items[id]
		status := run.Items[id]
		if id == self.ID || deps[id] || status == nil || status.State != core.ItemMerged || item.Repo != self.Repo {
			continue
		}
		lines = append(lines, fmt.Sprintf("- %s: %s", id, item.Title))
	}
	b.WriteString("## Already on the unit branch\n\n")
	if len(lines) == 0 {
		b.WriteString("No item you don't depend on has been merged yet.\n\n")
		return
	}
	b.WriteString("Merged items your item doesn't depend on. Their work is in your worktree too; if your item relies on one of them, say so in the report.\n\n")
	b.WriteString(strings.Join(lines, "\n"))
	b.WriteString("\n\n")
}

func writeOtherRepos(b *strings.Builder, in ItemInput, self *model.Item, direct, indirect []string) {
	// The item's dependencies in other repos, by repo.
	depsByRepo := map[string][]string{}
	for _, ids := range [][]string{direct, indirect} {
		for _, id := range ids {
			if dep := in.Run.Unit.Items[id]; dep.Repo != self.Repo {
				depsByRepo[dep.Repo] = append(depsByRepo[dep.Repo], id)
			}
		}
	}
	repoSet := map[string]bool{}
	for repo := range depsByRepo {
		repoSet[repo] = true
	}
	for repo := range in.Snapshots {
		if repo != self.Repo {
			repoSet[repo] = true
		}
	}
	if len(repoSet) == 0 {
		return
	}
	repos := make([]string, 0, len(repoSet))
	for repo := range repoSet {
		repos = append(repos, repo)
	}
	sort.Strings(repos)

	b.WriteString("## Other repos\n\n")
	b.WriteString("Your item builds against other repos of the unit through read-only snapshots of their unit branches. Read them, never write to them; a change they need is another item's work.\n\n")
	for _, repo := range repos {
		fmt.Fprintf(b, "### %s\n\n", repo)
		if ids := depsByRepo[repo]; len(ids) > 0 {
			sort.Strings(ids)
			fmt.Fprintf(b, "- Your dependencies there: %s\n", strings.Join(ids, ", "))
		}
		snap, ok := in.Snapshots[repo]
		if !ok {
			b.WriteString("- Snapshot: none was provided\n\n")
			continue
		}
		fmt.Fprintf(b, "- Snapshot: `%s`\n", snap.Path)
		if snap.Commit != "" {
			fmt.Fprintf(b, "- Commit: %s\n", snap.Commit)
		}
		consumes := snap.Consumes
		if consumes == "" && in.Profile != nil {
			consumes = in.Profile.Consumes[repo]
		}
		if consumes != "" {
			cmd := strings.ReplaceAll(consumes, "{snapshot}", snap.Path)
			fmt.Fprintf(b, "- How the build uses it: Conflux ran `%s` in your worktree before you started. It writes only ignored files; don't commit them.\n", cmd)
		} else {
			b.WriteString("- How the build uses it: the repo profile doesn't say.\n")
		}
		b.WriteString("\n")
	}
}

func writeHowToWork(b *strings.Builder, p *profile.Profile) {
	b.WriteString("## How to work in this repo\n\n")
	if p == nil {
		b.WriteString("No repo profile was given. Read the repo's own instructions (CLAUDE.md, AGENTS.md, README) for how to build and test.\n\n")
		return
	}
	if p.Build != "" {
		fmt.Fprintf(b, "- Build: `conflux-run -- %s`\n", p.Build)
	}
	switch {
	case p.Test.Scoped != "" && len(p.Test.Scope) > 0:
		fmt.Fprintf(b, "- Scoped tests: `conflux-run -- %s`, with `{targets}` replaced by the targets that cover the files you changed:\n", p.Test.Scoped)
		for _, s := range p.Test.Scope {
			fmt.Fprintf(b, "  - %s: %s\n", codeList(s.Paths, ""), codeList(s.Targets, ""))
		}
		b.WriteString("  A changed file that matches none of these is covered by the full suite, which Conflux runs; you run the targets above.\n")
	case p.Test.Scoped != "":
		fmt.Fprintf(b, "- Scoped tests: `conflux-run -- %s`, with `{targets}` replaced by the tests that cover your change.\n", p.Test.Scoped)
	default:
		fmt.Fprintf(b, "- Tests: the profile has no scoped test command. Run only the tests that cover your change with `conflux-run -- <command>`; the full suite (`%s`) is run by Conflux when it merges.\n", p.Test.Full)
	}
	b.WriteString("\n### Integrator-owned files\n\n")
	if len(p.OwnedFiles) == 0 {
		b.WriteString("None.\n\n")
	} else {
		b.WriteString("Don't edit these files. Conflux drops item changes to them and applies the entries from your report's \"## Owned files\" section.\n\n")
		for _, o := range p.OwnedFiles {
			fmt.Fprintf(b, "- `%s`: %s\n", o.Path, ownedFormat(o))
		}
		b.WriteString("\nIn the report, put each file's entries under a `### <path>` heading inside \"## Owned files\".\n\n")
	}
	if conv := strings.TrimSpace(p.Conventions); conv != "" {
		b.WriteString("### Conventions\n\n")
		b.WriteString(demote(conv, subBody))
		b.WriteString("\n\n")
	}
}

func ownedFormat(o profile.OwnedFile) string {
	switch o.Handler {
	case profile.HandlerChangelog:
		return fmt.Sprintf("changelog. Give the lines to add under the %q heading as Markdown list items in the file's style, each group under a `#### <Category>` heading (Added, Changed, Deprecated, Removed, Fixed or Security).", o.Heading)
	case profile.HandlerUnion:
		return "lines are combined from every item. Give the lines to add, exactly as they should appear."
	case profile.HandlerRegenerate:
		return fmt.Sprintf("regenerated by Conflux with `%s`. Give no entries; mention the file only if your change needs it regenerated.", o.Command)
	case profile.HandlerCommand:
		return fmt.Sprintf("updated by Conflux through `%s`, which receives your entries. Give the entries as lines.", o.Command)
	default:
		return "give the entries it needs."
	}
}

func writeLimits(b *strings.Builder, in ItemInput) {
	b.WriteString("## Limits\n\n")
	if in.MaxAttempts > 0 {
		fmt.Fprintf(b, "- Attempt %d of %d\n", in.Attempt, in.MaxAttempts)
	} else {
		fmt.Fprintf(b, "- Attempt %d\n", in.Attempt)
	}
	if in.TimeLimit > 0 {
		fmt.Fprintf(b, "- Time limit: %s for this attempt\n", formatDuration(in.TimeLimit))
	} else {
		b.WriteString("- Time limit: none\n")
	}
	if in.BudgetLeftUSD > 0 {
		fmt.Fprintf(b, "- Budget left for the unit: $%.2f\n", in.BudgetLeftUSD)
	} else {
		b.WriteString("- Budget: no cost limit\n")
	}
	b.WriteString("\n")
}

// formatDuration writes d, rounded to the second, as hours, minutes and
// seconds without zero parts: "1h30m", "45m", "1m30s".
func formatDuration(d time.Duration) string {
	d = d.Round(time.Second)
	hours := d / time.Hour
	minutes := (d % time.Hour) / time.Minute
	seconds := (d % time.Minute) / time.Second
	var out string
	if hours > 0 {
		out += fmt.Sprintf("%dh", hours)
	}
	if minutes > 0 {
		out += fmt.Sprintf("%dm", minutes)
	}
	if seconds > 0 || out == "" {
		out += fmt.Sprintf("%ds", seconds)
	}
	return out
}

func writePrevious(b *strings.Builder, in ItemInput) {
	failure := strings.TrimSpace(in.PreviousFailure)
	report := strings.TrimSpace(in.PreviousReport)
	if in.Attempt <= 1 && failure == "" && report == "" {
		return
	}
	b.WriteString("## Previous attempt\n\n")
	b.WriteString("This is a retry. Your worktree keeps the earlier attempt's commits: decide whether to build on them or reset, and say which in the report.\n\n")
	b.WriteString("### What failed\n\n")
	if failure != "" {
		b.WriteString(demote(failure, subBody))
	} else {
		b.WriteString("Not recorded.")
	}
	b.WriteString("\n\n### The previous report\n\n")
	if report != "" {
		b.WriteString(demote(report, subBody))
	} else {
		b.WriteString("The previous attempt left no report.")
	}
	b.WriteString("\n\n")
}

// dependencies returns the item's direct dependencies and its indirect ones
// (reachable through a direct dependency, not direct themselves), each
// sorted. IDs not in the unit are ignored.
func dependencies(unit *model.Unit, id string) (direct, indirect []string) {
	seen := map[string]bool{id: true}
	for _, dep := range unit.Items[id].DependsOn {
		if _, ok := unit.Items[dep]; ok && !seen[dep] {
			seen[dep] = true
			direct = append(direct, dep)
		}
	}
	stack := append([]string{}, direct...)
	for len(stack) > 0 {
		cur := stack[len(stack)-1]
		stack = stack[:len(stack)-1]
		for _, dep := range unit.Items[cur].DependsOn {
			if _, ok := unit.Items[dep]; !ok || seen[dep] {
				continue
			}
			seen[dep] = true
			indirect = append(indirect, dep)
			stack = append(stack, dep)
		}
	}
	sort.Strings(direct)
	sort.Strings(indirect)
	return direct, indirect
}

func itemIDs(unit *model.Unit) []string {
	ids := make([]string, 0, len(unit.Items))
	for id := range unit.Items {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// codeList formats values as a comma-separated list of code spans, or
// returns none when there are no values.
func codeList(values []string, none string) string {
	if len(values) == 0 {
		return none
	}
	parts := make([]string, len(values))
	for i, v := range values {
		parts[i] = "`" + v + "`"
	}
	return strings.Join(parts, ", ")
}
