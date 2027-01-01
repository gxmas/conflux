package cli

import (
	"bytes"
	"context"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/gxmas/conflux/internal/agentcli"
	"github.com/gxmas/conflux/internal/engine"
	"github.com/gxmas/conflux/internal/rpc"
)

// TestMain lets the test binary act as `conflux <args>` when started with
// CONFLUX_CLI_TEST_MAIN=1, so the engine can be started as a real
// background process, and as conflux-agent when a fake agent of an
// in-process engine runs it through the run's bin symlinks.
func TestMain(m *testing.M) {
	if filepath.Base(os.Args[0]) == "conflux-agent" {
		os.Exit(agentcli.Run(os.Args[1:], os.Stdout, os.Stderr))
	}
	if os.Getenv("CONFLUX_CLI_TEST_MAIN") == "1" {
		os.Exit(Run(os.Args[1:], os.Stdout, os.Stderr))
	}
	os.Exit(m.Run())
}

// run lets tests moved from package main call the CLI the same way.
func run(args []string, stdout, stderr io.Writer) int {
	return Run(args, stdout, stderr)
}

// shortHome sets CONFLUX_HOME to a fresh temp dir short enough for a Unix
// socket path.
func shortHome(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "cfx")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	t.Setenv("CONFLUX_HOME", dir)
	return dir
}

func TestUsageListsCommands(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := Run(nil, &stdout, &stderr); code != 2 {
		t.Fatalf("exit %d", code)
	}
	for _, name := range []string{"answer", "cancel", "clean", "export-proposed", "pause", "profile", "resume", "serve", "skill", "start", "status", "version", "watch"} {
		if !strings.Contains(stderr.String(), "  "+name+" ") {
			t.Errorf("usage lacks %s:\n%s", name, stderr.String())
		}
	}
}

func TestSecondServeRefused(t *testing.T) {
	home := shortHome(t)
	e := engine.New(home, nil)
	if err := e.Open(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- e.Serve(ctx) }()
	defer func() { cancel(); <-done }()

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"serve"}, &stdout, &stderr); code != 1 {
		t.Fatalf("exit %d, want 1 (stderr %s)", code, stderr.String())
	}
	want := "conflux: engine already running (pid " + strconv.Itoa(os.Getpid()) + ")\n"
	if stderr.String() != want {
		t.Errorf("stderr = %q, want %q", stderr.String(), want)
	}
}

// TestAutostartPingAndStop starts the engine through Dial, as every engine
// command will, pings it, stops it with SIGTERM, and checks it cleaned up.
func TestAutostartPingAndStop(t *testing.T) {
	home := shortHome(t)
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	old := rpc.EngineCommand
	rpc.EngineCommand = func(home string) (*exec.Cmd, error) {
		cmd := exec.Command(self, "serve")
		cmd.Env = append(os.Environ(), "CONFLUX_CLI_TEST_MAIN=1", "CONFLUX_HOME="+home)
		return cmd, nil
	}
	defer func() { rpc.EngineCommand = old }()

	c, err := Dial()
	if err != nil {
		t.Fatal(err)
	}
	var ping rpc.PingData
	if err := c.Call(rpc.CmdPing, nil, &ping); err != nil {
		t.Fatal(err)
	}
	c.Close()
	if ping.PID == os.Getpid() || ping.PID <= 0 {
		t.Fatalf("engine pid = %d", ping.PID)
	}
	defer syscall.Kill(ping.PID, syscall.SIGKILL)

	// A second Dial reuses the running engine.
	c, err = Dial()
	if err != nil {
		t.Fatal(err)
	}
	var again rpc.PingData
	if err := c.Call(rpc.CmdPing, nil, &again); err != nil || again.PID != ping.PID {
		t.Fatalf("second ping: %v pid %d, want %d", err, again.PID, ping.PID)
	}
	c.Close()

	if err := syscall.Kill(ping.PID, syscall.SIGTERM); err != nil {
		t.Fatal(err)
	}
	deadline := time.Now().Add(10 * time.Second)
	for {
		if _, err := os.Stat(rpc.SocketPath(home)); os.IsNotExist(err) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("socket still there after SIGTERM")
		}
		time.Sleep(20 * time.Millisecond)
	}
	log, _ := os.ReadFile(filepath.Join(home, rpc.EngineLog))
	if !strings.Contains(string(log), "listening on") {
		t.Errorf("engine.log = %q", log)
	}
}

const statusEvents = `{"seq":1,"t":"2026-12-30T15:00:00Z","v":1,"type":"run.started","data":{"unit":"demo"}}
{"seq":2,"t":"2026-12-30T15:00:01Z","v":1,"type":"item.started","repo":"app","item":"a","data":{"attempt":1,"worktree":"/wt/demo/app/a","branch":"conflux/demo/a","base_commit":"abc"}}
{"seq":3,"t":"2026-12-30T15:00:02Z","v":1,"type":"question.asked","repo":"app","item":"a","data":{"id":"Q-1","item":"a","text":"Which store?","options":["sqlite","files"],"recommendation":"sqlite"}}
`

