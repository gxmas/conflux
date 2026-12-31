package folder

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/gxmas/conflux/internal/config"
)

// pantryUnit is the Pantry 0.8 unit folder (experiment E3): the 14 issues
// of gxmas/pantry, see docs/experiments/e3-pantry-unit.md.
var pantryUnit = filepath.Join("..", "..", "..", "testdata", "units", "pantry-0.8")

func TestPantryUnitLoads(t *testing.T) {
	clone := t.TempDir()
	cfgPath := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(cfgPath, []byte("clones:\n  github.com/gxmas/pantry: "+clone+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.LoadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}

	u, problems, err := New(cfg).Load(context.Background(), pantryUnit)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 0 {
		t.Fatalf("problems: %v", problems)
	}
	if len(u.Items) != 14 {
		t.Errorf("%d items, want 14", len(u.Items))
	}
	if u.Status != "ready" || u.UnitBranch != "release-0.8" {
		t.Errorf("status %q, unit branch %q", u.Status, u.UnitBranch)
	}
	r := u.Repos["pantry"]
	if len(u.Repos) != 1 || r.Path != clone || r.Remote != "github.com/gxmas/pantry" || r.Base != "main" {
		t.Errorf("repos = %+v, want only pantry at %s, base main", u.Repos, clone)
	}

	// The table in docs/design/TRIAL-LOG.md "The work unit", with #6
	// depending on #11. The parent issues #4 and #5 are done: true with no
	// dependencies, as the trial never ran them as items.
	want := map[string][]string{
		"2":  {"10", "14"},
		"4":  nil,
		"5":  nil,
		"6":  {"11"},
		"7":  {"6", "13", "14", "15"},
		"8":  {"6"},
		"9":  {"6"},
		"10": {"6"},
		"11": nil,
		"12": nil,
		"13": {"12"},
		"14": {"12"},
		"15": {"12"},
		"16": {"11", "13"},
	}
	for id, it := range u.Items {
		parent := id == "4" || id == "5"
		if it.Done != parent {
			t.Errorf("item %s: done = %v, want %v", id, it.Done, parent)
		}
	}
	for id, deps := range want {
		it, ok := u.Items[id]
		if !ok {
			t.Errorf("item %s missing", id)
			continue
		}
		got := slices.Sorted(slices.Values(it.DependsOn))
		if !slices.Equal(got, slices.Sorted(slices.Values(deps))) {
			t.Errorf("item %s depends_on %v, want %v", id, got, deps)
		}
		if it.Repo != "pantry" || it.Title == "" {
			t.Errorf("item %s: repo %q, title %q", id, it.Repo, it.Title)
		}
	}
}
