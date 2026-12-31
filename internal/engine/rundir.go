package engine

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/model"
)

// Layout of the Conflux home, per docs/design/AUTOMATE-WORK-LOCAL-DESIGN.md
// section "3. Saved state and the event log".
const (
	LockFile = "engine.lock"
	RunsDir  = "runs"
	// UnitFile, in a run's directory, is the unit as it was when the run
	// started, as JSON. The event log has no item graph, and changes to the
	// source are not applied to a running unit in this version, so status
	// and restore read the graph from here. Whoever starts a run writes it
	// with WriteUnit before the first event.
	UnitFile = "unit.json"
)

// RunDir returns the directory of run runID in home.
func RunDir(home, runID string) string {
	return filepath.Join(home, RunsDir, runID)
}

// ListRuns returns the IDs of the runs in home, sorted: the directories
// under home/runs that hold an event log. A missing runs directory is no
// runs.
func ListRuns(home string) ([]string, error) {
	entries, err := os.ReadDir(filepath.Join(home, RunsDir))
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var ids []string
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		if fi, err := os.Stat(filepath.Join(home, RunsDir, e.Name(), core.EventsFile)); err == nil && fi.Mode().IsRegular() {
			ids = append(ids, e.Name())
		}
	}
	sort.Strings(ids)
	return ids, nil
}

// WriteUnit saves u as runDir/unit.json, creating runDir if needed.
func WriteUnit(runDir string, u *model.Unit) error {
	data, err := json.MarshalIndent(u, "", "  ")
	if err != nil {
		return fmt.Errorf("unit file: %w", err)
	}
	if err := os.MkdirAll(runDir, 0o700); err != nil {
		return fmt.Errorf("unit file: %w", err)
	}
	return os.WriteFile(filepath.Join(runDir, UnitFile), append(data, '\n'), 0o600)
}

// ReadUnit loads runDir/unit.json.
func ReadUnit(runDir string) (*model.Unit, error) {
	path := filepath.Join(runDir, UnitFile)
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("unit file: %w", err)
	}
	var u model.Unit
	if err := json.Unmarshal(data, &u); err != nil {
		return nil, fmt.Errorf("unit file %s: %w", path, err)
	}
	if u.Items == nil {
		u.Items = map[string]*model.Item{}
	}
	for id, it := range u.Items {
		if it == nil {
			return nil, fmt.Errorf("unit file %s: item %q is empty", path, id)
		}
		if it.ID == "" {
			it.ID = id
		}
	}
	return &u, nil
}
