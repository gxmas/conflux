package engine_test

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/engine"
	"github.com/gxmas/conflux/internal/eventlog"
	"github.com/gxmas/conflux/internal/model"
	"github.com/gxmas/conflux/internal/rpc"
)

func shortHome(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "cfx")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

func demoUnit() *model.Unit {
	return &model.Unit{
		Key:  "/units/demo",
		Name: "demo",
		Items: map[string]*model.Item{
			"a": {ID: "a", Repo: "app", Title: "A"},
			"b": {ID: "b", Repo: "app", Title: "B", DependsOn: []string{"a"}},
			"c": {ID: "c", Repo: "lib", Title: "C", Done: true},
		},
	}
}

// writeRun creates run runID in home with the demo unit: a started and
// waiting on question Q-1, b blocked on a, c done.
func writeRun(t *testing.T, home, runID string) {
	t.Helper()
	dir := engine.RunDir(home, runID)
	if err := engine.WriteUnit(dir, demoUnit()); err != nil {
		t.Fatal(err)
	}
	log, err := eventlog.Open(filepath.Join(dir, core.EventsFile))
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	add := func(typ, item string, data any) {
		var raw json.RawMessage
		if data != nil {
			raw, _ = json.Marshal(data)
		}
		if _, err := log.Append(typ, "", item, raw); err != nil {
			t.Fatal(err)
		}
	}
	add(core.EvRunStarted, "", core.RunStartedData{Unit: "demo"})
	add(core.EvItemStarted, "a", core.ItemStartedData{Attempt: 1, Worktree: "/wt/a", Branch: "conflux/demo/a"})
	add(core.EvQuestionAsked, "", core.QuestionAskedData{ID: "Q-1", Item: "a", Text: "Which?", Options: []string{"x", "y"}, Recommendation: "x"})
}

func serve(t *testing.T, e *engine.Engine) (stop func()) {
	t.Helper()
	if err := e.Open(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- e.Serve(ctx) }()
	return func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("Serve: %v", err)
		}
	}
}

func TestServePingAndSecondEngineRefused(t *testing.T) {
	home := shortHome(t)
	stop := serve(t, engine.New(home, nil))

	c, err := rpc.Dial(home, false)
	if err != nil {
		t.Fatal(err)
	}
	var ping rpc.PingData
	if err := c.Call(rpc.CmdPing, nil, &ping); err != nil {
		t.Fatal(err)
	}
	if ping.PID != os.Getpid() {
		t.Errorf("ping pid = %d, want %d", ping.PID, os.Getpid())
	}
	if err := c.Call(rpc.CmdExportProposed, nil, nil); err == nil || !strings.Contains(err.Error(), "not available") {
		t.Errorf("export-proposed: err = %v", err)
	}
	if err := c.Call("bogus", nil, nil); err == nil || !strings.Contains(err.Error(), "unknown command") {
		t.Errorf("bogus: err = %v", err)
	}
	c.Close()

	// A second engine on the same home is refused and names the first.
	err = engine.New(home, nil).Open()
	var are *engine.AlreadyRunningError
	if !errors.As(err, &are) || !errors.Is(err, engine.ErrAlreadyRunning) {
		t.Fatalf("second Open: err = %v", err)
	}
	if are.PID != os.Getpid() {
		t.Errorf("pid = %d, want %d", are.PID, os.Getpid())
	}
	if want := "engine already running (pid "; !strings.HasPrefix(err.Error(), want) {
		t.Errorf("message = %q", err.Error())
	}
	// The refused engine left the first one's socket alone.
	if _, err := rpc.Dial(home, false); err != nil {
		t.Fatalf("first engine lost its socket: %v", err)
	}

	stop()
	if _, err := os.Stat(rpc.SocketPath(home)); !os.IsNotExist(err) {
		t.Errorf("socket left after stop: %v", err)
	}
	// The lock is free again.
	stop = serve(t, engine.New(home, nil))
	stop()
}

func TestStaleSocketReplaced(t *testing.T) {
	home := shortHome(t)
	if err := os.WriteFile(rpc.SocketPath(home), nil, 0o600); err != nil {
		t.Fatal(err)
	}
	stop := serve(t, engine.New(home, nil))
	defer stop()
	c, err := rpc.Dial(home, false)
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
}

func TestRestoreRuns(t *testing.T) {
	home := shortHome(t)
	writeRun(t, home, "demo-20261230-0001")
	// A run without unit.json is skipped, not fatal.
	broken := engine.RunDir(home, "broken")
	os.MkdirAll(broken, 0o700)
	os.WriteFile(filepath.Join(broken, core.EventsFile), nil, 0o600)

	var logs strings.Builder
	e := engine.New(home, &logs)
	stop := serve(t, e)
	defer stop()

	if got := e.RunIDs(); !reflect.DeepEqual(got, []string{"demo-20261230-0001"}) {
		t.Fatalf("runs = %v", got)
	}
	s, _ := e.Run("demo-20261230-0001")
	if s.Items["a"].State != core.ItemWaiting || s.Items["b"].State != core.ItemBlocked || s.Items["c"].State != core.ItemDone {
		t.Errorf("states: a=%s b=%s c=%s", s.Items["a"].State, s.Items["b"].State, s.Items["c"].State)
	}
	if !strings.Contains(logs.String(), "run broken not restored") {
		t.Errorf("log = %q", logs.String())
	}
}

func TestReadStatus(t *testing.T) {
	home := shortHome(t)
	writeRun(t, home, "r1")
	st, err := engine.ReadStatus(home, "")
	if err != nil {
		t.Fatal(err)
	}
	want := engine.RunStatus{
		RunID: "r1",
		Unit:  "demo",
		State: "waiting",
		Items: []engine.ItemStatus{
			{ID: "a", Repo: "app", State: "waiting", Attempt: 1, Worktree: "/wt/a"},
			{ID: "b", Repo: "app", State: "blocked"},
			{ID: "c", Repo: "lib", State: "done"},
		},
		Questions: []engine.QuestionStatus{
			{ID: "Q-1", Item: "a", Text: "Which?", Options: []string{"x", "y"}, Recommendation: "x"},
		},
	}
	if len(st.Runs) != 1 || !reflect.DeepEqual(st.Runs[0], want) {
		t.Fatalf("status = %+v\nwant %+v", st.Runs, want)
	}

	if _, err := engine.ReadStatus(home, "nope"); err == nil {
		t.Error("unknown run: no error")
	}
	os.Remove(filepath.Join(engine.RunDir(home, "r1"), engine.UnitFile))
	st, err = engine.ReadStatus(home, "r1")
	if err != nil {
		t.Fatal(err)
	}
	if r := st.Runs[0]; r.State != engine.StateUnknown || r.Error == "" || r.Unit != "demo" {
		t.Errorf("without unit.json: %+v", r)
	}

	empty, err := engine.ReadStatus(shortHome(t), "")
	if err != nil || empty.Runs == nil || len(empty.Runs) != 0 {
		t.Errorf("empty home: %+v %v", empty, err)
	}
}
