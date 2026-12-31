package prompt

import (
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/gxmas/conflux/internal/agentcli"
	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/model"
	"github.com/gxmas/conflux/internal/profile"
)

var update = flag.Bool("update", false, "rewrite the golden files under testdata")

// golden compares system and prompt with testdata/<name>.golden, or
// rewrites the file with -update.
func golden(t *testing.T, name, system, prompt string) {
	t.Helper()
	got := "<!-- system -->\n" + system + "<!-- prompt -->\n" + prompt
	path := filepath.Join("testdata", name+".golden")
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v (run go test ./internal/prompt -update to create it)", err)
	}
	if got != string(want) {
		t.Errorf("%s differs from the golden file; run go test ./internal/prompt -update and review the diff.\n--- got ---\n%s", path, got)
	}
}

const reportA = `## Built

- internal/store with Open and Get.

## Decisions

- SECRET-A-DECISION: chose bbolt-free storage.

## Deviations

None.

## Left out

None.

## Overlap

None.

## Risks

None.

## For review

None.

## Owned files

None.

## Tests

` + "```" + `
## Built
not a heading: inside a fence
` + "```" + `
`

const reportB = `## Built

- internal/cache on top of internal/store.

## Decisions

- Cache size fixed at 128 entries: the spec gives no number.

## Deviations

None.

## Left out

None.

## Overlap

- D: both register a flag in cmd/main.go.

## Risks

None.

## For review

None.

## Owned files

### CHANGELOG.md

- Add a read cache.

## Tests

` + "`conflux-run -- go test ./internal/cache`" + `: pass.
`

func testProfile() *profile.Profile {
	p := &profile.Profile{
		Version:     1,
		Build:       "go build ./...",
		MergeTest:   profile.MergeTestFull,
		Conventions: "# Errors\n\nWrap errors with `fmt.Errorf(\"...: %w\", err)`.",
		OwnedFiles: []profile.OwnedFile{
			{Path: "CHANGELOG.md", Handler: profile.HandlerChangelog, Heading: "Unreleased"},
			{Path: "go.sum", Handler: profile.HandlerRegenerate, Command: "go mod tidy"},
		},
	}
	p.Test.Full = "go test ./..."
	p.Test.Scoped = "go test {targets}"
	p.Test.Scope = []profile.Scope{
		{Paths: []string{"internal/store/**"}, Targets: []string{"./internal/store/..."}},
		{Paths: []string{"internal/cache/**", "internal/api/**"}, Targets: []string{"./internal/cache/...", "./internal/api/..."}},
	}
	return p
}

// depsRun is a one-repo unit where C depends on B (merged) and X (done
// outside the unit), B depends on A (merged), D is merged but unrelated, E
// runs now, and F waits for C.
func depsRun() *core.RunState {
	items := map[string]*model.Item{
		"A": {ID: "A", Repo: "app", Title: "Storage layer", Spec: "## Goal\n\nAdd a store.\n\n## Acceptance\n\n- Get returns what Put stored."},
		"B": {ID: "B", Repo: "app", Title: "Read cache", DependsOn: []string{"A"}, Spec: "## Acceptance\n\n- Cache hits skip the store."},
		"X": {ID: "X", Repo: "app", Title: "Config loader", Done: true, Spec: "## Goal\n\nLoad config.toml.\n\n## Acceptance\n\n- Missing file gives defaults."},
		"C": {
			ID: "C", Repo: "app", Title: "HTTP API", DependsOn: []string{"X", "B"},
			Touches: []string{"internal/api/**", "cmd/main.go"},
			Checks:  []string{"go test ./internal/api/..."},
			Spec:    "# HTTP API\n\n## Goal\n\nServe cached reads over HTTP.\n\n## Acceptance\n\n- GET /items/{id} returns the item.\n- A miss returns 404.",
		},
		"D": {ID: "D", Repo: "app", Title: "Verbose flag", Spec: "## Acceptance\n\n- -v prints more."},
		"E": {ID: "E", Repo: "app", Title: "Metrics", Touches: []string{"internal/metrics/**", "cmd/main.go"}, Spec: "## Acceptance\n\n- /metrics exists."},
		"F": {ID: "F", Repo: "app", Title: "API docs", DependsOn: []string{"C"}, Spec: "## Acceptance\n\n- Docs list every route."},
	}
	u := &model.Unit{
		Name: "demo",
		Goal: "Serve the catalog over HTTP with a read cache.",
		Repos: map[string]model.RepoRef{
			"app": {Name: "app", Path: "~/src/app", Base: "main"},
		},
		Items: items,
	}
	run := core.NewRun("demo-20261231-abcd", u)
	run.Items["A"].State = core.ItemMerged
	run.Items["B"].State = core.ItemMerged
	run.Items["D"].State = core.ItemMerged
	run.Items["E"].State = core.ItemRunning
	run.Items["C"].State = core.ItemRunning
	run.Items["C"].Attempt = 1
	run.Items["C"].Branch = "conflux/demo/C"
	return run
}

