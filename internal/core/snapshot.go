package core

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"github.com/gxmas/conflux/internal/model"
)

// snapshotVersion is the format of snapshot.json. A snapshot of another
// version is unreadable, and Restore replays the log instead.
const snapshotVersion = 1

// snapshotFile is the content of snapshot.json. State is the RunState with
// its Unit left out: the unit comes from its source when the run is
// restored. UnitHash identifies the shape of the unit the state was built
// for, so a snapshot of a unit that changed since is not used.
type snapshotFile struct {
	Version  int       `json:"version"`
	Seq      int64     `json:"seq"`
	UnitHash string    `json:"unit_hash"`
	State    *RunState `json:"state"`
}

// SaveSnapshot writes s, built from the events up to lastSeq, to path. The
// write is atomic: a temp file in the same directory, synced, then renamed
// over path. s.Unit is not saved.
func SaveSnapshot(path string, s *RunState, lastSeq int64) error {
	if s == nil {
		return errors.New("snapshot: nil state")
	}
	if lastSeq < 0 {
		return fmt.Errorf("snapshot: negative seq %d", lastSeq)
	}
	st := *s
	st.Unit = nil
	data, err := json.Marshal(snapshotFile{
		Version:  snapshotVersion,
		Seq:      lastSeq,
		UnitHash: unitHash(s.Unit),
		State:    &st,
	})
	if err != nil {
		return fmt.Errorf("snapshot: marshal: %w", err)
	}
	data = append(data, '\n')

	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("snapshot: %w", err)
	}
	tmpName := tmp.Name()
	ok := false
	defer func() {
		if !ok {
			tmp.Close()
			os.Remove(tmpName)
		}
	}()
	if _, err := tmp.Write(data); err != nil {
		return fmt.Errorf("snapshot: write: %w", err)
	}
	if err := tmp.Sync(); err != nil {
		return fmt.Errorf("snapshot: sync: %w", err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("snapshot: close: %w", err)
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("snapshot: rename: %w", err)
	}
	ok = true
	// Make the rename durable. A failure here leaves a valid file in place,
	// at worst the previous snapshot after a crash, which is still a cache.
	if d, err := os.Open(dir); err == nil {
		_ = d.Sync()
		d.Close()
	}
	return nil
}

// LoadSnapshot reads the snapshot at path. It returns the state and the Seq
// of the last event the state includes. The state's Unit is nil: the caller
// sets it before applying more events (Restore does this).
func LoadSnapshot(path string) (*RunState, int64, error) {
	f, err := readSnapshot(path)
	if err != nil {
		return nil, 0, err
	}
	return f.State, f.Seq, nil
}

func readSnapshot(path string) (*snapshotFile, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("snapshot: %w", err)
	}
	var f snapshotFile
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("snapshot %s: %w", path, err)
	}
	if f.Version != snapshotVersion {
		return nil, fmt.Errorf("snapshot %s: version %d, want %d", path, f.Version, snapshotVersion)
	}
	if f.Seq < 0 {
		return nil, fmt.Errorf("snapshot %s: negative seq %d", path, f.Seq)
	}
	s := f.State
	if s == nil || s.Items == nil {
		return nil, fmt.Errorf("snapshot %s: no state", path)
	}
	for id, st := range s.Items {
		if st == nil || st.State == "" {
			return nil, fmt.Errorf("snapshot %s: item %q has no state", path, id)
		}
	}
	for id, q := range s.Questions {
		if q == nil {
			return nil, fmt.Errorf("snapshot %s: question %q is empty", path, id)
		}
	}
	for id, p := range s.Proposals {
		if p == nil {
			return nil, fmt.Errorf("snapshot %s: proposal %q is empty", path, id)
		}
	}
	// Maps NewRun always creates; an older or hand-edited file may lack them.
	if s.Queue == nil {
		s.Queue = map[string][]string{}
	}
	if s.Questions == nil {
		s.Questions = map[string]*Question{}
	}
	if s.Merging == nil {
		s.Merging = map[string][]string{}
	}
	if s.Waived == nil {
		s.Waived = map[string]bool{}
	}
	if s.Proposals == nil {
		s.Proposals = map[string]*Proposal{}
	}
	s.Unit = nil
	return &f, nil
}

// unitHash is a hex sha256 of the parts of u that Apply and readiness read:
// each item's ID, repo, dependencies and done flag.
func unitHash(u *model.Unit) string {
	type shape struct {
		ID        string   `json:"id"`
		Repo      string   `json:"repo"`
		DependsOn []string `json:"depends_on"`
		Done      bool     `json:"done"`
	}
	var items []shape
	if u != nil {
		ids := make([]string, 0, len(u.Items))
		for id := range u.Items {
			ids = append(ids, id)
		}
		sort.Strings(ids)
		for _, id := range ids {
			it := u.Items[id]
			if it == nil {
				items = append(items, shape{ID: id})
				continue
			}
			deps := it.DependsOn
			if len(deps) == 0 {
				deps = nil // nil and empty mean the same
			}
			items = append(items, shape{ID: id, Repo: it.Repo, DependsOn: deps, Done: it.Done})
		}
	}
	b, _ := json.Marshal(items) // strings, slices and bools always marshal
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}
