package prompt

import (
	"strings"
)

// Markdown helpers. Reports and specs are embedded in prompts under their
// own headings, so their headings are demoted below the prompt's and code
// fences are respected when looking for headings.

const (
	minFenceLen     = 3 // a code fence is at least this many backticks or tildes
	maxFenceIndent  = 3 // a fence line may be indented by at most this many spaces
	maxHeadingLevel = 6 // ATX headings go from "#" to "######"
	noHeading       = maxHeadingLevel + 1
)

// fenceTracker follows fenced code blocks line by line.
type fenceTracker struct {
	open string // the opening fence ("```", "~~~~", ...) while inside a block
}

// step reports whether line is code (inside a fence, or a fence line itself).
func (f *fenceTracker) step(line string) bool {
	trimmed := strings.TrimLeft(line, " ")
	if len(line)-len(trimmed) > maxFenceIndent {
		return f.open != ""
	}
	if f.open == "" {
		if fence := fenceRun(trimmed); fence != "" {
			f.open = fence
			return true
		}
		return false
	}
	if fence := fenceRun(trimmed); fence != "" && fence[0] == f.open[0] && len(fence) >= len(f.open) && strings.TrimSpace(trimmed[len(fence):]) == "" {
		f.open = ""
	}
	return true
}

// fenceRun returns the run of minFenceLen or more backticks or tildes that
// starts trimmed, or "".
func fenceRun(trimmed string) string {
	if trimmed == "" || (trimmed[0] != '`' && trimmed[0] != '~') {
		return ""
	}
	n := 0
	for n < len(trimmed) && trimmed[n] == trimmed[0] {
		n++
	}
	if n < minFenceLen {
		return ""
	}
	return trimmed[:n]
}

// headingLevel returns the ATX heading level of line (1 to maxHeadingLevel),
// or 0.
func headingLevel(line string) int {
	n := 0
	for n < len(line) && line[n] == '#' {
		n++
	}
	if n == 0 || n > maxHeadingLevel {
		return 0
	}
	if n < len(line) && line[n] != ' ' && line[n] != '\t' {
		return 0
	}
	return n
}

// headingText returns a heading's text without its markers.
func headingText(line string) string {
	text := strings.TrimSpace(strings.TrimLeft(line, "#"))
	text = strings.TrimRight(text, "#")
	return strings.TrimSpace(text)
}

// splitLines normalizes CRLF to LF, drops trailing newlines and splits text
// into lines.
func splitLines(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	return strings.Split(strings.TrimRight(text, "\n"), "\n")
}

// demote shifts every heading of text so that the highest one is at level
// min. Text whose headings are already at min or lower is returned as is.
// Levels are capped at maxHeadingLevel.
func demote(text string, min int) string {
	text = strings.TrimSpace(text)
	if text == "" {
		return ""
	}
	lines := splitLines(text)
	top := noHeading
	var f fenceTracker
	for _, line := range lines {
		if f.step(line) {
			continue
		}
		if level := headingLevel(line); level > 0 && level < top {
			top = level
		}
	}
	if top == noHeading || top >= min {
		return text
	}
	shift := min - top
	f = fenceTracker{}
	for i, line := range lines {
		if f.step(line) {
			continue
		}
		if level := headingLevel(line); level > 0 {
			newLevel := level + shift
			if newLevel > maxHeadingLevel {
				newLevel = maxHeadingLevel
			}
			lines[i] = strings.Repeat("#", newLevel) + line[level:]
		}
	}
	return strings.Join(lines, "\n")
}

// section returns the body of the "## name" section of a report (name
// matched case-insensitively, headings inside code fences ignored), up to
// the next heading of level 1 or 2. found is false when there is no such
// section.
func section(text, name string) (body string, found bool) {
	lines := splitLines(text)
	var f fenceTracker
	start := -1
	end := len(lines)
	for i, line := range lines {
		if f.step(line) {
			continue
		}
		level := headingLevel(line)
		if level == 0 {
			continue
		}
		if start >= 0 && level <= 2 {
			end = i
			break
		}
		if start < 0 && level == 2 && strings.EqualFold(headingText(line), name) {
			start = i + 1
		}
	}
	if start < 0 {
		return "", false
	}
	return strings.TrimSpace(strings.Join(lines[start:end], "\n")), true
}

// fenced wraps content in a code fence longer than any backtick run in it,
// so the content can't close the fence.
func fenced(content, lang string) string {
	longest, run := 0, 0
	for i := 0; i < len(content); i++ {
		if content[i] == '`' {
			run++
			if run > longest {
				longest = run
			}
		} else {
			run = 0
		}
	}
	n := minFenceLen
	if longest >= n {
		n = longest + 1
	}
	fence := strings.Repeat("`", n)
	content = strings.TrimRight(strings.ReplaceAll(content, "\r\n", "\n"), "\n")
	return fence + lang + "\n" + content + "\n" + fence
}
