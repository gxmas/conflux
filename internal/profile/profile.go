// Package profile loads a repo's Conflux profile (.conflux.yaml) and works
// out which tests cover a set of changed files.
//
// The profile is read from the repo's base branch, so items that change it
// don't affect their own run. A user override at
// <overrideDir>/<repoName>.yaml wins over the repo file field by field.
// See docs/design/AUTOMATE-WORK-LOCAL-DESIGN.md, section "8. Repo profile".
package profile

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/bmatcuk/doublestar/v4"
	"gopkg.in/yaml.v3"
)

// FileName is the profile's name at the repo root.
const FileName = ".conflux.yaml"

// ErrNoProfile is returned by Load when neither the repo profile nor the
// override exists.
var ErrNoProfile = errors.New("no repo profile")

// Owned-file handlers.
const (
	HandlerChangelog  = "changelog"
	HandlerUnion      = "union"
	HandlerRegenerate = "regenerate"
	HandlerCommand    = "command"
)

// Values of MergeTest with a fixed meaning; any other value is a command.
const (
	MergeTestFull   = "full"
	MergeTestScoped = "scoped"
)

// DefaultTestPaths is test_paths when the profile doesn't set it.
var DefaultTestPaths = []string{"test/**", "tests/**", "**/*_test.*", "**/*Spec.hs"}

// OwnedFile is a file the integrator owns: item changes to it are dropped
// and the handler applies the item's entries instead.
type OwnedFile struct {
	Path    string `yaml:"path"`
	Handler string `yaml:"handler"` // changelog | union | regenerate | command
	Heading string `yaml:"heading"`
	Command string `yaml:"command"`
}

// Scope maps file globs (doublestar syntax) to the test targets that cover
// them.
type Scope struct {
	Paths   []string `yaml:"paths"`
	Targets []string `yaml:"targets"`
}

// Profile is a repo profile after the override is applied.
type Profile struct {
	Version int    `yaml:"version"`
	Build   string `yaml:"build"`
	Test    struct {
		Full   string  `yaml:"full"`
		Scoped string  `yaml:"scoped"`
		Scope  []Scope `yaml:"scope"`
	} `yaml:"test"`
	MergeTest string `yaml:"merge_test"`
	// TestPaths are the globs (doublestar syntax) of test files: an item
	// back after a failed merge test whose fix changes only these reruns
	// only the failed and scoped tests.
	TestPaths []string `yaml:"test_paths"`
	// FailedTestsRegex finds the names of failed tests in a merge test's
	// output: its first group, or the whole match when it has none. Empty
	// means failed tests can't be told, so the full merge test reruns.
	FailedTestsRegex string      `yaml:"failed_tests_regex"`
	OwnedFiles       []OwnedFile `yaml:"owned_files"`
	Caches           []string    `yaml:"caches"`
	Warm             struct {
		Copy  []string `yaml:"copy"`
		Setup string   `yaml:"setup"`
	} `yaml:"warm"`
	Network     []string          `yaml:"network"`
	Consumes    map[string]string `yaml:"consumes"`
	Conventions string            `yaml:"conventions"`

	// Hash identifies the sources the profile was built from (sha256, hex),
	// for the run log. It is not read from YAML.
	Hash string `yaml:"-"`
}

// rawProfile mirrors Profile with pointers so a field absent from a file can
// be told apart from one set to its zero value.
type rawProfile struct {
	Version          *int               `yaml:"version"`
	Build            *string            `yaml:"build"`
	Test             *rawTest           `yaml:"test"`
	MergeTest        *string            `yaml:"merge_test"`
	TestPaths        *[]string          `yaml:"test_paths"`
	FailedTestsRegex *string            `yaml:"failed_tests_regex"`
	OwnedFiles       *[]OwnedFile       `yaml:"owned_files"`
	Caches           *[]string          `yaml:"caches"`
	Warm             *rawWarm           `yaml:"warm"`
	Network          *[]string          `yaml:"network"`
	Consumes         *map[string]string `yaml:"consumes"`
	Conventions      *string            `yaml:"conventions"`
}

type rawTest struct {
	Full   *string  `yaml:"full"`
	Scoped *string  `yaml:"scoped"`
	Scope  *[]Scope `yaml:"scope"`
}

