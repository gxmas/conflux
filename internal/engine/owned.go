package engine

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/gxmas/conflux/internal/agentcli"
	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/gitx"
	"github.com/gxmas/conflux/internal/profile"
)

// HandlerReason is the item.failed reason of an item whose merge stopped
// because an owned-file handler failed or edited a file that is not owned.
const HandlerReason = "handler"

// OwnedDir, in an attempt folder, holds one <k>.log per owned-file handler
// that ran a command or failed, numbered from 1, and the entries files
// given to command handlers.
const OwnedDir = "owned"

// Names inside OwnedDir.
const (
	logSuffix     = ".log"
	entriesSuffix = ".entries"
)

// ownedFilesSection is the item report's "##" section holding the entries
// for owned files.
const ownedFilesSection = "Owned files"

// Heading levels of the item report's owned-file entries and of a
// changelog.
const (
	reportSectionLevel     = 2 // "## Owned files" in the report
	entryPathLevel         = 3 // "### <path>" under it
	entryCategoryLevel     = 4 // "#### <Category>" under a changelog's path
	changelogReleaseLevel  = 2 // "## Unreleased" in the changelog
	changelogCategoryLevel = 3 // "### Added" under it
)

// newChangelog is the content a changelog handler starts from when the
// file doesn't exist.
const newChangelog = "# Changelog\n"

// changelogCategories are the Keep a Changelog categories, in the order
// they appear under a release. Other categories go after them.
var changelogCategories = []string{"Added", "Changed", "Deprecated", "Removed", "Fixed", "Security"}

// ownedTarget is an owned file a handler runs for, with the item's report
// entries for it (none for a regenerated file the item changed but gave no
// entries for).
type ownedTarget struct {
	path    string
	file    profile.OwnedFile
	entries []string
}

// applyOwned handles the profile-owned files in res, the merge of item
// it of j's batch on base in the integrator's worktree integ, whose conflicts, if
// any, are all in owned files and left in progress: it drops the item's
// changes to owned files since its merge base, restoring them from base
// and recording owned.stripped, commits a merge left in progress, then
// runs the handler of every owned file the item's report has entries for,
// and of every regenerated file the item changed, and amends the merge
// commit with the result. It returns the merge commit to go on with:
// res.Commit itself when nothing changed. On a failure it resets integ to
// base and returns the item.failed data: reason HandlerReason, with a log
// as Output, when the report has entries for a file that is not owned or a
// handler fails or edits a file that is not owned. An error means nothing
// more is to be recorded.
func (l *runLoop) applyOwned(j batchJob, it batchItem, integ, base string, res gitx.MergeResult) (string, *core.ItemFailedData, error) {
	prof := j.r.profiles[j.repo]
	if len(prof.OwnedFiles) == 0 {
		return res.Commit, nil, nil
	}
	fail := func(f *core.ItemFailedData, err error) (string, *core.ItemFailedData, error) {
		if err != nil {
			return "", nil, err
		}
		if resetErr := gitx.ResetHard(integ, base); resetErr != nil {
			l.e.log.Printf("run %s: merge of %s: %v", j.r.id, it.id, resetErr)
		}
		return "", f, nil
	}
	gitFailed := func(err error) (string, *core.ItemFailedData, error) {
		return fail(&core.ItemFailedData{Reason: "merge: " + err.Error()}, nil)
	}
	attemptDir := AttemptDir(l.e.home, j.r.id, it.id, it.attempt)
	logDir := filepath.Join(attemptDir, OwnedDir)

	stripped, err := itemOwnedChanges(prof, integ, base, it.branch)
	if err != nil {
		return gitFailed(err)
	}
	report, err := os.ReadFile(filepath.Join(attemptDir, agentcli.ReportFile))
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return gitFailed(err)
	}
	targets, notOwned := ownedTargets(prof, string(report), stripped)
	if len(stripped) == 0 && len(targets) == 0 && len(notOwned) == 0 {
		return res.Commit, nil, nil
	}
	if err := os.MkdirAll(logDir, 0o700); err != nil {
		return "", nil, err
	}
	if len(notOwned) > 0 {
		return fail(handlerFailure(logDir, "the report has entries for files that are not owned: "+strings.Join(notOwned, ", ")))
	}

	merge := res.Commit
	if len(stripped) > 0 {
		if err := gitx.RestorePaths(integ, base, stripped); err != nil {
			return gitFailed(err)
		}
		if err := l.recordLive(j.r, core.EvOwnedStripped, it.id, core.OwnedStrippedData{Repo: j.repo, Files: stripped}); err != nil {
			return "", nil, err
		}
	}
	if len(res.Conflicts) > 0 {
		if merge, err = gitx.CommitMerge(integ, mergeMessage(it.spec)); err != nil {
			return gitFailed(err)
		}
	}
	for _, t := range targets {
		if f, err := l.runHandler(j, it, integ, logDir, t); f != nil || err != nil {
			return fail(f, err)
		}
	}

	tracked, err := gitx.TrackedChanges(integ)
	if err != nil {
		return gitFailed(err)
	}
	if others := slices.DeleteFunc(slices.Clone(tracked), prof.IsOwned); len(others) > 0 {
		return fail(handlerFailure(logDir, "handlers changed files that are not owned: "+strings.Join(others, ", ")))
	}
	untracked, err := gitx.UntrackedFiles(integ)
	if err != nil {
		return gitFailed(err)
	}
	stage := append(tracked, keepOwned(prof, untracked)...)
	if len(stage) == 0 {
		return merge, nil, nil
	}
	commit, err := gitx.Amend(integ, stage)
	if err != nil {
		return gitFailed(err)
	}
	return commit, nil, nil
}