const statusUnit = `{
  "Key": "/units/demo",
  "Name": "demo",
  "Repos": {"app": {"Name": "app", "Path": "/src/app"}, "lib": {"Name": "lib", "Path": "/src/lib"}},
  "Items": {
    "a": {"ID": "a", "Repo": "app", "Title": "A"},
    "b": {"ID": "b", "Repo": "app", "Title": "B", "DependsOn": ["a"]},
    "c": {"ID": "c", "Repo": "lib", "Title": "C", "Done": true}
  }
}
`

const statusJSON = `{
  "runs": [
    {
      "run_id": "demo-20261230-1a2b",
      "unit": "demo",
      "state": "waiting",
      "items": [
        {
          "id": "a",
          "repo": "app",
          "state": "waiting",
          "attempt": 1,
          "worktree": "/wt/demo/app/a"
        },
        {
          "id": "b",
          "repo": "app",
          "state": "blocked",
          "attempt": 0,
          "worktree": ""
        },
        {
          "id": "c",
          "repo": "lib",
          "state": "done",
          "attempt": 0,
          "worktree": ""
        }
      ],
      "questions": [
        {
          "id": "Q-1",
          "item": "a",
          "text": "Which store?",
          "options": [
            "sqlite",
            "files"
          ],
          "recommendation": "sqlite",
          "answered": false,
          "answer": ""
        }
      ]
    }
  ]
}
`

func writeStatusRun(t *testing.T, home string) {
	t.Helper()
	dir := filepath.Join(home, "runs", "demo-20261230-1a2b")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(dir, "events.jsonl"), []byte(statusEvents), 0o600)
	os.WriteFile(filepath.Join(dir, "unit.json"), []byte(statusUnit), 0o600)
}

// TestStatusWithoutEngine: status reads a hand-written run directory with
// no engine running, and never starts one.
func TestStatusWithoutEngine(t *testing.T) {
	home := shortHome(t)
	writeStatusRun(t, home)
	old := rpc.EngineCommand
	rpc.EngineCommand = func(string) (*exec.Cmd, error) {
		t.Error("status tried to start the engine")
		return exec.Command("false"), nil
	}
	defer func() { rpc.EngineCommand = old }()

	for _, args := range [][]string{{"status", "--json"}, {"status", "demo-20261230-1a2b", "--json"}} {
		var stdout, stderr bytes.Buffer
		if code := Run(args, &stdout, &stderr); code != 0 {
			t.Fatalf("%v: exit %d, stderr %s", args, code, stderr.String())
		}
		if stdout.String() != statusJSON {
			t.Errorf("%v: stdout =\n%s\nwant\n%s", args, stdout.String(), statusJSON)
		}
	}

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"status"}, &stdout, &stderr); code != 0 {
		t.Fatalf("text: exit %d", code)
	}
	for _, want := range []string{"demo-20261230-1a2b  demo  waiting", "/wt/demo/app/a", "question Q-1 (a): Which store?", "recommended: sqlite"} {
		if !strings.Contains(stdout.String(), want) {
			t.Errorf("text output lacks %q:\n%s", want, stdout.String())
		}
	}
	stdout.Reset()
	if code := Run([]string{"status", "--report", "demo-20261230-1a2b"}, &stdout, &stderr); code != 0 {
		t.Fatalf("report: exit %d, stderr %s", code, stderr.String())
	}
	written, err := os.ReadFile(filepath.Join(home, "runs", "demo-20261230-1a2b", "report.md"))
	if err != nil || string(written) != stdout.String() || !strings.HasPrefix(stdout.String(), "# Unit report: demo\n") {
		t.Errorf("report printed %q, report.md holds %q (%v)", stdout.String(), written, err)
	}
	if _, err := os.Stat(filepath.Join(home, "engine.sock")); !os.IsNotExist(err) {
		t.Error("status created a socket")
	}
}

func TestStatusErrors(t *testing.T) {
	home := shortHome(t)
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"status", "--json"}, &stdout, &stderr); code != 0 || stdout.String() != "{\n  \"runs\": []\n}\n" {
		t.Errorf("no runs: exit %d, stdout %q", code, stdout.String())
	}
	stdout.Reset()
	if code := Run([]string{"status", "nope"}, &stdout, &stderr); code != 1 {
		t.Errorf("unknown run: exit %d", code)
	}
	if code := Run([]string{"status", "a", "b"}, &stdout, &stderr); code != 2 {
		t.Errorf("two runs: exit %d", code)
	}
	for _, args := range [][]string{{"status", "--report"}, {"status", "--report", "--follow", "a"}} {
		if code := Run(args, &stdout, &stderr); code != 2 {
			t.Errorf("%q: exit %d, want 2", args, code)
		}
	}
	if code := Run([]string{"status", "--report", "nope"}, &stdout, &stderr); code != 1 {
		t.Errorf("report of an unknown run: exit %d", code)
	}
	writeStatusRun(t, home)
	os.Remove(filepath.Join(home, "runs", "demo-20261230-1a2b", "unit.json"))
	stdout.Reset()
	if code := Run([]string{"status"}, &stdout, &stderr); code != 1 || !strings.Contains(stdout.String(), "error: unit file") {
		t.Errorf("broken run: exit %d, stdout %q", code, stdout.String())
	}
}
