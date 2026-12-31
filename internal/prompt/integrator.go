package prompt

import (
	"fmt"
	"strings"

	"github.com/gxmas/conflux/internal/agentcli"
)

// Integrator task kinds.
const (
	KindConflict    = "conflict"     // git reported a text conflict
	KindOverlap     = "overlap"      // the item's report names overlaps with merged items
	KindOwnedReview = "owned-review" // end-of-run review of integrator-owned files
)

// Conventional values of Side.Role.
const (
	RoleBeingMerged   = "being merged"
	RoleMergedSince   = "merged since the item started"
	RoleAlreadyMerged = "already merged"
)

// Side is one item whose work the integrator weighs: the item being merged,
// or an item merged before it.
type Side struct {
	Item   string // item ID
	Title  string
	Role   string // how it relates to the task, such as RoleBeingMerged
	Spec   string
	Report string
}

const integratorCommonFormat = `# Your role: integrator

Conflux merges the finished items of a work unit into one unit branch per
repo. You are the integrator agent, started for one task, described below.
You work in the repo's integrator worktree, which holds the merge in
progress. Stop when the task is done.

## Rules for every task

- Don't add features, don't rewrite either side's approach, and don't touch
  code beyond what the task needs and what is needed to build.
- Don't fix failing tests or finish an item's work: that goes back to the
  item, with the reports.
- Don't commit, push, or change branches: Conflux builds, runs the checks
  and makes the commit after you finish.
- Run builds and tests through ` + "`conflux-run -- <command>`" + `.
- To send the item back to its agent (for example, it was built on code that
  has since changed shape), write notes the agent can act on and run
  ` + "`conflux-agent rework --notes <file>`" + `, then end your session.
- Finish with ` + "`conflux-agent done --report <file>`" + `. The report needs the
  same ` + "`##`" + ` sections as an item report: %s.
  Keep it short and write "None." where a section has nothing.
`

const integratorConflict = `
## Your task: resolve a merge conflict

Git reported conflicts merging the item into the unit branch. Sort every
conflict into one kind and act on it:

| Kind | Example | Action |
|---|---|---|
| mechanical | Both sides add to a list or an import block | Resolve, combining both |
| compatible | Both change one function for different, compatible reasons | Resolve, keeping both intents, and explain how |
| intent | Both change behavior and nothing in the specs or the unit goal says which wins | Don't resolve; record it and stop |

- Resolve hunk by hunk with the code's structure in mind, not by joining
  text. Check that brackets, imports and declarations still make sense.
- Record every conflict, resolved or not, with
  ` + "`conflux-agent resolve --file <path> --kind mechanical|compatible|intent --note <how it was resolved, or why it can't be>`" + `.
- Build after resolving. Leave the resolved files in the worktree.
- If any conflict is an intent conflict, record it and finish without
  guessing: the human decides.
`

const integratorOverlap = `
## Your task: review an overlap

Git merged the item cleanly, but its report names other items it shares
code with. Check that the two sides are consistent with each other: names,
behavior, wording of user-facing text, assumptions about shared code.

- If they are consistent, say so in the report and finish with
  ` + "`conflux-agent done`" + `.
- If they are not, don't fix it yourself: send the item back with
  ` + "`conflux-agent rework --notes <file>`" + `, naming each inconsistency, where it
  is, and what the item should change.
`

const integratorOwnedReview = `
## Your task: review the integrator-owned files

Every item of the unit has been merged. Entries in integrator-owned files
(such as the changelog) were added item by item and may have gone stale as
later items landed. Review them against what was merged:

- Fix entries that are wrong, duplicated or out of date in the owned files.
- Look for leftover "for now" and "not yet" text in the unit's changes
  (listed below) and update it where later items made it untrue.
- Edit only the owned files and the lines that contain those phrases.
  Anything bigger goes into the report under "## Left out" as a question.
`

// IntegratorPrompt returns the integrator role's instructions for a task of
// the given kind (KindConflict, KindOverlap or KindOwnedReview) and its
// prompt. hunks is the material to work on: the conflicting hunks, the
// overlap diff, or the owned files and phrase hits. sides are the items
// involved, in the order given. It panics on an unknown kind, which is a
// programming error in the caller.
func IntegratorPrompt(kind string, hunks string, sides []Side, unitGoal string) (system, prompt string) {
	var task, title, material, empty string
	switch kind {
	case KindConflict:
		task, title = integratorConflict, "Resolve a merge conflict"
		material, empty = "Conflicting hunks", "No hunks were given; look at the conflicted files with `git status`."
	case KindOverlap:
		task, title = integratorOverlap, "Review an overlap"
		material, empty = "Diff", "No diff was given."
	case KindOwnedReview:
		task, title = integratorOwnedReview, "Review the integrator-owned files"
		material, empty = "Owned files and phrase hits", "Nothing was given; read the owned files in the worktree."
	default:
		panic(fmt.Sprintf("prompt: unknown integrator kind %q", kind))
	}

	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", title)

	b.WriteString("## Unit goal\n\n")
	if goal := strings.TrimSpace(unitGoal); goal != "" {
		b.WriteString(demote(goal, sectionBody))
	} else {
		b.WriteString("The unit states no goal.")
	}
	b.WriteString("\n\n")

	fmt.Fprintf(&b, "## %s\n\n", material)
	if strings.TrimSpace(hunks) != "" {
		b.WriteString(fenced(hunks, ""))
	} else {
		b.WriteString(empty)
	}
	b.WriteString("\n\n")

	b.WriteString("## Items\n\n")
	if len(sides) == 0 {
		b.WriteString("No items were given.\n\n")
	}
	for _, s := range sides {
		fmt.Fprintf(&b, "### %s: %s", s.Item, s.Title)
		if s.Role != "" {
			fmt.Fprintf(&b, " (%s)", s.Role)
		}
		b.WriteString("\n\n#### Spec\n\n")
		if spec := strings.TrimSpace(s.Spec); spec != "" {
			b.WriteString(demote(spec, subSubBody))
		} else {
			b.WriteString("(no spec text)")
		}
		b.WriteString("\n\n#### Report\n\n")
		if report := strings.TrimSpace(s.Report); report != "" {
			b.WriteString(demote(report, subSubBody))
		} else {
			b.WriteString("(no report)")
		}
		b.WriteString("\n\n")
	}
	return fmt.Sprintf(integratorCommonFormat, strings.Join(agentcli.RequiredSections, ", ")) + task, strings.TrimRight(b.String(), "\n") + "\n"
}
