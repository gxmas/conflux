package main

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/gxmas/conflux/internal/config"
	"github.com/gxmas/conflux/internal/engine"
	"github.com/gxmas/conflux/internal/runcli"
)

// waitTimeout bounds every wait in these tests.
const waitTimeout = 10 * time.Second

// heavyEngine serves an engine with one heavy-step slot in a fresh home and
// returns the home.
func heavyEngine(t *testing.T) string {
	t.Helper()
	// A short path: Unix socket paths are limited to about 100 bytes.
	home, err := os.MkdirTemp("", "cfx")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(home) })
	e := engine.New(home, nil)
	cfg := &config.Config{}
	cfg.Slots.Heavy = 1
	e.SetConfig(cfg)
	if err := e.Open(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- e.Serve(ctx) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("Serve: %v", err)
		}
	})
	return home
}

// conxRun returns a command running conflux-run (this test binary through
// a symlink) with args against the engine in home.
func conxRun(t *testing.T, home string, args ...string) *exec.Cmd {
	t.Helper()
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "conflux-run")
	if err := os.Symlink(self, link); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(link, args...)
	cmd.Env = append(os.Environ(), "CONFLUX_HOME="+home)
	return cmd
}

// waitFile waits until path exists and returns its content.
func waitFile(t *testing.T, path string) string {
	t.Helper()
	deadline := time.Now().Add(waitTimeout)
	for {
		if data, err := os.ReadFile(path); err == nil && len(data) > 0 {
			return string(data)
		}
		if time.Now().After(deadline) {
			t.Fatalf("%s never appeared", path)
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func TestConfluxRunOneAtATime(t *testing.T) {
	home := heavyEngine(t)
	trace := filepath.Join(t.TempDir(), "trace")
	step := "echo start >> " + trace + "; sleep 0.3; echo end >> " + trace

	var cmds []*exec.Cmd
	for range 2 {
		cmd := conxRun(t, home, "--", "sh", "-c", step)
		var stderr bytes.Buffer
		cmd.Stderr = &stderr
		if err := cmd.Start(); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() {
			if t.Failed() {
				t.Logf("conflux-run stderr: %s", stderr.String())
			}
		})
		cmds = append(cmds, cmd)
	}
	for _, cmd := range cmds {
		if err := cmd.Wait(); err != nil {
			t.Fatalf("conflux-run: %v", err)
		}
	}
	data, err := os.ReadFile(trace)
	if err != nil {
		t.Fatal(err)
	}
	if got := strings.Fields(string(data)); strings.Join(got, " ") != "start end start end" {
		t.Errorf("steps overlapped: %q", got)
	}
}

func TestConfluxRunStreamsOutputAndExitCode(t *testing.T) {
	home := heavyEngine(t)
	cmd := conxRun(t, home, "--", "sh", "-c", "echo out; echo err >&2; exit 3")
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	err := cmd.Run()
	if ee, ok := err.(*exec.ExitError); !ok || ee.ExitCode() != 3 {
		t.Fatalf("err = %v, want exit code 3", err)
	}
	if stdout.String() != "out\n" || stderr.String() != "err\n" {
		t.Errorf("stdout = %q, stderr = %q", stdout.String(), stderr.String())
	}
}

func TestConfluxRunKilledFreesSlot(t *testing.T) {
	home := heavyEngine(t)
	pidFile := filepath.Join(t.TempDir(), "pid")
	holder := conxRun(t, home, "--", "sh", "-c", "echo $$ > "+pidFile+"; exec sleep 30")
	if err := holder.Start(); err != nil {
		t.Fatal(err)
	}
	// The step's pid is written once conflux-run holds the slot.
	pid, err := strconv.Atoi(strings.TrimSpace(waitFile(t, pidFile)))
	if err != nil {
		t.Fatal(err)
	}
	// Killing conflux-run leaves its step running; only the slot goes.
	t.Cleanup(func() { syscall.Kill(pid, syscall.SIGKILL) })
	holder.Process.Kill()
	holder.Wait()

	next := conxRun(t, home, "--", "true")
	done := make(chan error, 1)
	go func() { done <- next.Run() }()
	select {
	case err := <-done:
		if err != nil {
			t.Fatalf("conflux-run after the kill: %v", err)
		}
	case <-time.After(waitTimeout):
		next.Process.Kill()
		t.Fatal("the killed conflux-run's slot was never freed")
	}
}

func TestConfluxRunUsageAndNoEngine(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := dispatch([]string{"/x/conflux-run", "--"}, &stdout, &stderr); code != runcli.ExitUsage {
		t.Errorf("no command: exit %d, want %d", code, runcli.ExitUsage)
	}
	t.Setenv("CONFLUX_HOME", t.TempDir())
	if code := dispatch([]string{"/x/conflux-run", "--", "true"}, &stdout, &stderr); code != runcli.ExitNoSlot {
		t.Errorf("no engine: exit %d, want %d", code, runcli.ExitNoSlot)
	}
}
