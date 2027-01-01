package engine

import (
	"encoding/json"
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strconv"
	"strings"

	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/eventlog"
)

// Status is the output of `conflux status --json`. It is built from the
// files of each run (the event log and unit.json) and never needs the
// engine.
type Status struct {
	Runs []RunStatus `json:"runs"`
}

// RunStatus is one run. Error is set, and State is "unknown", when the run's
// files can't be read or replayed.
type RunStatus struct {
	RunID     string           `json:"run_id"`
	Unit      string           `json:"unit"`
	State     string           `json:"state"`
	Items     []ItemStatus     `json:"items"`
	Questions []QuestionStatus `json:"questions"`
	// SourceChanged lists the items whose spec in the unit folder changed
	// after the run started (from the last source.changed event). The
	// changes are not applied in this version.
	SourceChanged []string `json:"source_changed,omitempty"`
	Error         string   `json:"error,omitempty"`
}

// ItemStatus is one item of a run. Proposed is true for an item added
// during the run from an accepted proposal.
type ItemStatus struct {
	ID       string `json:"id"`
	Repo     string `json:"repo"`
	State    string `json:"state"`
	Attempt  int    `json:"attempt"`
	Worktree string `json:"worktree"`
	Proposed bool   `json:"proposed,omitempty"`
}

// QuestionStatus is one question of a run, answered or not.
type QuestionStatus struct {
	ID             string   `json:"id"`
	Item           string   `json:"item"`
	Text           string   `json:"text"`
	Options        []string `json:"options"`
	Recommendation string   `json:"recommendation"`
	Answered       bool     `json:"answered"`
	Answer         string   `json:"answer"`
}

// StateUnknown is the State of a run whose files can't be read.
const StateUnknown = "unknown"

// ReadStatus returns the status of every run in home, or of run runID only
// when it is not empty. A run that can't be read is listed with its Error;
// the error return is for an unreadable runs directory or an unknown runID.
func ReadStatus(home, runID string) (*Status, error) {
	ids, err := ListRuns(home)
	if err != nil {
		return nil, err
	}
	if runID != "" {
		if err := checkRun(home, runID, ids); err != nil {
			return nil, err
		}
		ids = []string{runID}
	}
	st := &Status{Runs: []RunStatus{}}
	for _, id := range ids {
		st.Runs = append(st.Runs, RunStatusOf(RunDir(home, id)))
	}
	return st, nil
}

// checkRun returns an error naming home's runs directory unless runID is
// one of ids, the runs of home (ListRuns).
func checkRun(home, runID string, ids []string) error {
	if !slices.Contains(ids, runID) {
		return fmt.Errorf("no run %q in %s", runID, filepath.Join(home, RunsDir))
	}
	return nil
}

// RunStatusOf reads the run in runDir: it replays the whole event log over
// the unit in unit.json. It never writes and ignores snapshot.json.
func RunStatusOf(runDir string) RunStatus {
	rs := RunStatus{
		RunID:     filepath.Base(runDir),
		State:     StateUnknown,
		Items:     []ItemStatus{},
		Questions: []QuestionStatus{},
	}
	events, err := eventlog.ReadAll(filepath.Join(runDir, core.EventsFile))
	if err != nil {
		rs.Error = err.Error()
		return rs
	}
	sawStart := false
	for _, e := range events {
		switch {
		case e.Type == core.EvRunStarted && !sawStart:
			sawStart = true
			var d core.RunStartedData
			if json.Unmarshal(e.Data, &d) == nil {
				rs.Unit = d.Unit
			}
		case e.Type == core.EvSourceChanged:
			var d core.SourceChangedData
			if json.Unmarshal(e.Data, &d) == nil {
				rs.SourceChanged = d.Items
			}
		}
	}
	if len(rs.SourceChanged) == 0 {
		rs.SourceChanged = nil
	}
	u, err := ReadUnit(runDir)
	if err != nil {
		rs.Error = err.Error()
		return rs
	}
	if rs.Unit == "" {
		rs.Unit = u.Name
	}
	s, err := core.Replay(rs.RunID, u, events)
	if err != nil {
		rs.Error = err.Error()
		return rs
	}
	rs.State = string(s.UnitState())

	ids := make([]string, 0, len(s.Items))
	for id := range s.Items {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	for _, id := range ids {
		it := s.Items[id]
		rs.Items = append(rs.Items, ItemStatus{
			ID:       id,
			Repo:     u.Items[id].Repo,
			State:    string(it.State),
			Attempt:  it.Attempt,
			Worktree: it.Worktree,
			Proposed: u.Items[id].Proposed,
		})
	}

	qids := make([]string, 0, len(s.Questions))
	for id := range s.Questions {
		qids = append(qids, id)
	}
	sort.Slice(qids, func(i, j int) bool { return questionLess(qids[i], qids[j]) })
	for _, id := range qids {
		q := s.Questions[id]
		opts := q.Options
		if opts == nil {
			opts = []string{}
		}
		rs.Questions = append(rs.Questions, QuestionStatus{
			ID:             id,
			Item:           q.Item,
			Text:           q.Text,
			Options:        opts,
			Recommendation: q.Recommendation,
			Answered:       q.Answered,
			Answer:         q.Answer,
		})
	}
	return rs
}

// questionLess orders question IDs like "Q-2" before "Q-10", and others by
// string.
func questionLess(a, b string) bool {
	na, oka := questionNum(a)
	nb, okb := questionNum(b)
	if oka && okb && na != nb {
		return na < nb
	}
	return a < b
}

func questionNum(id string) (int, bool) {
	rest, ok := strings.CutPrefix(id, "Q-")
	if !ok {
		return 0, false
	}
	n, err := strconv.Atoi(rest)
	return n, err == nil
}
