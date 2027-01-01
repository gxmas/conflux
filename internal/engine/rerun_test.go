package engine_test

import (
	"maps"
	"slices"
	"testing"

	"github.com/gxmas/conflux/internal/agent/fake"
	"github.com/gxmas/conflux/internal/core"
)

// rerunMergeTest fails, naming TestA, until tests/a_test.txt holds ok.
const rerunMergeTest = "grep -q ok tests/a_test.txt || { echo '--- FAIL: TestA'; exit 1; }"

// rerunProfile's merge test is rerunMergeTest; its scoped tests echo
// their targets. regex is its
// failed_tests_regex line, or "" for none.
func rerunProfile(regex string) string {
	return `version: 1
test:
  full: "true"
  scoped: "echo {targets}"
  scope:
    - paths: ["tests/**"]
      targets: ["suite"]
merge_test: "` + rerunMergeTest + `"
` + regex
}

// writeFiles is an attempt that commits files and finishes.
func writeFiles(files map[string]string) []fake.Action {
	files = maps.Clone(files)
	files["report.md"] = itemReport
	return []fake.Action{
		{Write: files, Commit: "Write files"},
		{Agent: []string{"done", "--report", "report.md"}},
	}
}

// mergeTestStarts returns the check.started data of each merge test.
func mergeTestStarts(t *testing.T, home, runID string) []core.CheckStartedData {
	t.Helper()
	events := waitEvent(t, home, runID, core.EvUnitComplete)
	var out []core.CheckStartedData
	for _, d := range payloads[core.CheckStartedData](t, events, core.EvCheckStarted) {
		if d.Kind == core.CheckMergeTest {
			out = append(out, d)
		}
	}
	return out
}

// TestRerunRule: item a's first merge test fails on TestA; its second
// attempt fixes it. The second merge test reruns TestA plus the scoped
// tests only when the fix changes only test files and the profile can
// name the failed tests.
func TestRerunRule(t *testing.T) {
	const regex = "failed_tests_regex: '--- FAIL: (\\w+)'\n"
	first := map[string]string{"src.txt": "v1\n", "tests/a_test.txt": "bad\n"}
	cases := []struct {
		name    string
		regex   string
		fix     map[string]string
		rerun   string
		command string
	}{
		{"test-only fix", regex, map[string]string{"tests/a_test.txt": "ok\n"}, core.RerunFailedScoped, "echo TestA suite"},
		{"source fix", regex, map[string]string{"src.txt": "v2\n", "tests/a_test.txt": "ok\n"}, core.RerunFull, rerunMergeTest},
		{"no regex", "", map[string]string{"tests/a_test.txt": "ok\n"}, core.RerunFull, rerunMergeTest},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			isolateGit(t)
			home := shortHome(t)
			repo := newRepo(t, true)
			setProfile(t, repo, rerunProfile(c.regex))
			unit := newUnit(t, "demo", map[string]string{"app": repo}, map[string]string{"a": "app"})
			startEngine(t, home, map[string][]fake.Action{
				"a/1": writeFiles(first),
				"a/2": writeFiles(c.fix),
			})
			runID, err := callStart(t, home, unit)
			if err != nil {
				t.Fatal(err)
			}
			got := mergeTestStarts(t, home, runID)
			want := []core.CheckStartedData{
				{Kind: core.CheckMergeTest, Command: rerunMergeTest},
				{Kind: core.CheckMergeTest, Command: c.command, Rerun: c.rerun},
			}
			if !slices.Equal(got, want) {
				t.Errorf("merge tests %+v, want %+v", got, want)
			}
		})
	}
}