// itemOwnedChanges lists the owned files that branch changed since its
// merge base with base, in the repo of the worktree integ.
func itemOwnedChanges(prof *profile.Profile, integ, base, branch string) ([]string, error) {
	g := gitx.Repo{Dir: integ}
	from, err := g.MergeBase(base, branch)
	if err != nil {
		return nil, err
	}
	changed, err := g.ChangedFiles(from, branch)
	if err != nil {
		return nil, err
	}
	return keepOwned(prof, changed), nil
}

// keepOwned removes from files, in place, the files that are not owned in
// prof, and returns the rest.
func keepOwned(prof *profile.Profile, files []string) []string {
	return slices.DeleteFunc(files, func(f string) bool { return !prof.IsOwned(f) })
}

// onlyOwned reports whether every file of files is owned in prof; it is
// true when files is empty.
func onlyOwned(prof *profile.Profile, files []string) bool {
	return !slices.ContainsFunc(files, func(f string) bool { return !prof.IsOwned(f) })
}

// ownedTargets lists the owned files whose handlers run for report: each
// "### <path>" entry of its owned-files section, in report order, then each
// file of stripped, the item's changes to owned files, with the regenerate
// handler and no entry. notOwned lists the entry paths no owned file
// matches.
func ownedTargets(prof *profile.Profile, report string, stripped []string) (targets []ownedTarget, notOwned []string) {
	for _, e := range ownedEntries(report) {
		path := strings.Trim(e.title, "`")
		file, ok := prof.Owned(path)
		if !ok {
			notOwned = append(notOwned, path)
			continue
		}
		targets = append(targets, ownedTarget{path: path, file: file, entries: e.lines})
	}
	for _, path := range stripped {
		file, _ := prof.Owned(path)
		listed := slices.ContainsFunc(targets, func(t ownedTarget) bool { return t.path == path })
		if file.Handler == profile.HandlerRegenerate && !listed {
			targets = append(targets, ownedTarget{path: path, file: file})
		}
	}
	return targets, notOwned
}

// ownedEntries returns the "### <path>" subsections of report's
// "## Owned files" section, or nil when it has none.
func ownedEntries(report string) []mdSection {
	_, entries := splitSections(reportSection(report, ownedFilesSection), entryPathLevel)
	return entries
}

// reportSection returns the lines of the "## <title>" section of report,
// title matched without regard to case, or nil when it has none.
func reportSection(report, title string) []string {
	_, sections := splitSections(splitLines(report), reportSectionLevel)
	i := slices.IndexFunc(sections, func(s mdSection) bool { return strings.EqualFold(s.title, title) })
	if i < 0 {
		return nil
	}
	return sections[i].lines
}