type rawWarm struct {
	Copy  *[]string `yaml:"copy"`
	Setup *string   `yaml:"setup"`
}

// Load reads FileName from baseRef in the git repo at repoDir and the
// override at <overrideDir>/<repoName>.yaml, applies the override field by
// field, and validates the result. An empty overrideDir means no override.
// It returns ErrNoProfile when neither file exists.
//
// Field by field means: each top-level field, and each field of test and
// warm, set in the override replaces the repo's value. Lists are replaced
// whole. consumes is merged by key, the override winning.
func Load(repoDir, baseRef, repoName, overrideDir string) (*Profile, error) {
	repoData, repoFound, err := readFromRef(repoDir, baseRef)
	if err != nil {
		return nil, err
	}
	var overridePath string
	var overrideData []byte
	overrideFound := false
	if overrideDir != "" {
		if repoName == "" {
			return nil, errors.New("profile: repo name is empty")
		}
		overridePath = filepath.Join(overrideDir, repoName+".yaml")
		overrideData, err = os.ReadFile(overridePath)
		switch {
		case err == nil:
			overrideFound = true
		case errors.Is(err, fs.ErrNotExist):
		default:
			return nil, fmt.Errorf("profile: read override: %w", err)
		}
	}
	if !repoFound && !overrideFound {
		return nil, fmt.Errorf("%w for %s: no %s on %s and no override at %s",
			ErrNoProfile, repoLabel(repoName, repoDir), FileName, baseRef, overrideLabel(overridePath))
	}

	var merged rawProfile
	if repoFound {
		r, err := parse(repoData)
		if err != nil {
			return nil, fmt.Errorf("profile: %s on %s: %w", FileName, baseRef, err)
		}
		merged = r
	}
	if overrideFound {
		o, err := parse(overrideData)
		if err != nil {
			return nil, fmt.Errorf("profile: override %s: %w", overridePath, err)
		}
		merged = overlay(merged, o)
	}

	p := merged.resolve()
	if err := p.validate(); err != nil {
		return nil, fmt.Errorf("profile for %s: %w", repoLabel(repoName, repoDir), err)
	}
	p.Hash = hashSources(repoFound, repoData, overrideFound, overrideData)
	return p, nil
}

// ScopedTargets returns the test targets that cover the changed files
// (paths relative to the repo root), each once, in the order the scope
// lists them. full is true when any changed file, other than an owned file,
// matches no scope entry; targets is then nil. Owned files are ignored.
func (p *Profile) ScopedTargets(changed []string) (targets []string, full bool) {
	hit := make([]bool, len(p.Test.Scope))
	for _, f := range changed {
		f = cleanPath(f)
		if p.IsOwned(f) {
			continue
		}
		matched := false
		for i, s := range p.Test.Scope {
			for _, pat := range s.Paths {
				if ok, _ := doublestar.Match(pat, f); ok {
					hit[i] = true
					matched = true
					break
				}
			}
		}
		if !matched {
			return nil, true
		}
	}
	seen := map[string]bool{}
	for i, s := range p.Test.Scope {
		if !hit[i] {
			continue
		}
		for _, t := range s.Targets {
			if !seen[t] {
				seen[t] = true
				targets = append(targets, t)
			}
		}
	}
	return targets, false
}

// OnlyTests reports whether every one of the changed files (paths
// relative to the repo root) matches a glob of TestPaths.
func (p *Profile) OnlyTests(changed []string) bool {
	for _, f := range changed {
		f = cleanPath(f)
		if !slices.ContainsFunc(p.TestPaths, func(pat string) bool {
			ok, _ := doublestar.Match(pat, f)
			return ok
		}) {
			return false
		}
	}
	return true
}

// FailedTests returns the names FailedTestsRegex finds in a merge test's
// output, each once, in the order they first appear; nil when the regex
// is empty, doesn't compile or finds none.
func (p *Profile) FailedTests(output []byte) []string {
	if p.FailedTestsRegex == "" {
		return nil
	}
	re, err := regexp.Compile(p.FailedTestsRegex)
	if err != nil {
		return nil
	}
	group := 0
	if re.NumSubexp() > 0 {
		group = 1
	}
	var names []string
	for _, m := range re.FindAllSubmatch(output, -1) {
		name := string(m[group])
		if name != "" && !slices.Contains(names, name) {
			names = append(names, name)
		}
	}
	return names
}

