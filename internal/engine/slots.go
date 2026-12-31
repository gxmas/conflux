package engine

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"runtime"
	"sync"

	"github.com/gxmas/conflux/internal/config"
)

// Heavy-step slot commands, served on the engine socket.
const (
	// CmdSlotAcquire waits for a heavy-step slot: SlotAcquireArgs in,
	// SlotData out. The slot is held until "slot.release" or until the
	// connection that acquired it closes.
	CmdSlotAcquire = "slot.acquire"
	// CmdSlotRelease gives a slot back: SlotReleaseArgs in, no data out.
	CmdSlotRelease = "slot.release"
)

// Heavy-step classes, in the order they get scarce slots.
const (
	ClassMerge = "merge" // merge tests
	ClassCheck = "check" // the engine's checks
	ClassAgent = "agent" // agents' runs through conflux-run
)

// classRank orders the classes: a lower rank is granted first.
var classRank = map[string]int{ClassMerge: 0, ClassCheck: 1, ClassAgent: 2}

// SlotAcquireArgs are the arguments of "slot.acquire". RunID and Item may
// be empty; a request with an unknown run has priority 0.
type SlotAcquireArgs struct {
	Class string `json:"class"`
	RunID string `json:"run_id"`
	Item  string `json:"item"`
}

// SlotData is the reply to "slot.acquire".
type SlotData struct {
	Token string `json:"token"`
}

// SlotReleaseArgs are the arguments of "slot.release".
type SlotReleaseArgs struct {
	Token string `json:"token"`
}

// Environment variables the engine sets for every agent session, so
// conflux-run can name its run and item in "slot.acquire".
const (
	EnvRunID = "CONFLUX_RUN_ID"
	EnvItem  = "CONFLUX_ITEM"
)

// slotEnv returns the variables conflux-run reads besides CONFLUX_HOME.
func slotEnv(runID, item string) []string {
	return []string{EnvRunID + "=" + runID, EnvItem + "=" + item}
}

// MinHeavySlots is the smallest default number of heavy-step slots.
const MinHeavySlots = 1

// heavyCoresPerSlot is how many cores make one default heavy-step slot.
const heavyCoresPerSlot = 6

// HeavySlots returns the machine-wide heavy-step slots for c: the config's
// slots.heavy, else a sixth of the cores, at least MinHeavySlots.
func HeavySlots(c *config.Config) int {
	if c != nil && c.Slots.Heavy > 0 {
		return c.Slots.Heavy
	}
	return max(MinHeavySlots, runtime.NumCPU()/heavyCoresPerSlot)
}

// heavySlots hands out heavy-step slots. Its zero value is ready to use.
type heavySlots struct {
	mu     sync.Mutex
	limit  int // set from the config at each request; the latest wins
	used   int
	seq    int // request counter, for first come first served
	queue  []*slotWaiter
	tokens map[string]func() // RPC tokens -> release
}

// slotWaiter is a request waiting for a slot. granted is closed when the
// slot is handed to it.
type slotWaiter struct {
	rank, priority, seq int
	granted             chan struct{}
}

// before reports whether w is granted ahead of o: class first, then run
// priority (higher first), then request order.
func (w *slotWaiter) before(o *slotWaiter) bool {
	if w.rank != o.rank {
		return w.rank < o.rank
	}
	if w.priority != o.priority {
		return w.priority > o.priority
	}
	return w.seq < o.seq
}

// initHeavy registers the slot commands. New calls it.
func (e *Engine) initHeavy() {
	e.Handle(CmdSlotAcquire, e.handleSlotAcquire)
	e.Handle(CmdSlotRelease, e.handleSlotRelease)
}

