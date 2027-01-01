package engine_test

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gxmas/conflux/internal/agent/fake"
	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/engine"
)

const changelogProfile = `version: 1
test:
  full: "true"
owned_files:
  - {path: CHANGELOG.md, handler: changelog, heading: Unreleased}
`

const baseChangelog = "# Changelog\n\n## [1.0.0]\n\n### Added\n\n- Old thing\n"

// commitFile commits name with content on repo's main branch.
func commitFile(t *testing.T, repo, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(repo, name), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	gitT(t, repo, "add", name)
	gitT(t, repo, "commit", "-q", "-m", "Add "+name)
}

// ownedReport is itemReport with owned as its "## Owned files" section.
func ownedReport(owned string) string {
	return strings.Replace(itemReport, "## Owned files\nnone\n", "## Owned files\n\n"+owned+"\n", 1)
}

// ownedAttempt is an attempt that commits files, with report.md holding
// owned as its owned-file entries, and finishes.
func ownedAttempt(files map[string]string, owned string) []fake.Action {
	files["report.md"] = ownedReport(owned)
	return []fake.Action{
		{Write: files, Commit: "Work"},
		{Agent: []string{"done", "--report", "report.md"}},
	}
}

// TestOwnedChangelogStripped: the item's own edit of CHANGELOG.md is
// dropped and logged, and its report entries land under "## Unreleased" /
// "### Added" in its merge commit.
func TestOwnedChangelogStripped(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	repo := newRepo(t, true)
	setProfile(t, repo, changelogProfile)
	commitFile(t, repo, "CHANGELOG.md", baseChangelog)
	base := gitT(t, repo, "rev-parse", "main")
	unit := newUnit(t, "demo", map[string]string{"app": repo}, map[string]string{"a": "app"})
	startEngine(t, home, map[string][]fake.Action{
		"a/1": ownedAttempt(map[string]string{"a.txt": "a\n", "CHANGELOG.md": "edited by the agent\n"},
			"### CHANGELOG.md\n\n#### Added\n\n- New thing from a"),
		"integrator/": reviewScript(nil),
	})
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	events := waitEvent(t, home, runID, core.EvUnitComplete)

	var stripped []core.OwnedStrippedData
	for _, ev := range events {
		if ev.Type == core.EvOwnedStripped && ev.Item == "a" {
			var d core.OwnedStrippedData
			if err := json.Unmarshal(ev.Data, &d); err != nil {
				t.Fatal(err)
			}
			stripped = append(stripped, d)
		}
	}
	if want := []core.OwnedStrippedData{{Repo: "app", Files: []string{"CHANGELOG.md"}}}; !reflect.DeepEqual(stripped, want) {
		t.Errorf("owned.stripped %+v, want %+v", stripped, want)
	}
	want := "# Changelog\n\n## Unreleased\n\n### Added\n\n- New thing from a\n\n## [1.0.0]\n\n### Added\n\n- Old thing"
	if got := gitT(t, repo, "show", "conflux/demo:CHANGELOG.md"); got != want {
		t.Errorf("CHANGELOG.md on the unit branch:\n%s\nwant:\n%s", got, want)
	}
	if got := gitT(t, repo, "log", "--first-parent", "--format=%s", base+"..conflux/demo"); got != "Merge a: Item a" {
		t.Errorf("first-parent log %q, want the one merge commit", got)
	}
}