func depsInput() ItemInput {
	return ItemInput{
		Run:           depsRun(),
		Item:          "C",
		Reports:       map[string]string{"A": reportA, "B": reportB, "D": "## Built\n\n- -v flag."},
		Profile:       testProfile(),
		Attempt:       1,
		MaxAttempts:   3,
		TimeLimit:     45 * time.Minute,
		BudgetLeftUSD: 12.5,
	}
}

func TestItemPromptDependencies(t *testing.T) {
	system, prompt := ItemPrompt(depsInput())
	golden(t, "item-deps", system, prompt)

	// Direct dependency B: full report. Indirect A: only its Built section.
	for _, want := range []string{"Cache size fixed at 128 entries", "internal/store with Open and Get", "Done outside the unit. Its spec:", "Missing file gives defaults"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt lacks %q", want)
		}
	}
	for _, unwanted := range []string{"SECRET-A-DECISION", "not a heading: inside a fence", "## Previous attempt"} {
		if strings.Contains(prompt, unwanted) {
			t.Errorf("prompt contains %q", unwanted)
		}
	}
	// D is merged and unrelated; E runs now and shows its touches.
	if !strings.Contains(prompt, "## Already on the unit branch\n\nMerged items your item doesn't depend on.") || !strings.Contains(prompt, "- D: Verbose flag\n") {
		t.Error("D is not listed as already on the unit branch")
	}
	if !strings.Contains(prompt, "- E: Metrics (app, running); touches `internal/metrics/**`, `cmd/main.go`") {
		t.Error("E does not show its touches")
	}
	if strings.Contains(prompt, "## Other repos") {
		t.Error("one-repo item has an Other repos section")
	}
}

func TestItemPromptRetry(t *testing.T) {
	in := depsInput()
	in.Attempt = 2
	in.PreviousFailure = "## Verifier findings\n\n- Not met: a miss returns 404; the handler returns 500."
	in.PreviousReport = reportB
	system, prompt := ItemPrompt(in)
	golden(t, "item-retry", system, prompt)
	for _, want := range []string{"- Attempt 2 of 3", "## Previous attempt", "#### Verifier findings", "the handler returns 500"} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt lacks %q", want)
		}
	}
}

