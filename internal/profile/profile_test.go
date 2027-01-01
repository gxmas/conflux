package profile

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

const repoYAML = `version: 1
build: "cabal build all"
test:
  full: "cabal test all"
  scoped: "cabal test {targets}"
  scope:
    - paths: ["src/Catalog/**", "test/Catalog/**"]
      targets: ["catalog-test"]
    - paths: ["src/Store/**"]
      targets: ["store-test", "catalog-test"]
merge_test: full
owned_files:
  - path: CHANGELOG.md
    handler: changelog
    heading: Unreleased
  - path: package-lock.json
    handler: regenerate
    command: "npm install --package-lock-only"
caches: ["~/.cabal/store"]
warm:
  copy: ["dist-newstyle"]
  setup: "cabal update"
network: ["hackage.haskell.org"]
consumes:
  pantry-lib: "printf 'packages: . {snapshot}\n' > cabal.project.local"
  other-lib: "echo other"
conventions: |
  Use the existing Error type for new failures.
`

// newRepo creates a git repo with one commit on main. When profile is not
// empty it is committed as .conflux.yaml.
func newRepo(t *testing.T, profile string) string {
	t.Helper()
	dir := t.TempDir()
	run := func(args ...string) {
		t.Helper()
		cmd := exec.Command("git", args...)
		cmd.Dir = dir
		cmd.Env = append(os.Environ(),
			"GIT_CONFIG_GLOBAL=/dev/null", "GIT_CONFIG_SYSTEM=/dev/null",
			"GIT_AUTHOR_NAME=t", "GIT_AUTHOR_EMAIL=t@example.com",
			"GIT_COMMITTER_NAME=t", "GIT_COMMITTER_EMAIL=t@example.com")
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	run("init", "-q", "-b", "main")
	write(t, filepath.Join(dir, "README"), "x\n")
	if profile != "" {
		write(t, filepath.Join(dir, FileName), profile)
	}
	run("add", "-A")
	run("commit", "-q", "-m", "init")
	return dir
}

func write(t *testing.T, p, content string) {
	t.Helper()
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func overrideDir(t *testing.T, name, content string) string {
	t.Helper()
	dir := t.TempDir()
	write(t, filepath.Join(dir, name+".yaml"), content)
	return dir
}

func TestLoadRepoProfileOnly(t *testing.T) {
	repo := newRepo(t, repoYAML)
	p, err := Load(repo, "main", "pantry", t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	if p.Version != 1 || p.Build != "cabal build all" || p.Test.Full != "cabal test all" ||
		p.Test.Scoped != "cabal test {targets}" || p.MergeTest != "full" {
		t.Errorf("scalars: %+v", p)
	}
	if len(p.Test.Scope) != 2 || p.Test.Scope[0].Targets[0] != "catalog-test" {
		t.Errorf("scope: %+v", p.Test.Scope)
	}
	want := []OwnedFile{
		{Path: "CHANGELOG.md", Handler: "changelog", Heading: "Unreleased"},
		{Path: "package-lock.json", Handler: "regenerate", Command: "npm install --package-lock-only"},
	}
	if !reflect.DeepEqual(p.OwnedFiles, want) {
		t.Errorf("owned files: %+v", p.OwnedFiles)
	}
	if !reflect.DeepEqual(p.Caches, []string{"~/.cabal/store"}) ||
		!reflect.DeepEqual(p.Warm.Copy, []string{"dist-newstyle"}) || p.Warm.Setup != "cabal update" ||
		!reflect.DeepEqual(p.Network, []string{"hackage.haskell.org"}) {
		t.Errorf("lists: %+v", p)
	}
	if len(p.Consumes) != 2 || !strings.Contains(p.Consumes["pantry-lib"], "{snapshot}") {
		t.Errorf("consumes: %v", p.Consumes)
	}
	if !strings.HasPrefix(p.Conventions, "Use the existing Error type") {
		t.Errorf("conventions: %q", p.Conventions)
	}
	if len(p.Hash) != 64 {
		t.Errorf("hash: %q", p.Hash)
	}
}

func TestLoadReadsBaseRefNotWorkingTree(t *testing.T) {
	repo := newRepo(t, repoYAML)
	write(t, filepath.Join(repo, FileName), "version: 1\ntest: {full: changed}\n")
	p, err := Load(repo, "main", "pantry", "")
	if err != nil {
		t.Fatal(err)
	}
	if p.Test.Full != "cabal test all" {
		t.Errorf("read the working tree, not main: %q", p.Test.Full)
	}
}

func TestLoadOverrideOnly(t *testing.T) {
	repo := newRepo(t, "")
	dir := overrideDir(t, "pantry", "version: 1\ntest:\n  full: \"go test ./...\"\n")
	p, err := Load(repo, "main", "pantry", dir)
	if err != nil {
		t.Fatal(err)
	}
	if p.Test.Full != "go test ./..." || p.MergeTest != "full" {
		t.Errorf("got %+v", p)
	}
}

func TestLoadOverrideWinsFieldByField(t *testing.T) {
	repo := newRepo(t, repoYAML)
	dir := overrideDir(t, "pantry", `test:
  full: "cabal test all --fast"
warm:
  setup: ""
network: []
consumes:
  pantry-lib: "echo override"
`)
	p, err := Load(repo, "main", "pantry", dir)
	if err != nil {
		t.Fatal(err)
	}
	// Set in the override.
	if p.Test.Full != "cabal test all --fast" {
		t.Errorf("test.full: %q", p.Test.Full)
	}
	if p.Warm.Setup != "" {
		t.Errorf("warm.setup: %q", p.Warm.Setup)
	}
	if len(p.Network) != 0 {
		t.Errorf("network: %v", p.Network)
	}
	if p.Consumes["pantry-lib"] != "echo override" {
		t.Errorf("consumes[pantry-lib]: %q", p.Consumes["pantry-lib"])
	}
	// Kept from the repo, including siblings inside test, warm and consumes.
	if p.Build != "cabal build all" || p.Test.Scoped != "cabal test {targets}" || len(p.Test.Scope) != 2 {
		t.Errorf("repo fields lost: %+v", p)
	}
	if !reflect.DeepEqual(p.Warm.Copy, []string{"dist-newstyle"}) {
		t.Errorf("warm.copy: %v", p.Warm.Copy)
	}
	if p.Consumes["other-lib"] != "echo other" {
		t.Errorf("consumes[other-lib]: %q", p.Consumes["other-lib"])
	}
	if len(p.OwnedFiles) != 2 {
		t.Errorf("owned files: %v", p.OwnedFiles)
	}

	repoOnly, err := Load(repo, "main", "pantry", "")
	if err != nil {
		t.Fatal(err)
	}
	if repoOnly.Hash == p.Hash {
		t.Error("hash ignores the override")
	}
}

func TestLoadNoProfile(t *testing.T) {
	repo := newRepo(t, "")
	_, err := Load(repo, "main", "pantry", t.TempDir())
	if !errors.Is(err, ErrNoProfile) {
		t.Fatalf("got %v, want ErrNoProfile", err)
	}
	if !strings.Contains(err.Error(), "pantry") {
		t.Errorf("error doesn't name the repo: %v", err)
	}
	if _, err := Load(repo, "main", "pantry", ""); !errors.Is(err, ErrNoProfile) {
		t.Errorf("no override dir: got %v", err)
	}
}

func TestLoadBadRef(t *testing.T) {
	repo := newRepo(t, repoYAML)
	_, err := Load(repo, "no-such-branch", "pantry", "")
	if err == nil || errors.Is(err, ErrNoProfile) {
		t.Fatalf("got %v, want a ref error", err)
	}
}

func TestLoadInvalid(t *testing.T) {
	cases := map[string]string{
		"version":       "version: 2\ntest: {full: x}\n",
		"test.full":     "version: 1\n",
		"unknown field": "version: 1\ntest: {full: x}\nbuidl: y\n",
		"test.scoped":   "version: 1\ntest:\n  full: x\n  scope:\n    - paths: [a]\n      targets: [b]\n",
		"bad glob":      "version: 1\ntest:\n  full: x\n  scoped: y\n  scope:\n    - paths: [\"src/[\"]\n      targets: [b]\n",
		"handler":       "version: 1\ntest: {full: x}\nowned_files:\n  - {path: a, handler: nope}\n",
		"command":       "version: 1\ntest: {full: x}\nowned_files:\n  - {path: a, handler: regenerate}\n",
		"targets":       "version: 1\ntest:\n  full: x\n  scoped: y\n  scope:\n    - paths: [a]\n",
		"not a map":     "- a\n",
		"merge_test":    "version: 1\ntest: {full: x}\nmerge_test: scoped\n",
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			repo := newRepo(t, body)
			_, err := Load(repo, "main", "pantry", "")
			if err == nil || errors.Is(err, ErrNoProfile) {
				t.Fatalf("got %v, want a validation error", err)
			}
		})
	}
}

func TestLoadOverrideFixesRepoProfile(t *testing.T) {
	repo := newRepo(t, "version: 1\n")
	dir := overrideDir(t, "pantry", "test: {full: make test}\n")
	p, err := Load(repo, "main", "pantry", dir)
	if err != nil {
		t.Fatal(err)
	}
	if p.Test.Full != "make test" {
		t.Errorf("test.full: %q", p.Test.Full)
	}
}

func TestScopedTargets(t *testing.T) {
	repo := newRepo(t, repoYAML)
	p, err := Load(repo, "main", "pantry", "")
	if err != nil {
		t.Fatal(err)
	}
	tests := []struct {
		name    string
		changed []string
		targets []string
		full    bool
	}{
		{"one mapped file", []string{"src/Catalog/Types.hs"}, []string{"catalog-test"}, false},
		{"mapped files, deduplicated in scope order",
			[]string{"src/Store/DB.hs", "test/Catalog/Spec.hs"}, []string{"catalog-test", "store-test"}, false},
		{"unmapped file means full", []string{"src/Catalog/Types.hs", "app/Main.hs"}, nil, true},
		{"owned files ignored", []string{"CHANGELOG.md", "package-lock.json", "src/Catalog/A.hs"}, []string{"catalog-test"}, false},
		{"only owned files", []string{"CHANGELOG.md"}, nil, false},
		{"leading ./ cleaned", []string{"./src/Catalog/A.hs"}, []string{"catalog-test"}, false},
		{"nothing changed", nil, nil, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			targets, full := p.ScopedTargets(tc.changed)
			if full != tc.full || !reflect.DeepEqual(targets, tc.targets) {
				t.Errorf("got (%v, %v), want (%v, %v)", targets, full, tc.targets, tc.full)
			}
		})
	}
}

