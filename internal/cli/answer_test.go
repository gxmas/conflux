package cli

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/gxmas/conflux/internal/engine"
)

func TestAnswerUsage(t *testing.T) {
	for _, args := range [][]string{{"answer"}, {"answer", "run", "Q-1"}, {"answer", "run", "Q-1", " "}} {
		var stdout, stderr bytes.Buffer
		if code := Run(args, &stdout, &stderr); code != 2 {
			t.Errorf("%q: exit %d, want 2", args, code)
		}
		if !strings.Contains(stderr.String(), "usage: conflux answer [--json] <run> <question-id> <answer>") {
			t.Errorf("%q: stderr = %q", args, stderr.String())
		}
	}
}

// TestAnswerUnknownRun answers against an engine in this process that
// holds no run: the engine's message is printed and the exit code is 1.
func TestAnswerUnknownRun(t *testing.T) {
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
	if code := Run([]string{"answer", "nope", "Q-1", "use", "the", "second"}, &stdout, &stderr); code != 1 {
		t.Fatalf("exit %d, want 1 (stdout %q, stderr %q)", code, stdout.String(), stderr.String())
	}
	if want := "conflux: nope: " + engine.ErrRunNotActive.Error() + "\n"; stderr.String() != want {
		t.Errorf("stderr = %q, want %q", stderr.String(), want)
	}
}
