package main

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

// TestMain lets the test binary act as the real program when it is run
// through a symlink named conflux-agent or conflux-run, so dispatch is
// tested through main() and os.Args[0].
func TestMain(m *testing.M) {
	switch filepath.Base(os.Args[0]) {
	case "conflux-agent", "conflux-run":
		main()
	}
	os.Exit(m.Run())
}

func TestArgv0DispatchThroughSymlink(t *testing.T) {
	self, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	bin := t.TempDir()
	link := filepath.Join(bin, "conflux-agent")
	if err := os.Symlink(self, link); err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()

	cmd := exec.Command(link, "ask", "--question", "Which?", "--option", "a", "--option", "b",
		"--recommend", "2", "--tried", "reading the spec")
	cmd.Env = append(os.Environ(), "CONFLUX_OUT="+out)
	var stdout, stderr bytes.Buffer
	cmd.Stdout, cmd.Stderr = &stdout, &stderr
	if err := cmd.Run(); err != nil {
		t.Fatalf("conflux-agent ask: %v\nstderr: %s", err, stderr.String())
	}
	if got := strings.TrimSpace(stdout.String()); got != "Question recorded. End your session now." {
		t.Errorf("stdout = %q", got)
	}
	if _, err := os.Stat(filepath.Join(out, "outcome.json")); err != nil {
		t.Errorf("outcome.json not written: %v", err)
	}

	// A refusal through the symlink exits 2.
	cmd = exec.Command(link, "verdict", "maybe", "--findings", "x")
	cmd.Env = append(os.Environ(), "CONFLUX_OUT="+out)
	err = cmd.Run()
	if ee, ok := err.(*exec.ExitError); !ok || ee.ExitCode() != 2 {
		t.Errorf("refusal: err = %v, want exit code 2", err)
	}
}

func TestDispatch(t *testing.T) {
	var stdout, stderr bytes.Buffer
	if code := dispatch([]string{"/usr/local/bin/conflux", "version"}, &stdout, &stderr); code != 0 {
		t.Fatalf("conflux version: exit %d", code)
	}
	if got := stdout.String(); got != "conflux dev\n" {
		t.Errorf("stdout = %q", got)
	}

	stdout.Reset()
	stderr.Reset()
	// As conflux-agent, "version" is not a command.
	if code := dispatch([]string{"/x/conflux-agent", "version"}, &stdout, &stderr); code != 2 {
		t.Errorf("conflux-agent version: exit %d, want 2", code)
	}
	if !strings.Contains(stderr.String(), "conflux-agent") {
		t.Errorf("stderr = %q, want conflux-agent usage", stderr.String())
	}
}