// TestOwnedChangelogTwoItems: two items started on the same base both edit
// CHANGELOG.md and add to "### Added"; both merge without a conflict and
// both entries end up under the one category.
func TestOwnedChangelogTwoItems(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	repo := newRepo(t, true)
	setProfile(t, repo, changelogProfile)
	commitFile(t, repo, "CHANGELOG.md", baseChangelog)
	commitFile(t, repo, ".gitignore", "report.md\n") // the two reports differ
	unit := newUnit(t, "demo", map[string]string{"app": repo}, map[string]string{"a": "app", "b": "app"})
	startEngine(t, home, map[string][]fake.Action{
		"a/1": ownedAttempt(map[string]string{"a.txt": "a\n", "CHANGELOG.md": "from a\n"},
			"### CHANGELOG.md\n\n#### Added\n\n- Thing a"),
		"b/1": ownedAttempt(map[string]string{"b.txt": "b\n", "CHANGELOG.md": "from b\n"},
			"### CHANGELOG.md\n\n#### Fixed\n\n- Bug b\n\n#### Added\n\n- Thing b"),
		"integrator/": reviewScript(nil),
	})
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	events := waitEvent(t, home, runID, core.EvUnitComplete)
	bases := map[string]bool{}
	for _, ev := range events {
		if ev.Type == core.EvItemStarted {
			var d core.ItemStartedData
			if err := json.Unmarshal(ev.Data, &d); err != nil {
				t.Fatal(err)
			}
			bases[d.BaseCommit] = true
		}
	}
	if len(bases) != 1 {
		t.Fatalf("items started on %d bases, want 1 so that their CHANGELOG.md edits conflict", len(bases))
	}
	if n := countEvents(events, core.EvItemFailed, "a") + countEvents(events, core.EvItemFailed, "b"); n != 0 {
		t.Errorf("%d item.failed events:\n%v", n, eventTypes(events))
	}

	unreleased := func(added ...string) string {
		return "# Changelog\n\n## Unreleased\n\n### Added\n\n" + strings.Join(added, "\n") +
			"\n\n### Fixed\n\n- Bug b\n\n## [1.0.0]\n\n### Added\n\n- Old thing"
	}
	got := gitT(t, repo, "show", "conflux/demo:CHANGELOG.md")
	if got != unreleased("- Thing a", "- Thing b") && got != unreleased("- Thing b", "- Thing a") {
		t.Errorf("CHANGELOG.md on the unit branch:\n%s", got)
	}
}

// TestOwnedRegenerateFailure: a failing regenerate command fails the item
// with reason "handler" and its log, asks the human whether to retry, and
// leaves the unit branch where it was.
func TestOwnedRegenerateFailure(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	repo := newRepo(t, true)
	setProfile(t, repo, "version: 1\ntest:\n  full: \"true\"\nowned_files:\n  - {path: gen.lock, handler: regenerate, command: \"echo broken; exit 3\"}\n")
	base := gitT(t, repo, "rev-parse", "main")
	unit := newUnit(t, "demo", map[string]string{"app": repo}, map[string]string{"a": "app"})
	startEngine(t, home, map[string][]fake.Action{
		"a/1": ownedAttempt(map[string]string{"a.txt": "a\n", "gen.lock": "stale\n"}, "### gen.lock"),
	})
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	waitStates(t, home, runID, map[string]string{"a": string(core.ItemWaiting)})
	events := waitEvent(t, home, runID, core.EvQuestionAsked)

	failed, next := failedEvent(t, events, "a")
	wantLog := filepath.Join(engine.AttemptDir(home, runID, "a", 1), engine.OwnedDir, "1.log")
	if failed.Reason != engine.HandlerReason || failed.Output != wantLog {
		t.Errorf("item.failed %+v, want reason %q and log %s", failed, engine.HandlerReason, wantLog)
	}
	if next != core.EvQuestionAsked {
		t.Errorf("event after item.failed: %s, want question.asked", next)
	}
	data, err := os.ReadFile(wantLog)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "broken") || !strings.Contains(string(data), "exit status 3") {
		t.Errorf("handler log:\n%s", data)
	}
	if got := gitT(t, repo, "rev-parse", "conflux/demo"); got != base {
		t.Errorf("unit branch moved to %s", got)
	}
}

// TestOwnedUnionAndCommand: a union file gets the report's new lines only,
// and a command handler gets the file path and an entries file.
func TestOwnedUnionAndCommand(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	repo := newRepo(t, true)
	setProfile(t, repo, `version: 1
test:
  full: "true"
owned_files:
  - {path: .gitignore, handler: union}
  - {path: "notes/*.txt", handler: command, command: "sh -c 'cat \"$2\" >> \"$1\"' append"}
`)
	commitFile(t, repo, ".gitignore", "bin/\n")
	unit := newUnit(t, "demo", map[string]string{"app": repo}, map[string]string{"a": "app"})
	startEngine(t, home, map[string][]fake.Action{
		"a/1": ownedAttempt(map[string]string{"a.txt": "a\n"},
			"### .gitignore\n\nbin/\ntmp/\n\n### `notes/a.txt`\n\nnote from a"),
		"integrator/": reviewScript(nil),
	})
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	waitEvent(t, home, runID, core.EvUnitComplete)

	if got := gitT(t, repo, "show", "conflux/demo:.gitignore"); got != "bin/\ntmp/" {
		t.Errorf(".gitignore = %q", got)
	}
	if got := gitT(t, repo, "show", "conflux/demo:notes/a.txt"); got != "note from a" {
		t.Errorf("notes/a.txt = %q", got)
	}
}
