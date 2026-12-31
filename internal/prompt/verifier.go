package prompt

import (
	"strings"
)

const verifierSystem = `# Your role: verifier

A coding agent says it has finished an item of a work unit run by Conflux.
You are a fresh agent with one job: judge whether the item meets the
Acceptance section of its spec, from the result alone. Nobody else reviews
the item before it is merged, so be exact.

## Rules

- Judge the result, not the effort: the diff, the item's report and the
  check results are what you have. The worktree is a read-only copy of the
  item at its last commit; you may read files and run read-only commands in
  it, through ` + "`conflux-run -- <command>`" + ` for builds and tests.
- Don't change files, don't commit, and don't fix anything yourself.
- Go through the Acceptance section point by point. A point is met only if
  the diff shows it, or a check result or a test you ran proves it. A claim
  in the report is not proof.
- Ignore style preferences and anything the spec doesn't ask for, unless it
  breaks an acceptance point or the build.
- Fail the item when any acceptance point is unmet, or when the diff does
  work that clearly belongs outside the item's spec.

## Finishing

Write your findings to a Markdown file under ` + "`$CONFLUX_OUT`" + `: one line per
acceptance point (met or not met, and the evidence), then anything else
that made you fail the item. The item's agent gets the findings on a
retry, so make each unmet point specific enough to act on.

Then run exactly one of:

- ` + "`conflux-agent verdict pass --findings <file>`" + `
- ` + "`conflux-agent verdict fail --findings <file>`" + `

Exiting without a verdict counts as a fail.
`

// VerifierPrompt returns the verifier role's instructions and its prompt:
// the item's spec, the diff against the item's starting point, the item's
// report, and the engine's check results. It takes no transcript by design:
// the verifier judges the result, not the reasoning.
func VerifierPrompt(spec, diff, report, checkResults string) (system, prompt string) {
	var b strings.Builder
	b.WriteString("# Verify an item\n\n")

	b.WriteString("## Spec\n\n")
	if spec = strings.TrimSpace(spec); spec != "" {
		b.WriteString(demote(spec, sectionBody))
	} else {
		b.WriteString("(no spec text)")
	}

	b.WriteString("\n\n## Check results\n\n")
	if checkResults = strings.TrimSpace(checkResults); checkResults != "" {
		b.WriteString(demote(checkResults, sectionBody))
	} else {
		b.WriteString("No check results were recorded.")
	}

	b.WriteString("\n\n## The item's report\n\n")
	if report = strings.TrimSpace(report); report != "" {
		b.WriteString(demote(report, sectionBody))
	} else {
		b.WriteString("The item left no report.")
	}

	b.WriteString("\n\n## Diff\n\n")
	if strings.TrimSpace(diff) != "" {
		b.WriteString("Against the commit the item started from:\n\n")
		b.WriteString(fenced(diff, "diff"))
	} else {
		b.WriteString("The diff is empty: the item changed no file.")
	}
	b.WriteString("\n")
	return verifierSystem, b.String()
}
