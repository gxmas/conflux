package engine_test

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gxmas/conflux/internal/agent/fake"
	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/engine"
)

// shoutLib is lib.go with the Shout function app's item uses.
const shoutLib = `// Package lib is the library the app fixture builds against.
package lib

// Greeting returns the greeting the app prints.
func Greeting() string { return "hello" }

// Shout returns the greeting, loud.
func Shout() string { return "HELLO" }
`

// shoutApp is app's main.go calling lib.Shout, which only lib's item adds.
const shoutApp = `package main

import (
	"fmt"

	"example.com/lib"
)

func main() { fmt.Println(lib.Shout()) }
`

// fixtureRepo copies the fixture repo testdata/repos/<name> into a new git
// repo on branch main with one commit, and returns its path.
func fixtureRepo(t *testing.T, name string) string {
	t.Helper()
	src := filepath.Join("..", "..", "testdata", "repos", name)
	dir := filepath.Join(t.TempDir(), name)
	if err := os.CopyFS(dir, os.DirFS(src)); err != nil {
		t.Fatal(err)
	}
	gitT(t, dir, "init", "-q", "-b", "main")
	gitT(t, dir, "add", "-A")
	gitT(t, dir, "commit", "-q", "-m", "base")
	return dir
}

// goFixtures makes the lib and app fixture repos and a unit with item l
// in lib, which adds lib.Shout, and item a in app, which depends on l and
// calls lib.Shout. The go commands run offline, in workspace mode when a
// go.work is found.
func goFixtures(t *testing.T) (lib, app, unit string, scripts map[string][]fake.Action) {
	t.Helper()
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("no go command")
	}
	isolateGit(t)
	t.Setenv("GOPROXY", "off")
	t.Setenv("GOFLAGS", "")
	t.Setenv("GOWORK", "")
	t.Setenv("GOTOOLCHAIN", "local")
	lib, app = fixtureRepo(t, "lib"), fixtureRepo(t, "app")
	unit = newUnit(t, "multi", map[string]string{"lib": lib, "app": app}, map[string]string{"l": "lib", "a": "app"})
	setDeps(t, unit, "a", "l")
	scripts = map[string][]fake.Action{
		"l/1": {
			{Write: map[string]string{"lib.go": shoutLib, "report.md": itemReport}, Commit: "Add Shout"},
			{Agent: []string{"done", "--report", "report.md"}},
		},
		"a/1": {
			{Write: map[string]string{"main.go": shoutApp, "report.md": itemReport}, Commit: "Shout"},
			{Agent: []string{"done", "--report", "report.md"}},
		},
	}
	return lib, app, unit, scripts
}

// startedOf returns the data of item's first item.started.
func startedOf(t *testing.T, home, runID, item string) core.ItemStartedData {
	t.Helper()
	events := readEvents(t, home, runID)
	for _, ev := range events {
		if ev.Type != core.EvItemStarted || ev.Item != item {
			continue
		}
		var d core.ItemStartedData
		if err := json.Unmarshal(ev.Data, &d); err != nil {
			t.Fatal(err)
		}
		return d
	}
	t.Fatalf("no item.started for %s:\n%v", item, eventTypes(events))
	return core.ItemStartedData{}
}

// TestSeveralReposBuildAgainstSnapshot: app's item starts once lib's item
// is merged, with a snapshot of lib at its unit branch tip recorded in
// item.started and named in its prompt; app's consumes writes go.work, so
// the item's checks, its merge and the final check build app against lib's
// change; the snapshots are removed when the run completes.
func TestSeveralReposBuildAgainstSnapshot(t *testing.T) {
	lib, _, unit, scripts := goFixtures(t)
	home := shortHome(t)
	startEngine(t, home, scripts)
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	events := waitEvent(t, home, runID, core.EvUnitComplete)
	if n := countEvents(events, core.EvItemFailed, ""); n != 0 {
		t.Fatalf("%d item.failed, want none:\n%v", n, eventTypes(events))
	}
	if countEvents(events, core.EvFinalCheckPassed, "") != 1 {
		t.Fatalf("no final_check.passed:\n%v", eventTypes(events))
	}

	libTip := gitT(t, lib, "rev-parse", "refs/heads/conflux/multi")
	started := startedOf(t, home, runID, "a")
	if len(started.Snapshots) != 1 {
		t.Fatalf("a's snapshots = %+v, want one of lib", started.Snapshots)
	}
	snap := started.Snapshots[0]
	if snap.Repo != "lib" || snap.Commit != libTip || filepath.Base(snap.Path) != engine.SnapshotPrefix+libTip[:12] {
		t.Errorf("a's snapshot = %+v, want lib at %s", snap, libTip)
	}
	if l := startedOf(t, home, runID, "l"); len(l.Snapshots) != 0 {
		t.Errorf("l's snapshots = %+v, want none", l.Snapshots)
	}
	if prompt := readFile(t, started.Prompt); !strings.Contains(prompt, snap.Path) {
		t.Errorf("a's prompt doesn't name the snapshot %s", snap.Path)
	}

	// The final check applied consumes in app's integrator worktree with
	// lib's final unit branch tip.
	integ := filepath.Join(home, engine.WorktreesDir, runID, "app", engine.IntegratorDir)
	if work := readFile(t, filepath.Join(integ, "go.work")); !strings.Contains(work, engine.SnapshotPrefix+libTip[:12]) {
		t.Errorf("app's integrator go.work = %q, want lib's snapshot at %s", work, libTip)
	}
	waitGone(t, snap.Path)
	if _, err := os.Stat(integ); err != nil {
		t.Errorf("integrator worktree removed with the snapshots: %v", err)
	}
}

// TestConsumesEditingTrackedFileRefused: a consumes command that edits
// go.mod is refused before the agent starts, with item.failed reason
// consumes, and the agent never runs.
func TestConsumesEditingTrackedFileRefused(t *testing.T) {
	_, app, unit, scripts := goFixtures(t)
	setProfile(t, app, "version: 1\nbuild: \"go build ./...\"\ntest:\n  full: \"go test ./...\"\nconsumes:\n  lib: \"echo 'replace example.com/lib => {snapshot}' >> go.mod\"\n")
	home := shortHome(t)
	startEngine(t, home, scripts)
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	events := waitEvent(t, home, runID, core.EvItemFailed)
	failed, _ := failedEvent(t, events, "a")
	if !strings.HasPrefix(failed.Reason, engine.ConsumesReason+": ") || !strings.Contains(failed.Reason, "tracked files") {
		t.Errorf("reason = %q, want a consumes refusal", failed.Reason)
	}
	if !strings.HasPrefix(failed.Output, filepath.Join(engine.AttemptDir(home, runID, "a", 1), engine.ConsumesDir)) {
		t.Errorf("output = %q, want a log in the attempt's consumes folder", failed.Output)
	}
	started := startedOf(t, home, runID, "a")
	if len(started.Snapshots) != 1 || started.Snapshots[0].Repo != "lib" {
		t.Errorf("a's snapshots = %+v, want lib's", started.Snapshots)
	}
	if _, err := os.Stat(filepath.Join(engine.AttemptDir(home, runID, "a", 1), engine.TranscriptFile)); !os.IsNotExist(err) {
		t.Errorf("a's agent ran: %v", err)
	}
}
