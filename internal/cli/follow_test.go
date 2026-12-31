package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/engine"
	"github.com/gxmas/conflux/internal/eventlog"
	"github.com/gxmas/conflux/internal/model"
)

// testWait bounds how long a test waits for a background command.
const testWait = 5 * time.Second

// syncBuffer is a bytes.Buffer safe to read while a command writes to it.
type syncBuffer struct {
	mu sync.Mutex
	b  bytes.Buffer
}

func (s *syncBuffer) Write(p []byte) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.Write(p)
}

func (s *syncBuffer) String() string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.b.String()
}

// runInterruptible runs the CLI in the background with interruptContext
// replaced; stop interrupts it and returns the exit code.
func runInterruptible(t *testing.T, args []string) (stdout, stderr *syncBuffer, stop func() int) {
	t.Helper()
	ctx, cancel := context.WithCancel(context.Background())
	old := interruptContext
	interruptContext = func() (context.Context, context.CancelFunc) { return ctx, func() {} }
	stdout, stderr = &syncBuffer{}, &syncBuffer{}
	done := make(chan int, 1)
	go func() { done <- Run(args, stdout, stderr) }()
	var once sync.Once
	var code int
	stop = func() int {
		once.Do(func() {
			cancel()
			select {
			case code = <-done:
			case <-time.After(testWait):
				t.Fatal("command did not stop")
			}
			interruptContext = old
		})
		return code
	}
	t.Cleanup(func() { stop() })
	return stdout, stderr, stop
}

func waitFor(t *testing.T, what string, cond func() bool) {
	t.Helper()
	deadline := time.Now().Add(testWait)
	for !cond() {
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %s", what)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func writeFollowRun(t *testing.T, home, runID string) *eventlog.Log {
	t.Helper()
	dir := engine.RunDir(home, runID)
	u := &model.Unit{Name: "demo", Items: map[string]*model.Item{
		"a": {ID: "a", Repo: "app"},
		"b": {ID: "b", Repo: "app", DependsOn: []string{"a"}},
	}}
	if err := engine.WriteUnit(dir, u); err != nil {
		t.Fatal(err)
	}
	l, err := eventlog.Open(filepath.Join(dir, core.EventsFile))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { l.Close() })
	if _, err := l.Append(core.EvRunStarted, "", "", core.RunStartedData{Unit: "demo"}); err != nil {
		t.Fatal(err)
	}
	return l
}

// TestStatusFollowPrintsAfterAppend: status --follow prints the table, then
// prints it again with the new state after an event is appended.
func TestStatusFollowPrintsAfterAppend(t *testing.T) {
	home := shortHome(t)
	l := writeFollowRun(t, home, "demo-1")
	stdout, stderr, stop := runInterruptible(t, []string{"status", "--follow"})

	waitFor(t, "first table", func() bool { return strings.Contains(stdout.String(), "a  app  ready") })
	if strings.Contains(stdout.String(), "running") {
		t.Fatalf("running before the event:\n%s", stdout.String())
	}
	if _, err := l.Append(core.EvItemStarted, "", "a", core.ItemStartedData{Attempt: 1, Worktree: "/wt/a"}); err != nil {
		t.Fatal(err)
	}
	waitFor(t, "second table", func() bool { return strings.Contains(stdout.String(), "running") })
	if n := strings.Count(stdout.String(), "demo-1  demo"); n != 2 {
		t.Errorf("table printed %d times, want 2:\n%s", n, stdout.String())
	}
	if code := stop(); code != 0 {
		t.Errorf("exit %d, stderr %s", code, stderr.String())
	}
}

// TestStatusFollowCorruptLog: a log that turns corrupt ends --follow with
// an error.
func TestStatusFollowCorruptLog(t *testing.T) {
	home := shortHome(t)
	writeFollowRun(t, home, "demo-1")
	stdout, stderr, stop := runInterruptible(t, []string{"status", "--follow", "demo-1"})
	waitFor(t, "first table", func() bool { return strings.Contains(stdout.String(), "demo-1") })

	path := filepath.Join(engine.RunDir(home, "demo-1"), core.EventsFile)
	f, err := os.OpenFile(path, os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	f.WriteString("garbage\n{\"seq\":9,\"v\":1,\"type\":\"x\"}\n")
	f.Close()
	waitFor(t, "error", func() bool { return strings.Contains(stderr.String(), "can't be followed") })
	if code := stop(); code != 1 {
		t.Errorf("exit %d, want 1", code)
	}
}

// TestStatusShowsSourceChanged: the edit warning, in text and JSON.
func TestStatusShowsSourceChanged(t *testing.T) {
	home := shortHome(t)
	l := writeFollowRun(t, home, "demo-1")
	l.Append(core.EvSourceChanged, "", "", core.SourceChangedData{Items: []string{"a", "b"}})

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"status"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr.String())
	}
	want := "unit folder changed after start: a, b; changes are not applied in this version"
	if !strings.Contains(stdout.String(), want) {
		t.Errorf("status lacks %q:\n%s", want, stdout.String())
	}
	st, err := engine.ReadStatus(home, "demo-1")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(st.Runs[0].SourceChanged, []string{"a", "b"}) {
		t.Errorf("SourceChanged = %v", st.Runs[0].SourceChanged)
	}

	// An empty list (the folder matches again) clears it.
	l.Append(core.EvSourceChanged, "", "", core.SourceChangedData{Items: []string{}})
	stdout.Reset()
	Run([]string{"status"}, &stdout, &stderr)
	if strings.Contains(stdout.String(), "unit folder changed") {
		t.Errorf("warning still shown:\n%s", stdout.String())
	}
}