func TestScopedTargetsNoScope(t *testing.T) {
	p := &Profile{}
	if _, full := p.ScopedTargets([]string{"a.go"}); !full {
		t.Error("no scope: want full")
	}
}

func TestIsOwned(t *testing.T) {
	p := &Profile{OwnedFiles: []OwnedFile{
		{Path: "CHANGELOG.md", Handler: HandlerChangelog},
		{Path: "docs/*.lock", Handler: HandlerUnion},
	}}
	for f, want := range map[string]bool{
		"CHANGELOG.md":     true,
		"./CHANGELOG.md":   true,
		"sub/CHANGELOG.md": false,
		"docs/a.lock":      true,
		"docs/x/a.lock":    false,
		"README.md":        false,
	} {
		if got := p.IsOwned(f); got != want {
			t.Errorf("IsOwned(%q) = %v, want %v", f, got, want)
		}
	}
}

func TestTestPaths(t *testing.T) {
	p, err := Load(newRepo(t, "version: 1\ntest:\n  full: \"true\"\n"), "main", "demo", "")
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(p.TestPaths, DefaultTestPaths) {
		t.Errorf("default test_paths %v, want %v", p.TestPaths, DefaultTestPaths)
	}
	for _, c := range []struct {
		changed []string
		want    bool
	}{
		{[]string{"test/Main.hs", "tests/a.txt", "pkg/x_test.go", "src/FooSpec.hs"}, true},
		{[]string{"tests/a.txt", "src/x.go"}, false},
		{nil, true},
	} {
		if got := p.OnlyTests(c.changed); got != c.want {
			t.Errorf("OnlyTests(%v) = %v, want %v", c.changed, got, c.want)
		}
	}

	p, err = Load(newRepo(t, "version: 1\ntest:\n  full: \"true\"\ntest_paths: [\"spec/**\"]\n"), "main", "demo", "")
	if err != nil {
		t.Fatal(err)
	}
	if !p.OnlyTests([]string{"spec/a.rb"}) || p.OnlyTests([]string{"tests/a.txt"}) {
		t.Errorf("test_paths %v not used", p.TestPaths)
	}
}

func TestFailedTests(t *testing.T) {
	output := []byte("--- FAIL: TestA\nok\n--- FAIL: TestB\n--- FAIL: TestA\n")
	for _, c := range []struct {
		regex string
		want  []string
	}{
		{`--- FAIL: (\w+)`, []string{"TestA", "TestB"}},
		{`Test\w+`, []string{"TestA", "TestB"}},
		{`FAILED (\w+)`, nil},
		{"", nil},
		{"(", nil},
	} {
		p := &Profile{FailedTestsRegex: c.regex}
		if got := p.FailedTests(output); !reflect.DeepEqual(got, c.want) {
			t.Errorf("FailedTests with %q = %v, want %v", c.regex, got, c.want)
		}
	}
}

func TestLoadRejectsBadRerunFields(t *testing.T) {
	repo := newRepo(t, "version: 1\ntest:\n  full: \"true\"\ntest_paths: [\"a[\"]\nfailed_tests_regex: \"(\"\n")
	_, err := Load(repo, "main", "demo", "")
	if err == nil || !strings.Contains(err.Error(), "test_paths") || !strings.Contains(err.Error(), "failed_tests_regex") {
		t.Errorf("err = %v, want test_paths and failed_tests_regex errors", err)
	}
}
