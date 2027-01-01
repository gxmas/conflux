// Package model holds the types of a work unit, independent of where the
// unit comes from (a folder, a tracker).
package model

import "time"

// RepoRef names one repo of a unit, by local Path or by Remote.
type RepoRef struct {
	Name   string // key in the unit's repos map
	Path   string // local path as written; not expanded or checked here
	Remote string // remote URL; mapped to a local clone by the engine's config
	Base   string // base branch for the unit branch
}

// Budgets are the unit's limits. Zero values mean "use the engine default".
type Budgets struct {
	Attempts    int
	AttemptTime time.Duration
	CostUSD     float64
}

// Settings override engine defaults for one unit. Pointer fields are nil
// when the unit doesn't set them, so the engine default applies.
type Settings struct {
	OutsideActions  bool
	AutoAddProposed bool
	MaxAgents       int
	Priority        int
	Verifier        *bool
	Batching        *bool
	FinalCheck      string
	Budgets         Budgets
}

// Item is one unit of work: it belongs to one repo and can depend on items
// in any repo of the unit.
type Item struct {
	ID         string
	Repo       string
	Title      string
	Spec       string // free Markdown; must hold an "## Acceptance" section
	SpecHash   string // hex sha256 of the item's source bytes
	DependsOn  []string
	Touches    []string
	Checks     []string
	SerialWith []string
	Done       bool // done outside the unit
	// Proposed marks an item added during a run from an accepted proposal.
	// A run's state gives it a status only when item.added is applied.
	Proposed bool
}

// Unit is a graph of items across one or more repos.
type Unit struct {
	Key        string // stable identity of the unit within its source
	Name       string
	Status     string // "draft" or "ready"
	Goal       string
	UnitBranch string
	Repos      map[string]RepoRef
	Settings   Settings
	Items      map[string]*Item
}
