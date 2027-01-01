package cli

import (
	"bytes"
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gxmas/conflux/internal/engine"
)

func TestStartUsage(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"start"}, &stdout, &stderr); code != 2 {
		t.Fatalf("exit %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), "usage: conflux start [--json] <unit-folder>") {
		t.Errorf("stderr = %q", stderr.String())
	}
}

// TestStartRefusedNamesRepo starts a unit whose repo has no profile, given
// as a path relative to the caller's directory, against an engine in this
// process.
func TestStartRefusedNamesRepo(t *testing.T) {
	home := shortHome(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")

	repo := t.TempDir()
	for _, args := range [][]string{
		{"init", "-q", "-b", "main"},
		{"-c", "user.name=t", "-c", "user.email=t@example.invalid", "commit", "-q", "--allow-empty", "-m", "base"},
	} {
		if out, err := exec.Command("git", append([]string{"-C", repo}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	parent := t.TempDir()
	unit := filepath.Join(parent, "demo")
	os.MkdirAll(filepath.Join(unit, "items"), 0o755)
	os.WriteFile(filepath.Join(unit, "UNIT.md"), []byte("---\nstatus: ready\nrepos:\n  site: { path: "+repo+", base: main }\n---\nGoal.\n"), 0o644)
	os.WriteFile(filepath.Join(unit, "items", "a.md"), []byte("---\nrepo: site\n---\nA.\n\n## Acceptance\n\n- ok\n"), 0o644)

	e := engine.New(home, nil)
	if err := e.Open(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- e.Serve(ctx) }()
	defer func() { cancel(); <-done }()

	t.Chdir(parent)
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"start", "demo"}, &stdout, &stderr); code != 1 {
		t.Fatalf("exit %d, want 1 (stdout %q, stderr %q)", code, stdout.String(), stderr.String())
	}
	for _, want := range []string{"can't start", `repo "site"`, "no repo profile"} {
		if !strings.Contains(stderr.String(), want) {
			t.Errorf("stderr lacks %q: %s", want, stderr.String())
		}
	}
}