func TestItemPromptCrossRepo(t *testing.T) {
	u := &model.Unit{
		Name: "pantry",
		Goal: "Let the app list packages from the library.",
		Repos: map[string]model.RepoRef{
			"lib": {Name: "lib", Path: "~/src/lib", Base: "main"},
			"app": {Name: "app", Path: "~/src/app", Base: "main"},
		},
		Items: map[string]*model.Item{
			"lib-1": {ID: "lib-1", Repo: "lib", Title: "List API", Spec: "## Acceptance\n\n- List() returns packages."},
			"lib-2": {ID: "lib-2", Repo: "lib", Title: "Sorting", Spec: "## Acceptance\n\n- Sorted by name."},
			"app-1": {ID: "app-1", Repo: "app", Title: "list command", DependsOn: []string{"lib-1"}, Touches: []string{"cmd/list.go"}, Spec: "## Acceptance\n\n- `app list` prints every package."},
		},
	}
	run := core.NewRun("pantry-20261231-0001", u)
	run.Items["lib-1"].State = core.ItemMerged
	run.Items["lib-2"].State = core.ItemMerged
	run.Items["app-1"].State = core.ItemRunning
	run.Items["app-1"].Attempt = 1

	p := &profile.Profile{Version: 1, Build: "go build ./...", MergeTest: profile.MergeTestFull,
		Consumes: map[string]string{"lib": "go work init . {snapshot}"}}
	p.Test.Full = "go test ./..."

	in := ItemInput{
		Run:     run,
		Item:    "app-1",
		Reports: map[string]string{"lib-1": "## Built\n\n- lib.List.\n\n## Decisions\n\nNone."},
		Profile: p,
		Snapshots: map[string]Snapshot{
			"lib": {Repo: "lib", Path: "/tmp/conflux/worktrees/pantry-20261231-0001/lib/_snap-1a2b3c4", Commit: "1a2b3c4d5e6f"},
		},
		Attempt:     1,
		MaxAttempts: 3,
	}
	system, prompt := ItemPrompt(in)
	golden(t, "item-cross-repo", system, prompt)
	for _, want := range []string{
		"## Other repos",
		"- Your dependencies there: lib-1",
		"- Commit: 1a2b3c4d5e6f",
		"`go work init . /tmp/conflux/worktrees/pantry-20261231-0001/lib/_snap-1a2b3c4`",
		"- Branch: conflux/pantry/app-1",
		"No item you don't depend on has been merged yet.", // lib-2 is merged in another repo
	} {
		if !strings.Contains(prompt, want) {
			t.Errorf("prompt lacks %q", want)
		}
	}
}

func TestVerifierPrompt(t *testing.T) {
	spec := "## Goal\n\nServe reads.\n\n## Acceptance\n\n- A miss returns 404."
	diff := "diff --git a/README.md b/README.md\n--- a/README.md\n+++ b/README.md\n@@ -1 +1,4 @@\n+```\n+go run ./cmd\n+```\n"
	checks := "- `go test ./internal/api/...`: passed (log: checks/1.log)"
	system, prompt := VerifierPrompt(spec, diff, reportB, checks)
	golden(t, "verifier", system, prompt)
	if !strings.Contains(prompt, "````diff\n") {
		t.Error("the diff fence is not longer than the backticks inside the diff")
	}
	if strings.Contains(strings.ToLower(prompt), "transcript") {
		t.Error("the verifier prompt mentions a transcript")
	}
}

func integratorSides() []Side {
	return []Side{
		{Item: "C", Title: "HTTP API", Role: RoleBeingMerged, Spec: "## Acceptance\n\n- GET /items/{id} returns the item.", Report: reportB},
		{Item: "E", Title: "Metrics", Role: RoleMergedSince, Spec: "## Acceptance\n\n- /metrics exists.", Report: "## Built\n\n- /metrics handler registered in cmd/main.go."},
	}
}

func TestIntegratorPromptConflict(t *testing.T) {
	hunks := "cmd/main.go\n<<<<<<< unit\n\tmux.Handle(\"/metrics\", metrics.Handler())\n=======\n\tmux.Handle(\"/items/\", api.Handler(c))\n>>>>>>> conflux/demo/C\n"
	system, prompt := IntegratorPrompt(KindConflict, hunks, integratorSides(), "Serve the catalog over HTTP with a read cache.")
	golden(t, "integrator-conflict", system, prompt)
	if !strings.Contains(system, "--kind mechanical|compatible|intent") {
		t.Error("conflict instructions lack the resolve kinds")
	}
}

func TestIntegratorPromptOverlap(t *testing.T) {
	diff := "diff --git a/cmd/main.go b/cmd/main.go\n@@ -10 +10,2 @@\n+\tflag.BoolVar(&verbose, \"verbose\", false, \"more output\")\n"
	sides := []Side{
		integratorSides()[0],
		{Item: "D", Title: "Verbose flag", Role: RoleAlreadyMerged, Spec: "## Acceptance\n\n- -v prints more.", Report: "## Built\n\n- -v flag."},
	}
	system, prompt := IntegratorPrompt(KindOverlap, diff, sides, "Serve the catalog over HTTP with a read cache.")
	golden(t, "integrator-overlap", system, prompt)
	if !strings.Contains(system, "conflux-agent rework --notes") {
		t.Error("overlap instructions lack rework")
	}
}