// IsOwned reports whether path (relative to the repo root) is an owned file.
// An owned file's path may be a doublestar glob.
func (p *Profile) IsOwned(file string) bool {
	_, ok := p.Owned(file)
	return ok
}

// Owned returns the first owned-file entry whose path, a file path or a
// doublestar glob, matches file (relative to the repo root), and whether
// there is one.
func (p *Profile) Owned(file string) (OwnedFile, bool) {
	file = cleanPath(file)
	for _, o := range p.OwnedFiles {
		if o.Path == file {
			return o, true
		}
		if ok, _ := doublestar.Match(o.Path, file); ok {
			return o, true
		}
	}
	return OwnedFile{}, false
}

// readFromRef returns FileName's content on ref, and whether it exists.
// A ref that doesn't resolve is an error.
func readFromRef(repoDir, ref string) ([]byte, bool, error) {
	if ref == "" {
		return nil, false, errors.New("profile: base ref is empty")
	}
	// ls-tree fails on a bad ref and prints nothing when the file is absent.
	out, err := git(repoDir, "ls-tree", "--name-only", ref+"^{tree}", "--", FileName)
	if err != nil {
		return nil, false, fmt.Errorf("profile: list %s on %s: %w", FileName, ref, err)
	}
	if strings.TrimSpace(string(out)) == "" {
		return nil, false, nil
	}
	data, err := git(repoDir, "show", ref+":"+FileName)
	if err != nil {
		return nil, false, fmt.Errorf("profile: read %s on %s: %w", FileName, ref, err)
	}
	return data, true, nil
}

func git(dir string, args ...string) ([]byte, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			return nil, err
		}
		return nil, fmt.Errorf("%w: %s", err, msg)
	}
	return stdout.Bytes(), nil
}

// parse decodes one profile file, refusing unknown fields so typos surface.
func parse(data []byte) (rawProfile, error) {
	var r rawProfile
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&r); err != nil && !errors.Is(err, io.EOF) {
		return rawProfile{}, err
	}
	return r, nil
}

// overlay returns base with every field set in over replacing base's.
func overlay(base, over rawProfile) rawProfile {
	out := base
	set(&out.Version, over.Version)
	set(&out.Build, over.Build)
	set(&out.MergeTest, over.MergeTest)
	set(&out.TestPaths, over.TestPaths)
	set(&out.FailedTestsRegex, over.FailedTestsRegex)
	set(&out.OwnedFiles, over.OwnedFiles)
	set(&out.Caches, over.Caches)
	set(&out.Network, over.Network)
	set(&out.Conventions, over.Conventions)
	if over.Test != nil {
		t := rawTest{}
		if base.Test != nil {
			t = *base.Test
		}
		set(&t.Full, over.Test.Full)
		set(&t.Scoped, over.Test.Scoped)
		set(&t.Scope, over.Test.Scope)
		out.Test = &t
	}
	if over.Warm != nil {
		w := rawWarm{}
		if base.Warm != nil {
			w = *base.Warm
		}
		set(&w.Copy, over.Warm.Copy)
		set(&w.Setup, over.Warm.Setup)
		out.Warm = &w
	}
	if over.Consumes != nil {
		m := map[string]string{}
		if base.Consumes != nil {
			for k, v := range *base.Consumes {
				m[k] = v
			}
		}
		for k, v := range *over.Consumes {
			m[k] = v
		}
		out.Consumes = &m
	}
	return out
}

func set[T any](dst **T, src *T) {
	if src != nil {
		*dst = src
	}
}

func val[T any](p *T) T {
	var zero T
	if p == nil {
		return zero
	}
	return *p
}