// AcquireHeavy waits for a heavy-step slot for class (ClassMerge,
// ClassCheck or ClassAgent) on behalf of item of run runID, both of which
// may be empty. Scarce slots go to merges, then checks, then agents; within
// a class to the run with the higher unit priority, then to the earlier
// request. It returns an error for an unknown class, a config that can't be
// read, or when ctx ends before a slot is granted. The caller must call
// release once the step is over; calling it again does nothing.
func (e *Engine) AcquireHeavy(ctx context.Context, class, runID, item string) (release func(), err error) {
	rank, ok := classRank[class]
	if !ok {
		return nil, fmt.Errorf("unknown slot class %q (want %s, %s or %s)", class, ClassMerge, ClassCheck, ClassAgent)
	}
	cfg, err := e.loop.config()
	if err != nil {
		return nil, err
	}
	priority := 0
	if s, ok := e.Run(runID); ok {
		priority = s.Unit.Settings.Priority
	}

	h := &e.heavy
	h.mu.Lock()
	h.limit = HeavySlots(cfg)
	h.seq++
	w := &slotWaiter{rank: rank, priority: priority, seq: h.seq, granted: make(chan struct{})}
	h.queue = append(h.queue, w)
	h.grantLocked()
	h.mu.Unlock()

	var once sync.Once
	release = func() { once.Do(h.release) }
	select {
	case <-w.granted:
		e.log.Printf("heavy slot granted: class %s, run %q, item %q", class, runID, item)
		return release, nil
	case <-ctx.Done():
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if !h.dequeueLocked(w) {
		// Granted while ctx ended: give the slot back.
		h.freeLocked()
	}
	return nil, ctx.Err()
}

// release frees one slot and grants it to the next waiter.
func (h *heavySlots) release() {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.freeLocked()
}

// freeLocked frees one slot and grants it to the next waiter. h.mu must
// be held.
func (h *heavySlots) freeLocked() {
	h.used--
	h.grantLocked()
}

// grantLocked hands free slots to the best waiters. h.mu must be held.
func (h *heavySlots) grantLocked() {
	for h.used < h.limit && len(h.queue) > 0 {
		best := h.queue[0]
		for _, w := range h.queue[1:] {
			if w.before(best) {
				best = w
			}
		}
		h.dequeueLocked(best)
		h.used++
		close(best.granted)
	}
}

// dequeueLocked removes w from the queue and reports whether it was there.
// h.mu must be held.
func (h *heavySlots) dequeueLocked(w *slotWaiter) bool {
	for i, q := range h.queue {
		if q == w {
			h.queue = append(h.queue[:i], h.queue[i+1:]...)
			return true
		}
	}
	return false
}

// handleSlotAcquire serves "slot.acquire". The slot stays held after the
// reply and is released by "slot.release" or when ctx, the connection's
// context, ends.
func (e *Engine) handleSlotAcquire(ctx context.Context, raw json.RawMessage) (any, error) {
	var args SlotAcquireArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, fmt.Errorf("bad arguments: %w", err)
	}
	release, err := e.AcquireHeavy(ctx, args.Class, args.RunID, args.Item)
	if err != nil {
		return nil, err
	}
	token, err := newToken()
	if err != nil {
		release()
		return nil, err
	}
	h := &e.heavy
	h.mu.Lock()
	if h.tokens == nil {
		h.tokens = map[string]func(){}
	}
	h.tokens[token] = release
	h.mu.Unlock()
	go func() {
		<-ctx.Done()
		e.releaseToken(token)
	}()
	return SlotData{Token: token}, nil
}

// handleSlotRelease serves "slot.release".
func (e *Engine) handleSlotRelease(_ context.Context, raw json.RawMessage) (any, error) {
	var args SlotReleaseArgs
	if err := json.Unmarshal(raw, &args); err != nil {
		return nil, fmt.Errorf("bad arguments: %w", err)
	}
	if !e.releaseToken(args.Token) {
		return nil, errors.New("unknown slot token")
	}
	return nil, nil
}

// releaseToken releases the slot held under token and reports whether
// the token was held.
func (e *Engine) releaseToken(token string) bool {
	h := &e.heavy
	h.mu.Lock()
	release, ok := h.tokens[token]
	delete(h.tokens, token)
	h.mu.Unlock()
	if ok {
		release()
	}
	return ok
}

// tokenBytes is the number of random bytes in a slot token.
const tokenBytes = 16

func newToken() (string, error) {
	b := make([]byte, tokenBytes)
	if _, err := rand.Read(b); err != nil {
		return "", err
	}
	return hex.EncodeToString(b), nil
}