// runHandler applies t's handler in the integrator's worktree integ. It
// returns the item.failed data when the handler fails, with its log in
// logDir, which must exist. An error means nothing more is to be recorded.
func (l *runLoop) runHandler(j batchJob, it batchItem, integ, logDir string, t ownedTarget) (*core.ItemFailedData, error) {
	path := filepath.Join(integ, t.path)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return handlerFailure(logDir, err.Error())
	}
	switch t.file.Handler {
	case profile.HandlerRegenerate:
		return l.runHandlerCommand(j, it, integ, logDir, t.file.Command)
	case profile.HandlerCommand:
		entries := filepath.Join(logDir, strings.ReplaceAll(t.path, "/", "_")+entriesSuffix)
		if err := os.WriteFile(entries, []byte(strings.Join(t.entries, "\n")+"\n"), 0o600); err != nil {
			return nil, err
		}
		return l.runHandlerCommand(j, it, integ, logDir, t.file.Command+" "+shellQuote(t.path)+" "+shellQuote(entries))
	}
	// The changelog and union handlers edit the file themselves.
	old, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return handlerFailure(logDir, err.Error())
	}
	var text string
	if t.file.Handler == profile.HandlerUnion {
		text = unionLines(string(old), t.entries)
	} else if text, err = addChangelogEntries(string(old), t.file.Heading, t.entries); err != nil {
		return handlerFailure(logDir, t.path+": "+err.Error())
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		return handlerFailure(logDir, err.Error())
	}
	return nil, nil
}

// runHandlerCommand runs a handler's command in integ under a merge-class
// heavy slot, with its output saved to the next log in logDir, and returns
// the item.failed data when it fails. An error means nothing more is to be
// recorded.
func (l *runLoop) runHandlerCommand(j batchJob, it batchItem, integ, logDir, command string) (*core.ItemFailedData, error) {
	release, err := l.e.AcquireHeavy(l.ctx, ClassMerge, j.r.id, it.id)
	if err != nil {
		return nil, err
	}
	defer release()
	log := nextLog(logDir)
	passed, err := l.runCommand(integ, command, log)
	if err != nil || passed {
		return nil, err
	}
	return &core.ItemFailedData{Reason: HandlerReason, Output: log}, nil
}

// handlerFailure writes msg to the next log in logDir, which must exist,
// and returns the item.failed data naming it. An error means the log couldn't be written.
func handlerFailure(logDir, msg string) (*core.ItemFailedData, error) {
	log := nextLog(logDir)
	if err := os.WriteFile(log, []byte(msg+"\n"), 0o600); err != nil {
		return nil, err
	}
	return &core.ItemFailedData{Reason: HandlerReason, Output: log}, nil
}

// nextLog is the path of the first <k>.log not yet in dir, counting from 1.
func nextLog(dir string) string {
	logs, _ := filepath.Glob(filepath.Join(dir, "*"+logSuffix)) // the pattern is well formed
	return filepath.Join(dir, fmt.Sprintf("%d%s", len(logs)+1, logSuffix))
}

// shellQuote quotes s as one word for sh.
func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'"
}

// failedMergeLocked follows item.failed d, recorded for item by its merge.
// A failing handler becomes a question, retry or drop, as another attempt
// of the item's agent would not change the handler; any other failure goes
// to retryLocked. l.mu must be held.
func (l *runLoop) failedMergeLocked(r *activeRun, item string, d core.ItemFailedData) error {
	if d.Reason != HandlerReason {
		return l.retryLocked(r, item)
	}
	return l.raiseQuestionLocked(r, core.QuestionAskedData{
		ID:      nextQuestionID(r.state),
		Item:    item,
		Text:    fmt.Sprintf("An owned-file handler failed while merging item %s (log: %s). Retry it or drop it?", item, d.Output),
		Options: []string{core.AnswerRetry, core.AnswerDrop},
	})
}

// unionLines appends to text each line of entries it doesn't have yet,
// skipping blank lines.
func unionLines(text string, entries []string) string {
	have := map[string]bool{}
	for _, line := range splitLines(text) {
		have[line] = true
	}
	var b strings.Builder
	b.WriteString(text)
	if text != "" && !strings.HasSuffix(text, "\n") {
		b.WriteString("\n")
	}
	for _, line := range entries {
		if strings.TrimSpace(line) == "" || have[line] {
			continue
		}
		have[line] = true
		b.WriteString(line + "\n")
	}
	return b.String()
}

