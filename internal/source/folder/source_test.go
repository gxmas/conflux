package folder

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gxmas/conflux/internal/config"
)

const okItem = "---\nrepo: %s\n---\nDo it.\n\n## Acceptance\n\n- done\n"

// writeUnit writes a unit folder with UNIT.md front matter repos and items
// (id -> file content), and returns its path.
func writeUnit(t *testing.T, repos string, items map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	unit := "---\nstatus: ready\nrepos:\n" + repos + "---\nGoal.\n"
	if err := os.WriteFile(filepath.Join(dir, UnitFile), []byte(unit), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(dir, ItemsDir), 0o755); err != nil {
		t.Fatal(err)
	}
	for id, content := range items {
		if err := os.WriteFile(filepath.Join(dir, ItemsDir, id+".md"), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

func item(repo string) string { return strings.Replace(okItem, "%s", repo, 1) }

func TestLoadResolvesRemoteThroughConfig(t *testing.T) {
	clone := t.TempDir()
	cfgPath := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(cfgPath, []byte("clones:\n  example.com/acme/app: "+clone+"\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.LoadFile(cfgPath)
	if err != nil {
		t.Fatal(err)
	}
	dir := writeUnit(t,
		"  app: { remote: \"git@example.com:acme/app.git\", base: main }\n  site: { path: site }\n",
		map[string]string{"a": item("app"), "b": item("site")})
	if err := os.Mkdir(filepath.Join(dir, "site"), 0o755); err != nil {
		t.Fatal(err)
	}

	src := New(cfg)
	if src.Kind() != "folder" {
		t.Errorf("Kind = %q", src.Kind())
	}
	u, problems, err := src.Load(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 0 {
		t.Fatalf("problems: %v", problems)
	}
	if got := u.Repos["app"].Path; got != clone {
		t.Errorf("app path = %q, want %q", got, clone)
	}
	if got := u.Repos["app"].Remote; got != "git@example.com:acme/app.git" {
		t.Errorf("app remote changed to %q", got)
	}
	if got, want := u.Repos["site"].Path, filepath.Join(dir, "site"); got != want {
		t.Errorf("site path = %q, want %q (relative to the unit folder)", got, want)
	}
}

func TestLoadUnmappedRemoteIsProblem(t *testing.T) {
	dir := writeUnit(t,
		"  app: { remote: example.com/acme/app }\n  lib: { remote: example.com/acme/lib }\n",
		map[string]string{"a": item("app"), "b": item("lib")})
	clone := t.TempDir()
	cfg := &config.Config{Clones: map[string]string{"example.com/acme/lib": clone}}

	u, problems, err := New(cfg).Load(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(problems) != 1 {
		t.Fatalf("problems = %v, want one", problems)
	}
	p := problems[0]
	if p.Item != "" || p.Field != "repos.app" || !strings.Contains(p.Message, `"example.com/acme/app"`) || !strings.Contains(p.Message, "no clone") {
		t.Errorf("problem = %+v", p)
	}
	if u.Repos["lib"].Path != clone {
		t.Errorf("lib path = %q, want %q", u.Repos["lib"].Path, clone)
	}
	if u.Repos["app"].Path != "" {
		t.Errorf("unresolved app path = %q, want empty", u.Repos["app"].Path)
	}
}

func TestLoadNilConfigAndOtherProblems(t *testing.T) {
	// Unknown dependency (graph.Check), a missing directory, a bad remote,
	// and an unmapped remote with a nil config: all problems, sorted.
	dir := writeUnit(t,
		"  app: { path: /does/not/exist }\n  bad: { remote: acme/app }\n  lib: { remote: example.com/acme/lib }\n",
		map[string]string{"a": "---\nrepo: app\ndepends_on: [zz]\n---\n## Acceptance\nx\n"})
	_, problems, err := New(nil).Load(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, p := range problems {
		got = append(got, p.Item+"|"+p.Field)
	}
	want := []string{"|repos.app", "|repos.bad", "|repos.lib", "a|depends_on"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("problems = %v\nwant fields %v", problems, want)
	}
	if !strings.Contains(problems[0].Message, "does not exist") {
		t.Errorf("missing dir message = %q", problems[0].Message)
	}
	if !strings.Contains(problems[1].Message, "not a host/owner/repo") {
		t.Errorf("bad remote message = %q", problems[1].Message)
	}
}

func TestLoadErrors(t *testing.T) {
	src := New(&config.Config{})
	if _, _, err := src.Load(context.Background(), filepath.Join("testdata", "malformed-yaml")); err == nil {
		t.Error("malformed unit: no error")
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := src.Load(ctx, filepath.Join("testdata", "defaults")); err == nil {
		t.Error("cancelled context: no error")
	}
	if _, err := src.SpecHashes(ctx, filepath.Join("testdata", "defaults")); err == nil {
		t.Error("SpecHashes with cancelled context: no error")
	}
}

func TestSpecHashes(t *testing.T) {
	dir := writeUnit(t, "  app: { path: . }\n", map[string]string{"a": item("app"), "b": item("app")})
	src := New(nil)
	before, err := src.SpecHashes(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if len(before) != 2 || before["a"] == "" || before["a"] != before["b"] {
		t.Fatalf("hashes = %v", before)
	}
	if err := os.WriteFile(filepath.Join(dir, ItemsDir, "b.md"), []byte(item("app")+"more\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	after, err := src.SpecHashes(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if after["a"] != before["a"] || after["b"] == before["b"] {
		t.Errorf("before %v, after %v: only b should change", before, after)
	}
	u, _, err := src.Load(context.Background(), dir)
	if err != nil {
		t.Fatal(err)
	}
	if u.Items["b"].SpecHash != after["b"] {
		t.Error("SpecHashes and Load disagree")
	}
}
