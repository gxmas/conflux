package engine

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"sort"
	"testing"
	"time"

	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/eventlog"
	"github.com/gxmas/conflux/internal/source/folder"
)

// testWait bounds how long a test waits for the watcher.
const testWait = 5 * time.Second

// watchedRuns returns the IDs of the runs whose unit folder is watched,
// sorted.
func (e *Engine) watchedRuns() []string {
	e.watch.mu.Lock()
	defer e.watch.mu.Unlock()
	ids := make([]string, 0, len(e.watch.watches))
	for id := range e.watch.watches {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

func writeFile(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// startWatchedRun writes a unit folder with items a and b, and a run of it
// whose run.started records their spec hashes. It returns the home and the
// unit folder.
func startWatchedRun(t *testing.T, runID string) (home, unitDir string) {
	t.Helper()
	home, err := os.MkdirTemp("", "cfx")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(home) })
	unitDir = t.TempDir()
	writeFile(t, filepath.Join(unitDir, folder.UnitFile), "---\nstatus: ready\nrepos:\n  r: { path: /tmp/r }\n---\nGoal.\n")
	writeFile(t, filepath.Join(unitDir, folder.ItemsDir, "a.md"), "---\nrepo: r\n---\n## Acceptance\nA works.\n")
	writeFile(t, filepath.Join(unitDir, folder.ItemsDir, "b.md"), "---\nrepo: r\n---\n## Acceptance\nB works.\n")

	u, err := folder.ParseUnit(unitDir)
	if err != nil {
		t.Fatal(err)
	}
	hashes, err := folder.New(nil).SpecHashes(context.Background(), unitDir)
	if err != nil {
		t.Fatal(err)
	}
	dir := RunDir(home, runID)
	if err := WriteUnit(dir, u); err != nil {
		t.Fatal(err)
	}
	l, err := eventlog.Open(filepath.Join(dir, core.EventsFile))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := l.Append(core.EvRunStarted, "", "", core.RunStartedData{Unit: u.Name, SpecHashes: hashes}); err != nil {
		t.Fatal(err)
	}
	l.Close()
	return home, unitDir
}

// sourceChanges returns the items of every source.changed in the run's log.
func sourceChanges(t *testing.T, home, runID string) [][]string {
	t.Helper()
	events, err := eventlog.ReadAll(filepath.Join(RunDir(home, runID), core.EventsFile))
	if err != nil {
		t.Fatal(err)
	}
	var out [][]string
	for _, e := range events {
		if e.Type == core.EvSourceChanged {
			var d core.SourceChangedData
			if err := json.Unmarshal(e.Data, &d); err != nil {
				t.Fatal(err)
			}
			out = append(out, d.Items)
		}
	}
	return out
}

func waitChanges(t *testing.T, home, runID string, n int) [][]string {
	t.Helper()
	deadline := time.Now().Add(testWait)
	for {
		got := sourceChanges(t, home, runID)
		if len(got) >= n {
			return got
		}
		if time.Now().After(deadline) {
			t.Fatalf("got %d source.changed events, want %d: %v", len(got), n, got)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

// TestEditDuringRunWritesSourceChanged: an engine restoring a run watches
// its unit folder; editing an item file writes source.changed with that
// item, status shows the warning, reverting writes an empty list, and an
// unchanged folder writes nothing.
func TestEditDuringRunWritesSourceChanged(t *testing.T) {
	const runID = "demo-1"
	home, unitDir := startWatchedRun(t, runID)
	e := New(home, nil)
	if err := e.Open(); err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if got := e.watchedRuns(); !reflect.DeepEqual(got, []string{runID}) {
		t.Fatalf("watched runs = %v", got)
	}
	time.Sleep(3 * watchDebounce)
	if got := sourceChanges(t, home, runID); len(got) != 0 {
		t.Fatalf("source.changed with no edit: %v", got)
	}

	aPath := filepath.Join(unitDir, folder.ItemsDir, "a.md")
	orig, _ := os.ReadFile(aPath)
	writeFile(t, aPath, "---\nrepo: r\n---\n## Acceptance\nA works, edited.\n")
	got := waitChanges(t, home, runID, 1)
	if !reflect.DeepEqual(got[0], []string{"a"}) {
		t.Fatalf("source.changed items = %v, want [a]", got[0])
	}
	rs := RunStatusOf(RunDir(home, runID))
	if !reflect.DeepEqual(rs.SourceChanged, []string{"a"}) {
		t.Errorf("status SourceChanged = %v, want [a]", rs.SourceChanged)
	}

	// A new item is reported too.
	writeFile(t, filepath.Join(unitDir, folder.ItemsDir, "c.md"), "---\nrepo: r\n---\n## Acceptance\nC.\n")
	got = waitChanges(t, home, runID, 2)
	if !reflect.DeepEqual(got[1], []string{"a", "c"}) {
		t.Fatalf("second source.changed items = %v, want [a c]", got[1])
	}

	// Back as it was: an empty list clears the warning.
	os.Remove(filepath.Join(unitDir, folder.ItemsDir, "c.md"))
	writeFile(t, aPath, string(orig))
	got = waitChanges(t, home, runID, 3)
	if len(got[len(got)-1]) != 0 {
		t.Fatalf("last source.changed items = %v, want none", got[len(got)-1])
	}
	if rs := RunStatusOf(RunDir(home, runID)); rs.SourceChanged != nil {
		t.Errorf("status SourceChanged after revert = %v", rs.SourceChanged)
	}

	e.Close()
	if got := e.watchedRuns(); len(got) != 0 {
		t.Errorf("watched runs after Close = %v", got)
	}
}

// TestEditWhileEngineDown: an edit made while no engine runs is reported
// when the engine restores the run, and not reported twice.
func TestEditWhileEngineDown(t *testing.T) {
	const runID = "demo-2"
	home, unitDir := startWatchedRun(t, runID)
	writeFile(t, filepath.Join(unitDir, folder.ItemsDir, "b.md"), "---\nrepo: r\n---\n## Acceptance\nB changed.\n")

	for range 2 {
		e := New(home, nil)
		if err := e.Open(); err != nil {
			t.Fatal(err)
		}
		waitChanges(t, home, runID, 1)
		time.Sleep(3 * watchDebounce)
		e.Close()
	}
	got := sourceChanges(t, home, runID)
	if !reflect.DeepEqual(got, [][]string{{"b"}}) {
		t.Fatalf("source.changed events = %v, want [[b]]", got)
	}
}

// TestAppendEventHook: with AppendEvent set, the watcher writes through it.
func TestAppendEventHook(t *testing.T) {
	const runID = "demo-3"
	home, unitDir := startWatchedRun(t, runID)
	writeFile(t, filepath.Join(unitDir, folder.ItemsDir, "a.md"), "---\nrepo: r\n---\n## Acceptance\nA changed.\n")
	got := make(chan []string, 1)
	e := New(home, nil)
	e.AppendEvent = func(run, typ, repo, item string, data any) error {
		if run == runID && typ == core.EvSourceChanged {
			got <- data.(core.SourceChangedData).Items
		}
		return nil
	}
	if err := e.Open(); err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	select {
	case items := <-got:
		if !reflect.DeepEqual(items, []string{"a"}) {
			t.Errorf("items = %v", items)
		}
	case <-time.After(testWait):
		t.Fatal("AppendEvent not called")
	}
	if n := len(sourceChanges(t, home, runID)); n != 0 {
		t.Errorf("watcher wrote the log itself (%d events)", n)
	}
}

// TestFinishedRunNotWatched: a cancelled run is not watched.
func TestFinishedRunNotWatched(t *testing.T) {
	const runID = "demo-4"
	home, _ := startWatchedRun(t, runID)
	l, err := eventlog.Open(filepath.Join(RunDir(home, runID), core.EventsFile))
	if err != nil {
		t.Fatal(err)
	}
	l.Append(core.EvUnitCancelled, "", "", nil)
	l.Close()
	e := New(home, nil)
	if err := e.Open(); err != nil {
		t.Fatal(err)
	}
	defer e.Close()
	if got := e.watchedRuns(); len(got) != 0 {
		t.Errorf("watched runs = %v", got)
	}
}