// addChangelogEntries adds entries, lines grouped under "#### <Category>"
// headings, to the changelog text (newChangelog when empty): each group's
// lines go at the end of the "### <Category>" subsection of the
// "## <heading>" release (brackets and case ignored), which are created
// when missing: the release before the first one, a category before the
// first that comes later in changelogCategories. The release's blank lines
// are normalized. It fails when entries have lines outside a category.
func addChangelogEntries(text, heading string, entries []string) (string, error) {
	loose, groups := splitSections(entries, entryCategoryLevel)
	if len(trimBlank(loose)) > 0 {
		return "", fmt.Errorf("entries outside a \"#### <Category>\" heading: %q", strings.Join(trimBlank(loose), "\n"))
	}
	if text == "" {
		text = newChangelog
	}
	top, releases := splitSections(splitLines(text), changelogReleaseLevel)
	i := slices.IndexFunc(releases, func(s mdSection) bool { return sameTitle(s.title, heading) })
	if i < 0 {
		if n := len(top); n > 0 && strings.TrimSpace(top[n-1]) != "" {
			top = append(top, "")
		}
		releases = slices.Insert(releases, 0, newSection(changelogReleaseLevel, heading))
		i = 0
	}
	intro, categories := splitSections(releases[i].lines, changelogCategoryLevel)
	for _, g := range groups {
		if lines := trimBlank(g.lines); len(lines) > 0 {
			categories = addToCategory(categories, categoryName(g.title), lines)
		}
	}
	releases[i].lines = renderRelease(intro, categories)

	lines := top
	for _, s := range releases {
		lines = append(append(lines, s.heading), s.lines...)
	}
	return strings.TrimRight(strings.Join(lines, "\n"), "\n") + "\n", nil
}

// addToCategory appends lines to the category titled title, adding it
// before the first category that comes later in changelogCategories when
// categories has none.
func addToCategory(categories []mdSection, title string, lines []string) []mdSection {
	if i := slices.IndexFunc(categories, func(c mdSection) bool { return sameTitle(c.title, title) }); i >= 0 {
		categories[i].lines = append(trimBlank(categories[i].lines), lines...)
		return categories
	}
	rank := categoryRank(title)
	at := slices.IndexFunc(categories, func(c mdSection) bool { return categoryRank(c.title) > rank })
	if at < 0 {
		at = len(categories)
	}
	c := newSection(changelogCategoryLevel, title)
	c.lines = lines
	return slices.Insert(categories, at, c)
}

// renderRelease is the body of a changelog release: its intro, then each
// category, with one blank line around every block.
func renderRelease(intro []string, categories []mdSection) []string {
	out := []string{""}
	if intro = trimBlank(intro); len(intro) > 0 {
		out = append(append(out, intro...), "")
	}
	for _, c := range categories {
		out = append(append(append(out, c.heading, ""), trimBlank(c.lines)...), "")
	}
	return out
}

// categoryName is title spelled as in changelogCategories when it is one
// of them, else title.
func categoryName(title string) string {
	if i := categoryRank(title); i < len(changelogCategories) {
		return changelogCategories[i]
	}
	return title
}

// categoryRank is the index of title in changelogCategories, or its length
// for any other category.
func categoryRank(title string) int {
	if i := slices.IndexFunc(changelogCategories, func(c string) bool { return sameTitle(c, title) }); i >= 0 {
		return i
	}
	return len(changelogCategories)
}

// sameTitle reports whether two heading titles match, ignoring case and
// the brackets of "[Unreleased]".
func sameTitle(a, b string) bool {
	return strings.EqualFold(strings.Trim(a, "[] "), strings.Trim(b, "[] "))
}

// mdSection is a Markdown heading and the lines under it.
type mdSection struct {
	heading string // the heading line as written
	title   string // its text
	lines   []string
}

// newSection is a section with no lines and a heading of level.
func newSection(level int, title string) mdSection {
	return mdSection{heading: strings.Repeat("#", level) + " " + title, title: title}
}

// splitSections splits lines at the headings of level: pre holds the
// lines before the first one. A section runs to the next heading of level,
// so deeper headings stay in it.
func splitSections(lines []string, level int) (pre []string, sections []mdSection) {
	marker := strings.Repeat("#", level) + " "
	for _, line := range lines {
		switch {
		case strings.HasPrefix(line, marker):
			sections = append(sections, mdSection{heading: line, title: strings.TrimSpace(line[len(marker):])})
		case len(sections) == 0:
			pre = append(pre, line)
		default:
			last := &sections[len(sections)-1]
			last.lines = append(last.lines, line)
		}
	}
	return pre, sections
}

// splitLines splits text into lines, with CRLF read as LF and no empty
// last line for a final newline.
func splitLines(text string) []string {
	text = strings.ReplaceAll(text, "\r\n", "\n")
	return strings.Split(strings.TrimRight(text, "\n"), "\n")
}

// trimBlank drops the blank lines at both ends of lines.
func trimBlank(lines []string) []string {
	blank := func(s string) bool { return strings.TrimSpace(s) == "" }
	for len(lines) > 0 && blank(lines[0]) {
		lines = lines[1:]
	}
	for len(lines) > 0 && blank(lines[len(lines)-1]) {
		lines = lines[:len(lines)-1]
	}
	return lines
}
