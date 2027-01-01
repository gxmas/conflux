package noop

import (
	"context"
	"testing"
	"time"

	"github.com/gxmas/conflux/internal/agent"
)

func TestSessionRunsUntilStopped(t *testing.T) {
	s, err := New().Start(context.Background(), agent.Task{Role: agent.RoleItem, ItemID: "7"})
	if err != nil {
		t.Fatal(err)
	}
	if e := <-s.Events(); e.Kind != "started" {
		t.Errorf("first event kind = %q, want started", e.Kind)
	}
	waited := make(chan agent.Exit)
	go func() {
		exit, _ := s.Wait()
		waited <- exit
	}()
	select {
	case <-waited:
		t.Fatal("Wait returned before Stop")
	case <-time.After(50 * time.Millisecond):
	}
	s.Stop(agent.StopGraceful)
	s.Stop(agent.StopNow)
	exit := <-waited
	if exit.Code != InterruptedCode || !exit.Interrupted {
		t.Errorf("exit = %+v, want code %d, interrupted", exit, InterruptedCode)
	}
	if _, open := <-s.Events(); open {
		t.Error("events channel still open after Wait")
	}
}

func TestSessionEndsWithContext(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	s, err := New().Start(ctx, agent.Task{})
	if err != nil {
		t.Fatal(err)
	}
	cancel()
	if exit, _ := s.Wait(); !exit.Interrupted {
		t.Errorf("exit = %+v, want interrupted", exit)
	}
}