func TestIntegratorPromptOwnedReview(t *testing.T) {
	material := "CHANGELOG.md:\n## Unreleased\n\n- Add a read cache.\n- Add a store (for now in memory only).\n\nPhrase hits:\ninternal/store/store.go:12: // for now, no persistence\n"
	sides := []Side{
		{Item: "A", Title: "Storage layer", Role: RoleAlreadyMerged, Report: reportA},
		{Item: "B", Title: "Read cache", Role: RoleAlreadyMerged, Report: reportB},
	}
	system, prompt := IntegratorPrompt(KindOwnedReview, material, sides, "")
	golden(t, "integrator-owned-review", system, prompt)
	if !strings.Contains(prompt, "The unit states no goal.") {
		t.Error("empty goal not stated")
	}
}

func TestIntegratorPromptUnknownKind(t *testing.T) {
	defer func() {
		if recover() == nil {
			t.Error("no panic on an unknown kind")
		}
	}()
	IntegratorPrompt("merge", "", nil, "")
}

func TestReportSectionsDescribed(t *testing.T) {
	system, _ := ItemPrompt(depsInput())
	for _, name := range agentcli.RequiredSections {
		if reportSections[name] == "" {
			t.Errorf("no description for required section %q", name)
		}
		if !strings.Contains(system, "`## "+name+"`") {
			t.Errorf("item instructions lack section %q", name)
		}
	}
}

func TestSection(t *testing.T) {
	body, ok := section(reportA, "built")
	if !ok || body != "- internal/store with Open and Get." {
		t.Errorf("section(Built) = %q, %v", body, ok)
	}
	if _, ok := section("## Decisions\n\nx\n", "Built"); ok {
		t.Error("found a missing section")
	}
	// A heading inside a fence doesn't start or end a section.
	text := "## Tests\n\n```\n## Built\n```\n\n## Built\n\nreal\n### Sub\n\nkept\n## Risks\n\nno"
	body, ok = section(text, "Built")
	if !ok || body != "real\n### Sub\n\nkept" {
		t.Errorf("section with fences = %q, %v", body, ok)
	}
}

func TestDemote(t *testing.T) {
	in := "# Top\n\n## Sub\n\n```\n# code\n```\n\n######## not a heading\n#hashtag"
	want := "### Top\n\n#### Sub\n\n```\n# code\n```\n\n######## not a heading\n#hashtag"
	if got := demote(in, 3); got != want {
		t.Errorf("demote = %q, want %q", got, want)
	}
	if got := demote("#### Deep", 3); got != "#### Deep" {
		t.Errorf("demote raised a heading: %q", got)
	}
	if got := demote("# A\n###### B", 3); got != "### A\n###### B" {
		t.Errorf("demote did not cap at level 6: %q", got)
	}
}

func TestFenced(t *testing.T) {
	if got := fenced("x", "diff"); got != "```diff\nx\n```" {
		t.Errorf("fenced = %q", got)
	}
	if got := fenced("a ````` b\n", ""); got != "``````\na ````` b\n``````" {
		t.Errorf("fenced = %q", got)
	}
}

func TestFormatDuration(t *testing.T) {
	for d, want := range map[time.Duration]string{
		45 * time.Minute:          "45m",
		90 * time.Minute:          "1h30m",
		90 * time.Second:          "1m30s",
		2 * time.Hour:             "2h",
		0:                         "0s",
		1500 * time.Millisecond:   "2s",
		time.Hour + 5*time.Second: "1h5s",
	} {
		if got := formatDuration(d); got != want {
			t.Errorf("formatDuration(%v) = %q, want %q", d, got, want)
		}
	}
}

func TestDependencies(t *testing.T) {
	u := depsRun().Unit
	u.Items["C"].DependsOn = append(u.Items["C"].DependsOn, "missing", "B")
	direct, indirect := dependencies(u, "C")
	if strings.Join(direct, ",") != "B,X" || strings.Join(indirect, ",") != "A" {
		t.Errorf("dependencies(C) = %v, %v", direct, indirect)
	}
	direct, indirect = dependencies(u, "F")
	if strings.Join(direct, ",") != "C" || strings.Join(indirect, ",") != "A,B,X" {
		t.Errorf("dependencies(F) = %v, %v", direct, indirect)
	}
}
