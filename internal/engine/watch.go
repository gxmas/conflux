package engine

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/fsnotify/fsnotify"

	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/eventlog"
	"github.com/gxmas/conflux/internal/source/folder"
)

// The edit warning: while a run is going, the engine watches its unit
// folder. After each change it compares the items' spec hashes with the
// ones recorded in run.started and writes source.changed with the items
// that differ, when that list changed. Changes are not applied to the
// running unit in this version; status shows a warning.

// watchDebounce is how long the watcher waits after the last file event
// before it re-reads the unit folder, so one save (often several events)
// gives one check.
var watchDebounce = 100 * time.Millisecond

// AppendFunc writes one event to the log of run runID. The engine is the
// only writer of a run's log, so the code that holds a run's open
// eventlog.Log must set Engine.AppendEvent to write through it.
type AppendFunc func(runID, typ, repo, item string, data any) error

// watchState is the engine's set of unit-folder watchers, one per run.
type watchState struct {
	mu      sync.Mutex
	watches map[string]*unitWatch
	appMu   sync.Mutex // serializes appendOnce
}

type unitWatch struct {
	cancel context.CancelFunc
	done   chan struct{}
}

// appendEvent writes an event for run runID through AppendEvent, or, when
// that is not set, by opening the run's log for this one append. The
// fallback is only safe while nothing else holds the log open.
func (e *Engine) appendEvent(runID, typ string, data any) error {
	if e.AppendEvent != nil {
		return e.AppendEvent(runID, typ, "", "", data)
	}
	e.watch.appMu.Lock()
	defer e.watch.appMu.Unlock()
	l, err := eventlog.Open(filepath.Join(RunDir(e.home, runID), core.EventsFile))
	if err != nil {
		return err
	}
	_, err = l.Append(typ, "", "", data)
	if cerr := l.Close(); err == nil {
		err = cerr
	}
	return err
}

// watchUnit starts watching the unit folder of run runID, if it isn't
// watched already. It is called for each unfinished run restored at Open
// and must be called by the code that starts a run, after run.started is
// written. The watch ends at Close or unwatchUnit. Problems (no spec
// hashes in run.started, a missing folder) are logged and the run is not
// watched.
func (e *Engine) watchUnit(runID, unitFolder string) {
	e.watch.mu.Lock()
	defer e.watch.mu.Unlock()
	if e.watch.watches == nil {
		e.watch.watches = map[string]*unitWatch{}
	}
	if _, ok := e.watch.watches[runID]; ok {
		return
	}
	started, last, err := readWatchBaseline(RunDir(e.home, runID))
	if err != nil {
		e.log.Printf("run %s: unit folder not watched: %v", runID, err)
		return
	}
	w, err := fsnotify.NewWatcher()
	if err != nil {
		e.log.Printf("run %s: unit folder not watched: %v", runID, err)
		return
	}
	if err := w.Add(unitFolder); err != nil {
		w.Close()
		e.log.Printf("run %s: unit folder not watched: %v", runID, err)
		return
	}
	itemsDir := filepath.Join(unitFolder, folder.ItemsDir)
	w.Add(itemsDir) // may not exist yet; added when created

	ctx, cancel := context.WithCancel(context.Background())
	uw := &unitWatch{cancel: cancel, done: make(chan struct{})}
	e.watch.watches[runID] = uw
	go func() {
		defer close(uw.done)
		defer w.Close()
		check := func() {
			items, err := changedItems(ctx, unitFolder, started)
			if err != nil {
				if ctx.Err() == nil {
					e.log.Printf("run %s: read unit folder: %v", runID, err)
				}
				return
			}
			if last != nil && slices.Equal(items, *last) {
				return
			}
			if last == nil && len(items) == 0 {
				return
			}
			if err := e.appendEvent(runID, core.EvSourceChanged, core.SourceChangedData{Items: items}); err != nil {
				e.log.Printf("run %s: write %s: %v", runID, core.EvSourceChanged, err)
				return
			}
			last = &items
		}
		// Edits made while the engine was down.
		check()

		timer := time.NewTimer(time.Hour)
		timer.Stop()
		for {
			select {
			case <-ctx.Done():
				timer.Stop()
				return
			case ev, ok := <-w.Events:
				if !ok {
					return
				}
				if ev.Name == itemsDir && ev.Has(fsnotify.Create) {
					w.Add(itemsDir)
				}
				timer.Reset(watchDebounce)
			case err, ok := <-w.Errors:
				if !ok {
					return
				}
				e.log.Printf("run %s: watch unit folder: %v", runID, err)
			case <-timer.C:
				check()
			}
		}
	}()
}

// unwatchUnit stops watching the unit folder of run runID and waits for
// the watcher to end.
func (e *Engine) unwatchUnit(runID string) {
	e.watch.mu.Lock()
	uw := e.watch.watches[runID]
	delete(e.watch.watches, runID)
	e.watch.mu.Unlock()
	if uw != nil {
		uw.cancel()
		<-uw.done
	}
}

// stopWatches stops every unit-folder watcher.
func (e *Engine) stopWatches() {
	e.watch.mu.Lock()
	ids := make([]string, 0, len(e.watch.watches))
	for id := range e.watch.watches {
		ids = append(ids, id)
	}
	e.watch.mu.Unlock()
	for _, id := range ids {
		e.unwatchUnit(id)
	}
}

// watchedRuns returns the IDs of the runs whose unit folder is watched,
// sorted.
func (e *Engine) watchedRuns() []string {
	e.watch.mu.Lock()
	defer e.watch.mu.Unlock()
	ids := make([]string, 0, len(e.watch.watches))
	for id := range e.watch.watches {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// readWatchBaseline reads the spec hashes of run.started and the items of
// the last source.changed (nil when there is none) from the run's log.
func readWatchBaseline(runDir string) (map[string]string, *[]string, error) {
	events, err := eventlog.ReadAll(filepath.Join(runDir, core.EventsFile))
	if err != nil {
		return nil, nil, err
	}
	var started map[string]string
	var last *[]string
	for _, ev := range events {
		switch ev.Type {
		case core.EvRunStarted:
			var d core.RunStartedData
			if err := json.Unmarshal(ev.Data, &d); err != nil {
				return nil, nil, fmt.Errorf("run.started: %w", err)
			}
			started = d.SpecHashes
		case core.EvSourceChanged:
			var d core.SourceChangedData
			if json.Unmarshal(ev.Data, &d) == nil {
				items := d.Items
				if items == nil {
					items = []string{}
				}
				last = &items
			}
		}
	}
	if started == nil {
		return nil, nil, errors.New("run.started has no spec hashes")
	}
	return started, last, nil
}

// changedItems returns, sorted, the items of the unit folder whose spec
// hash differs from started, plus items added or removed since.
func changedItems(ctx context.Context, unitFolder string, started map[string]string) ([]string, error) {
	now, err := folder.New(nil).SpecHashes(ctx, unitFolder)
	if err != nil {
		return nil, err
	}
	items := []string{}
	for id, h := range now {
		if old, ok := started[id]; !ok || old != h {
			items = append(items, id)
		}
	}
	for id := range started {
		if _, ok := now[id]; !ok {
			items = append(items, id)
		}
	}
	sort.Strings(items)
	return items, nil
}
