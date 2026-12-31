package core

import (
	"fmt"
	"path/filepath"

	"github.com/gxmas/conflux/internal/eventlog"
	"github.com/gxmas/conflux/internal/model"
)

// File names inside a run's directory, per docs/design/AUTOMATE-WORK-LOCAL-DESIGN.md
// section "3. Saved state and the event log".
const (
	EventsFile   = "events.jsonl"
	SnapshotFile = "snapshot.json"
)

// Replay rebuilds the state of run runID of unit u by applying events, in
// order, to NewRun(runID, u). It stops at the first event Apply refuses.
func Replay(runID string, u *model.Unit, events []eventlog.Event) (*RunState, error) {
	s := NewRun(runID, u)
	if err := applyAll(s, events); err != nil {
		return nil, fmt.Errorf("replay %s: %w", runID, err)
	}
	return s, nil
}

func applyAll(s *RunState, events []eventlog.Event) error {
	for _, e := range events {
		if err := Apply(s, e); err != nil {
			return err
		}
	}
	return nil
}

// Restore rebuilds the state of the run whose directory is runDir: the run ID
// is the directory's base name, the log is runDir/events.jsonl and the cache
// is runDir/snapshot.json. It loads the snapshot and applies the events after
// its Seq. It falls back to a full replay of the log when the snapshot is
// missing, unreadable, written for another run or another shape of u (items,
// repos, dependencies, done flags), ahead of the log, or when an event after
// it does not apply. Either path yields the same state.
//
// Restore never writes: saving a fresh snapshot is up to the caller.
func Restore(runDir string, u *model.Unit) (*RunState, error) {
	runID := filepath.Base(runDir)
	events, err := eventlog.ReadAll(filepath.Join(runDir, EventsFile))
	if err != nil {
		return nil, fmt.Errorf("restore %s: %w", runID, err)
	}
	if s, ok := restoreFromSnapshot(filepath.Join(runDir, SnapshotFile), runID, u, events); ok {
		return s, nil
	}
	return Replay(runID, u, events)
}

// restoreFromSnapshot returns the state from the snapshot at path plus the
// events after it, or false when the snapshot can't be used.
func restoreFromSnapshot(path, runID string, u *model.Unit, events []eventlog.Event) (*RunState, bool) {
	f, err := readSnapshot(path)
	if err != nil {
		return nil, false
	}
	var lastLogSeq int64
	if n := len(events); n > 0 {
		lastLogSeq = events[n-1].Seq
	}
	if f.State.RunID != runID || f.UnitHash != unitHash(u) || f.Seq > lastLogSeq || !sameItems(f.State, u) {
		return nil, false
	}
	s := f.State
	s.Unit = u
	var rest []eventlog.Event
	for i, e := range events {
		if e.Seq > f.Seq {
			rest = events[i:]
			break
		}
	}
	if err := applyAll(s, rest); err != nil {
		return nil, false
	}
	return s, true
}

// sameItems reports whether s has a status for exactly the items of u.
func sameItems(s *RunState, u *model.Unit) bool {
	if len(s.Items) != len(u.Items) {
		return false
	}
	for id := range u.Items {
		if _, ok := s.Items[id]; !ok {
			return false
		}
	}
	return true
}
