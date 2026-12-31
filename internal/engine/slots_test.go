package engine_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/gxmas/conflux/internal/config"
	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/engine"
	"github.com/gxmas/conflux/internal/eventlog"
	"github.com/gxmas/conflux/internal/model"
	"github.com/gxmas/conflux/internal/rpc"
)

// settle gives a goroutine started just before time to queue its request.
const settle = 50 * time.Millisecond

// grantTimeout bounds every wait for a slot in these tests.
const grantTimeout = 5 * time.Second

func heavyEngine(t *testing.T, heavy int) *engine.Engine {
	t.Helper()
	e := engine.New(shortHome(t), nil)
	cfg := &config.Config{}
	cfg.Slots.Heavy = heavy
	e.SetConfig(cfg)
	return e
}

func mustAcquire(t *testing.T, e *engine.Engine, class, runID string) func() {
	t.Helper()
	release, err := e.AcquireHeavy(context.Background(), class, runID, "")
	if err != nil {
		t.Fatal(err)
	}
	return release
}

// queue starts a request for class in the background and lets it queue. Its
// name is sent on granted once the slot is handed to it; the slot is then
// released.
func queue(t *testing.T, e *engine.Engine, name, class, runID string, granted chan<- string) {
	t.Helper()
	go func() {
		release, err := e.AcquireHeavy(context.Background(), class, runID, "")
		if err != nil {
			t.Error(err)
			return
		}
		granted <- name
		release()
	}()
	time.Sleep(settle)
}

func expectGrants(t *testing.T, granted <-chan string, want ...string) {
	t.Helper()
	for _, w := range want {
		select {
		case got := <-granted:
			if got != w {
				t.Fatalf("granted %s, want %s", got, w)
			}
		case <-time.After(grantTimeout):
			t.Fatalf("%s was never granted", w)
		}
	}
}

func TestHeavySlotsDefault(t *testing.T) {
	if got := engine.HeavySlots(nil); got < engine.MinHeavySlots {
		t.Errorf("HeavySlots(nil) = %d, want at least %d", got, engine.MinHeavySlots)
	}
	cfg := &config.Config{}
	cfg.Slots.Heavy = 3
	if got := engine.HeavySlots(cfg); got != 3 {
		t.Errorf("HeavySlots(heavy: 3) = %d", got)
	}
}

func TestHeavyMergeBeforeCheckBeforeAgent(t *testing.T) {
	e := heavyEngine(t, 1)
	release := mustAcquire(t, e, engine.ClassAgent, "")
	granted := make(chan string, 4)
	queue(t, e, "agent1", engine.ClassAgent, "", granted)
	queue(t, e, "check", engine.ClassCheck, "", granted)
	queue(t, e, "agent2", engine.ClassAgent, "", granted)
	queue(t, e, "merge", engine.ClassMerge, "", granted)
	select {
	case g := <-granted:
		t.Fatalf("%s granted while the only slot is held", g)
	default:
	}
	release()
	release() // a second call does nothing
	expectGrants(t, granted, "merge", "check", "agent1", "agent2")
}

func TestHeavyRunPriorityWithinClass(t *testing.T) {
	home := shortHome(t)
	writePriorityRun(t, home, "urgent-20261231-0001", 5)
	e := engine.New(home, nil)
	cfg := &config.Config{}
	cfg.Slots.Heavy = 1
	e.SetConfig(cfg)
	t.Cleanup(serve(t, e))

	release := mustAcquire(t, e, engine.ClassAgent, "")
	granted := make(chan string, 3)
	queue(t, e, "plain", engine.ClassAgent, "", granted)
	queue(t, e, "urgent", engine.ClassAgent, "urgent-20261231-0001", granted)
	queue(t, e, "merge", engine.ClassMerge, "", granted)
	release()
	expectGrants(t, granted, "merge", "urgent", "plain")
}

// writePriorityRun creates a started run of a one-item unit with the given
// priority, for Open to restore.
func writePriorityRun(t *testing.T, home, runID string, priority int) {
	t.Helper()
	dir := engine.RunDir(home, runID)
	u := &model.Unit{
		Key:      "/units/urgent",
		Name:     "urgent",
		Settings: model.Settings{Priority: priority},
		Items:    map[string]*model.Item{"a": {ID: "a", Repo: "app"}},
	}
	if err := engine.WriteUnit(dir, u); err != nil {
		t.Fatal(err)
	}
	log, err := eventlog.Open(filepath.Join(dir, core.EventsFile))
	if err != nil {
		t.Fatal(err)
	}
	defer log.Close()
	if _, err := log.Append(core.EvRunStarted, "", "", core.RunStartedData{Unit: "urgent"}); err != nil {
		t.Fatal(err)
	}
}

func TestHeavyCancelledWaiterGivesUp(t *testing.T) {
	e := heavyEngine(t, 1)
	release := mustAcquire(t, e, engine.ClassMerge, "")
	ctx, cancel := context.WithTimeout(context.Background(), settle)
	defer cancel()
	if _, err := e.AcquireHeavy(ctx, engine.ClassAgent, "", ""); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("err = %v, want deadline exceeded", err)
	}
	release()
	// The cancelled request left no trace: the slot is free.
	mustAcquire(t, e, engine.ClassAgent, "")()
}

func TestHeavyUnknownClass(t *testing.T) {
	e := heavyEngine(t, 1)
	if _, err := e.AcquireHeavy(context.Background(), "build", "", ""); err == nil {
		t.Fatal("unknown class accepted")
	}
}

func TestSlotRPCReleasedOnRequestAndOnDisconnect(t *testing.T) {
	e := heavyEngine(t, 1)
	t.Cleanup(serve(t, e))
	dial := func() *rpc.Client {
		c, err := rpc.Dial(e.Home(), false)
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	acquire := func(c *rpc.Client) string {
		var d engine.SlotData
		if err := c.Call(engine.CmdSlotAcquire, engine.SlotAcquireArgs{Class: engine.ClassAgent}, &d); err != nil {
			t.Fatal(err)
		}
		if d.Token == "" {
			t.Fatal("no token")
		}
		return d.Token
	}

	// Released by slot.release; the token is spent afterwards.
	c := dial()
	defer c.Close()
	token := acquire(c)
	if err := c.Call(engine.CmdSlotRelease, engine.SlotReleaseArgs{Token: token}, nil); err != nil {
		t.Fatal(err)
	}
	if err := c.Call(engine.CmdSlotRelease, engine.SlotReleaseArgs{Token: token}, nil); err == nil {
		t.Error("second release of a token accepted")
	}

	// Released when the connection that holds it closes.
	holder := dial()
	acquire(holder)
	ctx, cancel := context.WithTimeout(context.Background(), grantTimeout)
	defer cancel()
	got := make(chan error, 1)
	go func() {
		release, err := e.AcquireHeavy(ctx, engine.ClassAgent, "", "")
		if err == nil {
			release()
		}
		got <- err
	}()
	time.Sleep(settle)
	holder.Close()
	if err := <-got; err != nil {
		t.Fatalf("slot not freed by the disconnect: %v", err)
	}
}
