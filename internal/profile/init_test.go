package profile

import (
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func fixture(name string) string { return filepath.Join("testdata", "init", name) }

// loadDraft commits draft as the profile of a fresh repo and loads it.
func loadDraft(t *testing.T, draft []byte) *Profile {
	t.Helper()
	repo := newRepo(t, string(draft))
	p, err := Load(repo, "main", "demo", "")
	if err != nil {
		t.Fatalf("Load draft: %v\n%s", err, draft)
	}
	return p
}

func TestDraftLoads(t *testing.T) {
	cases := []struct {
		fixture   string
		build     string
		full      string
		changelog bool
		header    string
	}{
		{"cabal", "cabal build all", "cabal test all", true, "Detected build tool: cabal (from cabal.project)"},
		{"go", "go build ./...", "go test ./...", false, "Detected build tool: go (from go.mod)"},
		{"npm", "npm run build", "npm test", true, "Detected build tool: npm (from package.json)"},
		{"npm-nobuild", "", "npm test", false, "Detected build tool: npm"},
		{"cargo", "cargo build", "cargo test", false, "Detected build tool: cargo"},
		{"make", "make", "make test", false, "Detected build tool: make"},
		{"multi", "go build ./...", "go test ./...", false, "Also found: make."},
	}
	for _, c := range cases {
		t.Run(c.fixture, func(t *testing.T) {
			draft, err := Draft(fixture(c.fixture), "demo")
			if err != nil {
				t.Fatal(err)
			}
			if !strings.Contains(string(draft), c.header) {
				t.Errorf("draft lacks %q:\n%s", c.header, draft)
			}
			p := loadDraft(t, draft)
			if p.Build != c.build {
				t.Errorf("build = %q, want %q", p.Build, c.build)
			}
			if p.Test.Full != c.full {
				t.Errorf("test.full = %q, want %q", p.Test.Full, c.full)
			}
			if p.Test.Scoped != "" || len(p.Test.Scope) != 0 {
				t.Errorf("scoped/scope set in draft: %q %v", p.Test.Scoped, p.Test.Scope)
			}
			if p.Warm.Setup != "" || len(p.Warm.Copy) != 0 || len(p.Network) != 0 || len(p.Consumes) != 0 || len(p.Caches) != 0 {
				t.Errorf("placeholders not commented: %+v", p)
			}
			var want []OwnedFile
			if c.changelog {
				want = []OwnedFile{{Path: "CHANGELOG.md", Handler: HandlerChangelog, Heading: "Unreleased"}}
			}
			if !reflect.DeepEqual(p.OwnedFiles, want) {
				t.Errorf("owned_files = %+v, want %+v", p.OwnedFiles, want)
			}
			for _, placeholder := range []string{"# scope:", "# warm:", "# network:", "# consumes:", "owned_files:"} {
				if !strings.Contains(string(draft), placeholder) {
					t.Errorf("draft lacks %q", placeholder)
				}
			}
		})
	}
}

// Uncommenting the scope placeholder together with scoped gives a profile
// that still loads, so the example is usable as written.
func TestDraftScopePlaceholderLoads(t *testing.T) {
	draft, err := Draft(fixture("cabal"), "demo")
	if err != nil {
		t.Fatal(err)
	}
	var lines []string
	for _, line := range strings.Split(string(draft), "\n") {
		for _, prefix := range []string{"  # scoped:", "  # scope:", "  #   - paths:", "  #     targets:"} {
			if strings.HasPrefix(line, prefix) {
				line = "  " + strings.TrimPrefix(line, "  # ")
			}
		}
		lines = append(lines, line)
	}
	p := loadDraft(t, []byte(strings.Join(lines, "\n")))
	if p.Test.Scoped != "cabal test {targets}" || len(p.Test.Scope) != 1 {
		t.Errorf("scope placeholder: scoped %q, scope %+v", p.Test.Scoped, p.Test.Scope)
	}
}

func TestDraftCabalFileOnly(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "lib.cabal"), "name: lib\n")
	draft, err := Draft(dir, "")
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(draft), "(from lib.cabal)") {
		t.Errorf("draft:\n%s", draft)
	}
	// Empty name falls back to the directory's base name.
	if !strings.Contains(string(draft), "repos/"+filepath.Base(dir)+".yaml") {
		t.Errorf("default name not used:\n%s", draft)
	}
	loadDraft(t, draft)
}

func TestDraftNoBuildTool(t *testing.T) {
	_, err := Draft(fixture("none"), "demo")
	if !errors.Is(err, ErrNoBuildTool) {
		t.Fatalf("err = %v, want ErrNoBuildTool", err)
	}
	if _, err := Draft(filepath.Join(t.TempDir(), "missing"), "demo"); err == nil {
		t.Error("missing dir: no error")
	}
}

func TestDetectOrder(t *testing.T) {
	dir := t.TempDir()
	for _, f := range []string{"Makefile", "Cargo.toml", "package.json", "go.mod", "x.cabal"} {
		write(t, filepath.Join(dir, f), "{}\n")
	}
	got, err := Detect(dir)
	if err != nil {
		t.Fatal(err)
	}
	want := []string{ToolCabal, ToolGo, ToolNPM, ToolCargo, ToolMake}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("Detect = %v, want %v", got, want)
	}
}

func TestWriteDraft(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "go.mod"), "module x\n")
	path, err := WriteDraft(dir, "x")
	if err != nil {
		t.Fatal(err)
	}
	if path != filepath.Join(dir, FileName) {
		t.Errorf("path = %q", path)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	want, _ := Draft(dir, "x")
	if string(got) != string(want) {
		t.Errorf("written file differs from Draft")
	}
}

func TestWriteDraftRefusesExisting(t *testing.T) {
	dir := t.TempDir()
	write(t, filepath.Join(dir, "go.mod"), "module x\n")
	write(t, filepath.Join(dir, FileName), "mine\n")
	if _, err := WriteDraft(dir, "x"); !errors.Is(err, ErrProfileExists) {
		t.Fatalf("err = %v, want ErrProfileExists", err)
	}
	got, _ := os.ReadFile(filepath.Join(dir, FileName))
	if string(got) != "mine\n" {
		t.Errorf("existing file changed: %q", got)
	}

	// A dangling symlink counts as existing too.
	symlinkDir := t.TempDir()
	write(t, filepath.Join(symlinkDir, "go.mod"), "module x\n")
	if err := os.Symlink(filepath.Join(symlinkDir, "nowhere"), filepath.Join(symlinkDir, FileName)); err != nil {
		t.Fatal(err)
	}
	if _, err := WriteDraft(symlinkDir, "x"); !errors.Is(err, ErrProfileExists) {
		t.Fatalf("symlink: err = %v, want ErrProfileExists", err)
	}
	if _, err := os.Stat(filepath.Join(symlinkDir, "nowhere")); err == nil {
		t.Error("symlink target was created")
	}
}
