package engine_test

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"time"

	"github.com/gxmas/conflux/internal/agent/fake"
	"github.com/gxmas/conflux/internal/config"
	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/engine"
	"github.com/gxmas/conflux/internal/eventlog"
	"github.com/gxmas/conflux/internal/gitx"
	"github.com/gxmas/conflux/internal/rpc"
)

const itemReport = `# Report

## Built
x

## Decisions
none

## Deviations
none

## Left out
none

## Overlap
none

## Risks
none

## For review
none

## Owned files
none

## Tests
none
`

// Test timing: how long to wait for the engine, how often to look, and a
// session long enough to still be running when the test checks.
const (
	waitTimeout  = 30 * time.Second
	pollInterval = 20 * time.Millisecond
	longSleep    = 10 * time.Second
)

const profileYAML = "version: 1\ntest:\n  full: \"true\"\n"

// isolateGit keeps the user's git config out of the test and gives the
// engine's merge commits an identity.
func isolateGit(t *testing.T) {
	t.Helper()
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	for _, k := range []string{"GIT_AUTHOR", "GIT_COMMITTER"} {
		t.Setenv(k+"_NAME", "t")
		t.Setenv(k+"_EMAIL", "t@example.invalid")
	}
}

func gitT(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir, "-c", "user.name=t", "-c", "user.email=t@example.invalid"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

// newRepo makes a git repo on branch main with one commit; withProfile
// adds a .conflux.yaml to it.
func newRepo(t *testing.T, withProfile bool) string {
	t.Helper()
	dir := t.TempDir()
	gitT(t, dir, "init", "-q", "-b", "main")
	files := map[string]string{"README": "base\n"}
	if withProfile {
		files[".conflux.yaml"] = profileYAML
	}
	for name, content := range files {
		if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	gitT(t, dir, "add", "-A")
	gitT(t, dir, "commit", "-q", "-m", "base")
	return dir
}

// newUnit writes a unit folder: repos maps a repo name to its path, items
// maps an item ID to its repo. The verifier is off (verifierOff);
// enableVerifier turns it on.
func newUnit(t *testing.T, name string, repos map[string]string, items map[string]string) string {
	t.Helper()
	dir := filepath.Join(t.TempDir(), name)
	if err := os.MkdirAll(filepath.Join(dir, "items"), 0o755); err != nil {
		t.Fatal(err)
	}
	var b strings.Builder
	b.WriteString("---\nstatus: ready\n" + verifierOff + "repos:\n")
	for r, p := range repos {
		b.WriteString("  " + r + ": { path: " + p + ", base: main }\n")
	}
	b.WriteString("---\nThe goal.\n")
	if err := os.WriteFile(filepath.Join(dir, "UNIT.md"), []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	for id, repo := range items {
		doc := "---\nrepo: " + repo + "\ntitle: Item " + id + "\n---\nDo " + id + ".\n\n## Acceptance\n\n- done\n"
		if err := os.WriteFile(filepath.Join(dir, "items", id+".md"), []byte(doc), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// verifierOff is the settings block of UNIT.md that turns the verifier
// off, so fake scripts need no verifier script.
const verifierOff = "settings:\n  verifier: false\n"

// enableVerifier turns the verifier on in the unit folder's UNIT.md.
func enableVerifier(t *testing.T, unit string) {
	t.Helper()
	path := filepath.Join(unit, "UNIT.md")
	doc, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	out := strings.Replace(string(doc), "  verifier: false\n", "", 1)
	if err := os.WriteFile(path, []byte(out), 0o644); err != nil {
		t.Fatal(err)
	}
}

func listTree(t *testing.T, dir string) []string {
	t.Helper()
	var out []string
	filepath.Walk(dir, func(p string, fi os.FileInfo, err error) error {
		if err == nil {
			out = append(out, p+" "+fi.ModTime().String())
		}
		return nil
	})
	return out
}

func doneScript(file string) []fake.Action {
	return []fake.Action{
		{Write: map[string]string{file: file + "\n", "report.md": itemReport}, Commit: "Add " + file},
		{Agent: []string{"done", "--report", "report.md"}},
	}
}

func startEngine(t *testing.T, home string, scripts map[string][]fake.Action) *engine.Engine {
	t.Helper()
	var logs bytes.Buffer
	e := engine.New(home, &logs)
	e.SetConfig(&config.Config{Agent: fake.Name})
	e.RegisterAdapter(fake.Name, fake.New(scripts))
	stop := serve(t, e)
	t.Cleanup(func() {
		stop()
		if t.Failed() {
			t.Logf("engine log:\n%s", logs.String())
		}
	})
	return e
}

func callStart(t *testing.T, home, folder string) (string, error) {
	t.Helper()
	c, err := rpc.Dial(home, false)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()
	var out engine.StartData
	err = c.Call(rpc.CmdStart, engine.StartArgs{Folder: folder}, &out)
	return out.RunID, err
}

// waitStates polls the run's status until every item is in want.
func waitStates(t *testing.T, home, runID string, want map[string]string) {
	t.Helper()
	deadline := time.Now().Add(waitTimeout)
	var got map[string]string
	for time.Now().Before(deadline) {
		st, err := engine.ReadStatus(home, runID)
		if err == nil && len(st.Runs) == 1 {
			got = map[string]string{}
			for _, it := range st.Runs[0].Items {
				got[it.ID] = it.State
			}
			if reflect.DeepEqual(got, want) {
				return
			}
		}
		time.Sleep(pollInterval)
	}
	t.Fatalf("item states %v, want %v", got, want)
}

func TestStartRunsItemsToMerged(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	repo := newRepo(t, true)
	unit := newUnit(t, "demo", map[string]string{"app": repo}, map[string]string{"a": "app", "b": "app"})
	before := listTree(t, unit)

	startEngine(t, home, map[string][]fake.Action{
		"a/1": doneScript("a.txt"),
		"b/1": doneScript("b.txt"),
	})
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	if !regexp.MustCompile(`^demo-\d{8}-[0-9a-f]{4}$`).MatchString(runID) {
		t.Fatalf("run ID %q", runID)
	}
	events := waitEvent(t, home, runID, core.EvUnitComplete)

	base := gitT(t, repo, "rev-parse", "main")
	if n := gitT(t, repo, "rev-list", "--count", "--first-parent", base+"..conflux/demo"); n != "2" {
		t.Errorf("unit branch conflux/demo has %s first-parent commits over main, want 2", n)
	}
	worktrees := map[string]string{}
	for _, ev := range events {
		if ev.Type == core.EvItemStarted {
			var d core.ItemStartedData
			if err := json.Unmarshal(ev.Data, &d); err != nil {
				t.Fatal(err)
			}
			worktrees[ev.Item] = d.Worktree
		}
	}
	for _, id := range []string{"a", "b"} {
		branch := engine.ItemBranch(runID, id)
		want := filepath.Join(home, "worktrees", runID, "app", id)
		if worktrees[id] != want {
			t.Errorf("worktree of %s at %q, want %q", branch, worktrees[id], want)
		}
		if _, err := os.Stat(worktrees[id]); !os.IsNotExist(err) {
			t.Errorf("worktree of merged item %s still there (%v)", id, err)
		}
		gitT(t, repo, "cat-file", "-e", "conflux/demo:"+id+".txt")
		if _, err := os.Stat(filepath.Join(engine.AttemptDir(home, runID, id, 1), "outcome.json")); err != nil {
			t.Errorf("item %s outcome: %v", id, err)
		}
		if n := gitT(t, repo, "rev-list", "--count", base+".."+branch); n != "1" {
			t.Errorf("branch %s has %s commits, want 1", branch, n)
		}
	}

	if len(events) == 0 || events[0].Type != core.EvRunStarted {
		t.Fatalf("first event is not run.started: %v", events)
	}
	perItem := map[string][]string{}
	for _, ev := range events[1:] {
		perItem[ev.Item] = append(perItem[ev.Item], ev.Type)
	}
	// The profile's full suite runs when the item is verified, then as the
	// merge test.
	want := []string{core.EvItemStarted, core.EvItemFinished, core.EvCheckStarted, core.EvCheckPassed, core.EvItemQueued,
		core.EvCheckStarted, core.EvCheckPassed, core.EvItemMerged}
	for _, id := range []string{"a", "b"} {
		if !reflect.DeepEqual(perItem[id], want) {
			t.Errorf("events of %s: %v, want %v", id, perItem[id], want)
		}
	}
	wantRun := []string{core.EvBatchStarted, core.EvMergeCandidate, core.EvBatchStarted, core.EvMergeCandidate,
		core.EvFinalCheckStarted, core.EvFinalCheckPassed, core.EvUnitComplete}
	if !reflect.DeepEqual(perItem[""], wantRun) {
		t.Errorf("run events %v, want %v", perItem[""], wantRun)
	}
	if _, err := os.Stat(filepath.Join(engine.RunDir(home, runID), engine.UnitFile)); err != nil {
		t.Error(err)
	}
	if after := listTree(t, unit); !reflect.DeepEqual(before, after) {
		t.Errorf("unit folder changed:\nbefore %v\nafter  %v", before, after)
	}
}

func TestStartNoOutcomeFails(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	repo := newRepo(t, true)
	unit := newUnit(t, "demo", map[string]string{"app": repo}, map[string]string{"a": "app"})
	startEngine(t, home, map[string][]fake.Action{
		"a/1": {{Write: map[string]string{"x": "x"}}}, // exits 0 without done
	})
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	// The first item.failed is attempt 1's; attempt 2 has no script.
	for _, ev := range waitEvent(t, home, runID, core.EvItemFailed) {
		if ev.Type == core.EvItemFailed {
			if !strings.Contains(string(ev.Data), "no outcome") {
				t.Fatalf("item.failed data %s", ev.Data)
			}
			return
		}
	}
}

func TestStartRefusesMissingProfile(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	good := newRepo(t, true)
	bare := newRepo(t, false)
	unit := newUnit(t, "demo", map[string]string{"app": good, "site": bare},
		map[string]string{"a": "app", "b": "site"})
	// A graph problem too, so the message must list both.
	if err := os.WriteFile(filepath.Join(unit, "items", "c.md"), []byte("---\nrepo: app\n---\nNo acceptance.\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	startEngine(t, home, nil)

	_, err := callStart(t, home, unit)
	if err == nil {
		t.Fatal("start accepted a repo without a profile")
	}
	msg := err.Error()
	for _, want := range []string{`repos.site`, `repo "site"`, "no repo profile", "item c: spec"} {
		if !strings.Contains(msg, want) {
			t.Errorf("message lacks %q:\n%s", want, msg)
		}
	}
	if strings.Contains(msg, "repos.app") {
		t.Errorf("message names the repo with a profile:\n%s", msg)
	}
	if ids, _ := engine.ListRuns(home); len(ids) != 0 {
		t.Errorf("runs created: %v", ids)
	}
	if ok, _ := (gitx.Repo{Dir: good}).BranchExists("conflux/demo"); ok {
		t.Error("unit branch created for a refused unit")
	}
}

func TestStartRefusesDraftAndSecondRun(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	repo := newRepo(t, true)
	unit := newUnit(t, "demo", map[string]string{"app": repo}, map[string]string{"a": "app"})
	startEngine(t, home, map[string][]fake.Action{
		"a/1": {{Sleep: longSleep}},
	})
	if _, err := callStart(t, home, unit); err != nil {
		t.Fatal(err)
	}
	if _, err := callStart(t, home, unit); err == nil || !strings.Contains(err.Error(), "already has an active run") {
		t.Fatalf("second start: %v", err)
	}

	draft := newUnit(t, "draft", map[string]string{"app": repo}, map[string]string{"a": "app"})
	data, _ := os.ReadFile(filepath.Join(draft, "UNIT.md"))
	os.WriteFile(filepath.Join(draft, "UNIT.md"), bytes.Replace(data, []byte("status: ready"), []byte("status: draft"), 1), 0o644)
	if _, err := callStart(t, home, draft); err == nil || !strings.Contains(err.Error(), "draft") {
		t.Fatalf("draft start: %v", err)
	}
}

func TestRecordEvent(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	repo := newRepo(t, true)
	unit := newUnit(t, "demo", map[string]string{"app": repo}, map[string]string{"a": "app"})
	e := startEngine(t, home, map[string][]fake.Action{"a/1": {{Sleep: longSleep}}})
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.RecordEvent("nope", core.EvUnitPaused, "", core.UnitPausedData{}); !errors.Is(err, engine.ErrRunNotActive) {
		t.Fatalf("unknown run: %v", err)
	}
	if err := e.RecordEvent(runID, core.EvUnitPaused, "", core.UnitPausedData{}); err != nil {
		t.Fatal(err)
	}
	events, err := eventlog.ReadAll(filepath.Join(engine.RunDir(home, runID), core.EventsFile))
	if err != nil {
		t.Fatal(err)
	}
	if last := events[len(events)-1]; last.Type != core.EvUnitPaused {
		t.Fatalf("last event %s", last.Type)
	}
}

// TestStartWatchesUnitFolder: a run started by this process watches its
// unit folder, and source.changed goes through the run's open log, so the
// log stays readable and later events still append after it.
func TestStartWatchesUnitFolder(t *testing.T) {
	isolateGit(t)
	home := shortHome(t)
	repo := newRepo(t, true)
	unit := newUnit(t, "demo", map[string]string{"app": repo}, map[string]string{"a": "app"})
	e := startEngine(t, home, map[string][]fake.Action{"a/1": {{Sleep: longSleep}}})
	runID, err := callStart(t, home, unit)
	if err != nil {
		t.Fatal(err)
	}
	itemFile := filepath.Join(unit, "items", "a.md")
	doc, err := os.ReadFile(itemFile)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(itemFile, append(doc, "Edited.\n"...), 0o644); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(engine.RunDir(home, runID), core.EventsFile)
	deadline := time.Now().Add(waitTimeout)
	for {
		st, err := engine.ReadStatus(home, runID)
		if err == nil && len(st.Runs) == 1 && reflect.DeepEqual(st.Runs[0].SourceChanged, []string{"a"}) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("no source.changed [a] (status %+v, err %v)", st, err)
		}
		time.Sleep(pollInterval)
	}
	if err := e.RecordEvent(runID, core.EvUnitPaused, "", core.UnitPausedData{}); err != nil {
		t.Fatal(err)
	}
	events, err := eventlog.ReadAll(logPath)
	if err != nil {
		t.Fatal(err)
	}
	if last := events[len(events)-1]; last.Type != core.EvUnitPaused {
		t.Fatalf("last event %s", last.Type)
	}
}
