package folder

import (
	"crypto/sha256"
	"encoding/hex"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/gxmas/conflux/internal/model"
)

func boolPtr(b bool) *bool { return &b }

func fileHash(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func absDir(t *testing.T, name string) string {
	t.Helper()
	abs, err := filepath.Abs(filepath.Join("testdata", name))
	if err != nil {
		t.Fatal(err)
	}
	return abs
}

func TestParseUnit(t *testing.T) {
	twoRepo := absDir(t, "two-repo")
	defaults := absDir(t, "defaults")

	tests := []struct {
		name    string
		dir     string
		want    *model.Unit
		wantErr []string // substrings the error must hold
	}{
		{
			name: "valid two-repo unit",
			dir:  "two-repo",
			want: &model.Unit{
				Key:        twoRepo,
				Name:       "two-repo",
				Status:     "ready",
				Goal:       "Ship Pantry 0.8 and its site.",
				UnitBranch: "release-0.8",
				Repos: map[string]model.RepoRef{
					"pantry": {Name: "pantry", Remote: "github.com/gxmas/pantry", Base: "main"},
					"site":   {Name: "site", Path: "~/src/pantry-site", Base: "develop"},
				},
				Settings: model.Settings{
					OutsideActions:  true,
					AutoAddProposed: true,
					MaxAgents:       4,
					Priority:        2,
					Verifier:        boolPtr(false),
					Batching:        boolPtr(true),
					FinalCheck:      "make e2e",
					Budgets:         model.Budgets{Attempts: 5, AttemptTime: 45 * time.Minute, CostUSD: 12.5},
				},
				Items: map[string]*model.Item{
					"warnings": {
						ID:       "warnings",
						Repo:     "pantry",
						Title:    "Warnings for expiring food",
						Spec:     "## Goal\nWarn before food expires.\n\n## Acceptance\nA warning shows three days before expiry.",
						SpecHash: fileHash(t, filepath.Join(twoRepo, "items", "warnings.md")),
						Touches:  []string{"src/Warnings/**"},
						Checks:   []string{"cabal test warnings"},
					},
					"catalog": {
						ID:         "catalog",
						Repo:       "site",
						Title:      "Catalog page",
						Spec:       "## Goal\nList the catalog on the site.\n\n## Acceptance\nThe page lists every item.",
						SpecHash:   fileHash(t, filepath.Join(twoRepo, "items", "catalog.md")),
						DependsOn:  []string{"warnings"},
						Touches:    []string{"src/Catalog/**", "docs/catalog.md"},
						Checks:     []string{"npm test", "npm run lint"},
						SerialWith: []string{"warnings"},
						Done:       true,
					},
				},
			},
		},
		{
			name: "defaults applied",
			dir:  "defaults",
			want: &model.Unit{
				Key:        defaults,
				Name:       "defaults",
				Status:     "draft",
				Goal:       "Just a goal.",
				UnitBranch: "conflux/defaults",
				Repos:      map[string]model.RepoRef{"r": {Name: "r", Path: "/tmp/r"}},
				Items: map[string]*model.Item{
					"only": {
						ID:       "only",
						Repo:     "r",
						Spec:     "## Acceptance\nIt works.",
						SpecHash: fileHash(t, filepath.Join(defaults, "items", "only.md")),
					},
				},
			},
		},
		{name: "missing UNIT.md", dir: "missing-unit", wantErr: []string{"missing-unit", "no UNIT.md"}},
		{name: "missing folder", dir: "does-not-exist", wantErr: []string{"no UNIT.md"}},
		{name: "malformed YAML", dir: "malformed-yaml", wantErr: []string{filepath.Join("malformed-yaml", "UNIT.md"), "front matter"}},
		{name: "unknown item key", dir: "unknown-key", wantErr: []string{filepath.Join("unknown-key", "items", "a.md") + ":3:", `unknown front matter key "owner"`}},
		{name: "unknown settings key", dir: "unknown-setting", wantErr: []string{filepath.Join("unknown-setting", "UNIT.md") + ":6:", `unknown front matter key "max_agent"`}},
		{name: "no front matter", dir: "no-front-matter", wantErr: []string{"UNIT.md", "no front matter"}},
		{name: "unclosed front matter", dir: "unclosed-front-matter", wantErr: []string{"UNIT.md", "not closed"}},
		{name: "bad duration", dir: "bad-duration", wantErr: []string{"UNIT.md", "attempt_time"}},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ParseUnit(filepath.Join("testdata", tc.dir))
			if tc.wantErr != nil {
				if err == nil {
					t.Fatalf("ParseUnit: want error, got unit %+v", got)
				}
				for _, s := range tc.wantErr {
					if !strings.Contains(err.Error(), s) {
						t.Errorf("error %q does not contain %q", err, s)
					}
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseUnit: %v", err)
			}
			if !reflect.DeepEqual(got.Items, tc.want.Items) {
				for id, it := range got.Items {
					t.Logf("got item %s: %+v", id, *it)
				}
				t.Errorf("items differ")
			}
			got.Items, tc.want.Items = nil, nil
			if !reflect.DeepEqual(got, tc.want) {
				t.Errorf("got  %+v\nwant %+v", got, tc.want)
			}
		})
	}
}

// TestParseUnitReadOnly parses a copy of a unit folder whose files and
// folders are read-only, and checks nothing in it changed.
func TestParseUnitReadOnly(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "unit")
	if err := os.CopyFS(dir, os.DirFS(filepath.Join("testdata", "two-repo"))); err != nil {
		t.Fatal(err)
	}
	before := snapshot(t, dir)
	var paths []string
	filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		paths = append(paths, p)
		return err
	})
	for i := len(paths) - 1; i >= 0; i-- {
		mode := os.FileMode(0o444)
		if fi, _ := os.Stat(paths[i]); fi.IsDir() {
			mode = 0o555
		}
		os.Chmod(paths[i], mode)
	}
	t.Cleanup(func() {
		for _, p := range paths {
			os.Chmod(p, 0o755)
		}
	})

	if _, err := ParseUnit(dir); err != nil {
		t.Fatalf("ParseUnit on a read-only folder: %v", err)
	}
	if after := snapshot(t, dir); !reflect.DeepEqual(before, after) {
		t.Errorf("folder changed:\nbefore %v\nafter  %v", before, after)
	}
}

func snapshot(t *testing.T, dir string) map[string]string {
	t.Helper()
	out := map[string]string{}
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		fi, err := d.Info()
		if err != nil {
			return err
		}
		out[p] = fileHash(t, p) + " " + fi.ModTime().String()
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

// TestFormatItemRoundTrip: an item written by FormatItem reads back the
// same through ParseItem, its ID from the file name.
func TestFormatItemRoundTrip(t *testing.T) {
	want := &model.Item{
		ID:        "add-cache",
		Repo:      "app",
		Title:     "Add a cache",
		Spec:      "Cache reads.\n\n## Acceptance\n\n- reads hit the cache",
		DependsOn: []string{"a", "b"},
		Checks:    []string{"go test ./cache"},
	}
	data, err := FormatItem(want)
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), want.ID+".md")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	got, err := ParseItem(path)
	if err != nil {
		t.Fatal(err)
	}
	got.SpecHash = ""
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ParseItem = %+v, want %+v\nfile:\n%s", got, want, data)
	}
}
