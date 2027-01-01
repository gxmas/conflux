package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/gxmas/conflux/internal/engine"
)

func TestControlsUsage(t *testing.T) {
	usages := map[string]string{
		"pause":  "usage: conflux pause [--now] [--json] <run>",
		"resume": "usage: conflux resume [--json] <run>",
		"cancel": "usage: conflux cancel [--json] <run>",
		"clean":  "usage: conflux clean [--yes] [--json] <run>",
	}
	for cmd, usage := range usages {
		for _, args := range [][]string{{cmd}, {cmd, "a", "b"}, {cmd, ""}} {
			var stdout, stderr bytes.Buffer
			if code := Run(args, &stdout, &stderr); code != 2 {
				t.Errorf("%q: exit %d, want 2", args, code)
			}
			if !strings.Contains(stderr.String(), usage) {
				t.Errorf("%q: stderr = %q", args, stderr.String())
			}
		}
	}
}

// TestControlsUnknownRun sends each control, flags before and after the
// run, to an engine in this process that holds no run: the engine's
// message is printed and the exit code is 1.
func TestControlsUnknownRun(t *testing.T) {
	home := shortHome(t)
	e := engine.New(home, nil)
	if err := e.Open(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- e.Serve(ctx) }()
	defer func() { cancel(); <-done }()

	notActive := "conflux: nope: " + engine.ErrRunNotActive.Error() + "\n"
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"pause", "nope"}, notActive},
		{[]string{"pause", "--now", "nope"}, notActive},
		{[]string{"pause", "nope", "--now"}, notActive},
		{[]string{"resume", "nope"}, notActive},
		{[]string{"cancel", "nope"}, notActive},
		{[]string{"clean", "--yes", "nope"}, "conflux: unknown run nope\n"},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(tc.args, &stdout, &stderr); code != 1 {
			t.Errorf("%q: exit %d, want 1 (stdout %q, stderr %q)", tc.args, code, stdout.String(), stderr.String())
		}
		if stderr.String() != tc.want {
			t.Errorf("%q: stderr = %q, want %q", tc.args, stderr.String(), tc.want)
		}
	}
}

// TestCleanDeclined answers no to the confirmation: nothing is sent to the
// engine (none runs) and the exit code is 1.
func TestCleanDeclined(t *testing.T) {
	shortHome(t)
	old := stdin
	stdin = strings.NewReader("n\n")
	defer func() { stdin = old }()

	var stdout, stderr bytes.Buffer
	if code := Run([]string{"clean", "run-1"}, &stdout, &stderr); code != 1 {
		t.Fatalf("exit %d, want 1 (stderr %q)", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "run run-1?") || stderr.String() != "conflux: not cleaned\n" {
		t.Errorf("stdout %q, stderr %q", stdout.String(), stderr.String())
	}
}
