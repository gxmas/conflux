// Package source defines how the engine reads work units, whatever holds
// them (a folder, a tracker). Implementations live in subpackages.
package source

import (
	"context"

	"github.com/gxmas/conflux/internal/graph"
	"github.com/gxmas/conflux/internal/model"
)

// Source reads units from one kind of place.
type Source interface {
	// Kind names the source, for example "folder".
	Kind() string

	// Load reads the unit identified by key and checks it. Each repo's
	// RepoRef.Path is set to the absolute local directory to work in (a
	// remote is resolved to its clone through the engine config). Problems
	// that stop the unit from starting, including the graph's and an
	// unresolved repo, come back as problems with the unit, sorted by item,
	// field, then message; err is for a unit that can't be read at all.
	Load(ctx context.Context, key string) (*model.Unit, []graph.Problem, error)

	// SpecHashes maps each item ID of the unit to the hash of its spec, so
	// a caller can tell which items were edited.
	SpecHashes(ctx context.Context, key string) (map[string]string, error)
}
