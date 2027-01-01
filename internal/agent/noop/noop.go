// Package noop is the "fake-noop" agent adapter: a session that does no
// work and runs until it is stopped. The shipped engine registers it so a
// dry run (scripts/replay-pantry.sh with CONFLUX_AGENT=fake-noop) can drive
// the engine up to the first agent start without a coding agent.
package noop

import (
	"context"

	"github.com/gxmas/conflux/internal/agent"
)

// Name is the adapter's name, the value of `agent:` in the engine config
// that selects it.
const Name = "fake-noop"

// InterruptedCode is the exit code of every session: each one ends only
// when stopped.
const InterruptedCode = 130

type adapter struct{}

// New returns the fake-noop adapter.
func New() agent.Adapter { return adapter{} }

func (adapter) Name() string { return Name }

func (adapter) Capabilities() agent.Capabilities { return agent.Capabilities{} }

// Start returns a session that emits one "started" event and then waits
// until Stop is called or ctx ends. It never fails.
func (adapter) Start(ctx context.Context, t agent.Task) (agent.Session, error) {
	ctx, cancel := context.WithCancel(ctx)
	s := &session{cancel: cancel, events: make(chan agent.Event, 1), done: make(chan struct{})}
	s.events <- agent.Event{Kind: "started", Text: "fake-noop agent started for " + string(t.Role) + " " + t.ItemID}
	go func() {
		<-ctx.Done()
		close(s.events)
		close(s.done)
	}()
	return s, nil
}

type session struct {
	cancel context.CancelFunc
	events chan agent.Event
	done   chan struct{}
}

func (s *session) Events() <-chan agent.Event { return s.events }

// Wait returns once the session is stopped, with Interrupted set.
func (s *session) Wait() (agent.Exit, error) {
	<-s.done
	return agent.Exit{Code: InterruptedCode, Interrupted: true}, nil
}

// Stop ends the session whatever the mode.
func (s *session) Stop(agent.StopMode) { s.cancel() }

func (s *session) ResumeToken() string { return "" }
