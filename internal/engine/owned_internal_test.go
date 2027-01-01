package engine

import (
	"reflect"
	"testing"

	"github.com/gxmas/conflux/internal/profile"
)

func TestAddChangelogEntries(t *testing.T) {
	cases := []struct {
		name, text, entries, want string
	}{
		{
			name:    "new file",
			entries: "#### Added\n\n- One",
			want:    "# Changelog\n\n## Unreleased\n\n### Added\n\n- One\n",
		},
		{
			name:    "release created before the first one",
			text:    "# Changelog\n## [1.0.0]\n\n- Old\n",
			entries: "#### Fixed\n- Bug",
			want:    "# Changelog\n\n## Unreleased\n\n### Fixed\n\n- Bug\n\n## [1.0.0]\n\n- Old\n",
		},
		{
			name:    "appended to an existing category, brackets and case ignored",
			text:    "# Changelog\n\n## [unreleased]\n\n### added\n\n- One\n  continued\n\n## [1.0.0]\n",
			entries: "#### Added\n- Two",
			want:    "# Changelog\n\n## [unreleased]\n\n### added\n\n- One\n  continued\n- Two\n\n## [1.0.0]\n",
		},
		{
			name:    "categories created in Keep a Changelog order, others last",
			text:    "## Unreleased\n\nIntro.\n\n### Changed\n- C\n### Docs\n- D\n",
			entries: "#### security\n- S\n#### Added\n- A\n#### Tests\n- T",
			want:    "## Unreleased\n\nIntro.\n\n### Added\n\n- A\n\n### Changed\n\n- C\n\n### Security\n\n- S\n\n### Docs\n\n- D\n\n### Tests\n\n- T\n",
		},
		{
			name:    "empty category skipped",
			text:    "## Unreleased\n",
			entries: "#### Added\n\n#### Fixed\n- F",
			want:    "## Unreleased\n\n### Fixed\n\n- F\n",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := addChangelogEntries(c.text, "Unreleased", splitLines(c.entries))
			if err != nil {
				t.Fatal(err)
			}
			if got != c.want {
				t.Errorf("got:\n%s\nwant:\n%s", got, c.want)
			}
		})
	}
	if _, err := addChangelogEntries("", "Unreleased", []string{"- no category"}); err == nil {
		t.Error("entries outside a category: no error")
	}
}

func TestUnionLines(t *testing.T) {
	cases := map[string]struct {
		text    string
		entries []string
		want    string
	}{
		"new file":           {"", []string{"a", "", "a", "b"}, "a\nb\n"},
		"only missing lines": {"a\nb\n", []string{"b", "c"}, "a\nb\nc\n"},
		"no final newline":   {"a", []string{"c"}, "a\nc\n"},
		"nothing new":        {"a\n", []string{"a"}, "a\n"},
	}
	for name, c := range cases {
		if got := unionLines(c.text, c.entries); got != c.want {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
		}
	}
}

func TestOwnedTargets(t *testing.T) {
	prof := &profile.Profile{OwnedFiles: []profile.OwnedFile{
		{Path: "CHANGELOG.md", Handler: profile.HandlerChangelog, Heading: "Unreleased"},
		{Path: "**/go.sum", Handler: profile.HandlerRegenerate, Command: "go mod tidy"},
	}}
	report := "# Report\n\n## Built\nx\n\n## Owned files\n\n### `CHANGELOG.md`\n\n#### Added\n- A\n\n### README\n\nx\n\n## Tests\nnone\n"
	targets, notOwned := ownedTargets(prof, report, []string{"CHANGELOG.md", "sub/go.sum"})
	want := []ownedTarget{
		{path: "CHANGELOG.md", file: prof.OwnedFiles[0], entries: []string{"", "#### Added", "- A", ""}},
		{path: "sub/go.sum", file: prof.OwnedFiles[1]},
	}
	if !reflect.DeepEqual(targets, want) {
		t.Errorf("targets %+v, want %+v", targets, want)
	}
	if !reflect.DeepEqual(notOwned, []string{"README"}) {
		t.Errorf("not owned %v", notOwned)
	}
	if targets, notOwned := ownedTargets(prof, "## Owned files\nnone\n", nil); targets != nil || notOwned != nil {
		t.Errorf("report with no entries: %+v, %v", targets, notOwned)
	}
}