// resolve turns the merged raw profile into a Profile, applying defaults.
func (r rawProfile) resolve() *Profile {
	p := &Profile{
		Version:          val(r.Version),
		Build:            val(r.Build),
		MergeTest:        val(r.MergeTest),
		TestPaths:        slices.Clone(DefaultTestPaths),
		FailedTestsRegex: val(r.FailedTestsRegex),
		OwnedFiles:       val(r.OwnedFiles),
		Caches:           val(r.Caches),
		Network:          val(r.Network),
		Consumes:         val(r.Consumes),
		Conventions:      val(r.Conventions),
	}
	if r.Test != nil {
		p.Test.Full = val(r.Test.Full)
		p.Test.Scoped = val(r.Test.Scoped)
		p.Test.Scope = val(r.Test.Scope)
	}
	if r.TestPaths != nil {
		p.TestPaths = *r.TestPaths
	}
	if r.Warm != nil {
		p.Warm.Copy = val(r.Warm.Copy)
		p.Warm.Setup = val(r.Warm.Setup)
	}
	if p.MergeTest == "" {
		p.MergeTest = MergeTestFull
	}
	for i := range p.OwnedFiles {
		p.OwnedFiles[i].Path = cleanPath(p.OwnedFiles[i].Path)
		if p.OwnedFiles[i].Handler == HandlerChangelog && p.OwnedFiles[i].Heading == "" {
			p.OwnedFiles[i].Heading = "Unreleased"
		}
	}
	return p
}

// validate reports every problem in the profile at once.
func (p *Profile) validate() error {
	var errs []error
	add := func(format string, args ...any) { errs = append(errs, fmt.Errorf(format, args...)) }

	if p.Version != 1 {
		add("version: got %d, want 1", p.Version)
	}
	if strings.TrimSpace(p.Test.Full) == "" {
		add("test.full: required")
	}
	if len(p.Test.Scope) > 0 && strings.TrimSpace(p.Test.Scoped) == "" {
		add("test.scoped: required when test.scope is set")
	}
	for i, s := range p.Test.Scope {
		if len(s.Paths) == 0 {
			add("test.scope[%d].paths: required", i)
		}
		if len(s.Targets) == 0 {
			add("test.scope[%d].targets: required", i)
		}
		for _, pat := range s.Paths {
			if !doublestar.ValidatePattern(pat) {
				add("test.scope[%d].paths: bad glob %q", i, pat)
			}
		}
	}
	for _, pat := range p.TestPaths {
		if !doublestar.ValidatePattern(pat) {
			add("test_paths: bad glob %q", pat)
		}
	}
	if _, err := regexp.Compile(p.FailedTestsRegex); err != nil {
		add("failed_tests_regex: %v", err)
	}
	if p.MergeTest == MergeTestScoped && p.Test.Scoped == "" {
		add("merge_test: scoped needs test.scoped")
	}
	seen := map[string]bool{}
	for i, o := range p.OwnedFiles {
		if o.Path == "" || o.Path == "." {
			add("owned_files[%d].path: required", i)
		} else if !doublestar.ValidatePattern(o.Path) {
			add("owned_files[%d].path: bad glob %q", i, o.Path)
		} else if seen[o.Path] {
			add("owned_files[%d].path: %q listed twice", i, o.Path)
		}
		seen[o.Path] = true
		switch o.Handler {
		case HandlerChangelog, HandlerUnion:
		case HandlerRegenerate, HandlerCommand:
			if strings.TrimSpace(o.Command) == "" {
				add("owned_files[%d].command: required for handler %s", i, o.Handler)
			}
		case "":
			add("owned_files[%d].handler: required (changelog, union, regenerate or command)", i)
		default:
			add("owned_files[%d].handler: unknown %q (want changelog, union, regenerate or command)", i, o.Handler)
		}
	}
	repos := make([]string, 0, len(p.Consumes))
	for repo := range p.Consumes {
		repos = append(repos, repo)
	}
	sort.Strings(repos)
	for _, repo := range repos {
		if strings.TrimSpace(p.Consumes[repo]) == "" {
			add("consumes[%s]: empty command", repo)
		}
	}
	return errors.Join(errs...)
}

func hashSources(repoFound bool, repoData []byte, overrideFound bool, overrideData []byte) string {
	h := sha256.New()
	if repoFound {
		fmt.Fprintf(h, "repo %d\n", len(repoData))
		h.Write(repoData)
	}
	if overrideFound {
		fmt.Fprintf(h, "override %d\n", len(overrideData))
		h.Write(overrideData)
	}
	return hex.EncodeToString(h.Sum(nil))
}

func cleanPath(p string) string {
	if p == "" {
		return ""
	}
	return strings.TrimPrefix(path.Clean(filepath.ToSlash(p)), "./")
}

func repoLabel(name, dir string) string {
	if name != "" {
		return name
	}
	return dir
}

func overrideLabel(p string) string {
	if p == "" {
		return "(none configured)"
	}
	return p
}
