package profile

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
)

// ErrNoBuildTool is returned by Draft when the directory holds none of the
// files that name a build tool.
var ErrNoBuildTool = errors.New("no build tool detected")

// ErrProfileExists is returned by WriteDraft when the repo already has a
// profile file.
var ErrProfileExists = errors.New("profile already exists")

// Build tools Draft knows, in the order it checks them.
const (
	ToolCabal = "cabal"
	ToolGo    = "go"
	ToolNPM   = "npm"
	ToolCargo = "cargo"
	ToolMake  = "make"
)

// toolDraft holds what a draft profile says for one build tool.
type toolDraft struct {
	marker  string // the file that named the tool, for the header comment
	build   string // empty: build is left as a commented placeholder
	full    string
	scoped  string
	example Scope    // commented scope example
	warm    []string // commented warm.copy example
	setup   string   // commented warm.setup example
	caches  []string // commented caches example
	network []string // commented network example
	consume string   // commented consumes example
}

// Detect returns the build tools found at the root of dir, in the order
// cabal, go, npm, cargo, make. The first is the one a draft uses.
func Detect(dir string) ([]string, error) {
	info, err := os.Stat(dir)
	if err != nil {
		return nil, fmt.Errorf("profile init: %w", err)
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("profile init: %s is not a directory", dir)
	}
	var tools []string
	if exists(dir, "cabal.project") || hasGlob(dir, "*.cabal") {
		tools = append(tools, ToolCabal)
	}
	if exists(dir, "go.mod") {
		tools = append(tools, ToolGo)
	}
	if exists(dir, "package.json") {
		tools = append(tools, ToolNPM)
	}
	if exists(dir, "Cargo.toml") {
		tools = append(tools, ToolCargo)
	}
	if exists(dir, "Makefile") {
		tools = append(tools, ToolMake)
	}
	return tools, nil
}

// Draft returns a draft FileName for the repo at dir: build and full test
// commands for the detected build tool, and commented placeholders for the
// rest. name is the repo's name, used in comments; empty means the base
// name of dir. The draft parses with Load. It returns ErrNoBuildTool when
// nothing is detected.
func Draft(dir, name string) ([]byte, error) {
	tools, err := Detect(dir)
	if err != nil {
		return nil, err
	}
	if len(tools) == 0 {
		return nil, fmt.Errorf("profile init: %w in %s (looked for cabal.project, *.cabal, go.mod, package.json, Cargo.toml, Makefile)",
			ErrNoBuildTool, dir)
	}
	if name == "" {
		abs, err := filepath.Abs(dir)
		if err != nil {
			return nil, fmt.Errorf("profile init: %w", err)
		}
		name = filepath.Base(abs)
	}
	d := draftFor(dir, tools[0])
	return render(dir, oneLine(name), tools, d), nil
}

// WriteDraft writes the draft from Draft to <dir>/FileName and returns its
// path. It never replaces a file: when one exists it returns
// ErrProfileExists.
func WriteDraft(dir, name string) (string, error) {
	target := filepath.Join(dir, FileName)
	if _, err := os.Lstat(target); err == nil {
		return "", fmt.Errorf("profile init: %w: %s", ErrProfileExists, target)
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", fmt.Errorf("profile init: %w", err)
	}
	data, err := Draft(dir, name)
	if err != nil {
		return "", err
	}
	// O_EXCL keeps a file created since the check above.
	f, err := os.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o644)
	if err != nil {
		if errors.Is(err, fs.ErrExist) {
			return "", fmt.Errorf("profile init: %w: %s", ErrProfileExists, target)
		}
		return "", fmt.Errorf("profile init: %w", err)
	}
	if _, err := f.Write(data); err != nil {
		f.Close()
		return "", fmt.Errorf("profile init: write %s: %w", target, err)
	}
	if err := f.Close(); err != nil {
		return "", fmt.Errorf("profile init: write %s: %w", target, err)
	}
	return target, nil
}

func draftFor(dir, tool string) toolDraft {
	switch tool {
	case ToolCabal:
		marker := "cabal.project"
		if !exists(dir, marker) {
			marker = firstGlob(dir, "*.cabal")
		}
		return toolDraft{
			marker:  marker,
			build:   "cabal build all",
			full:    "cabal test all",
			scoped:  "cabal test {targets}",
			example: Scope{Paths: []string{"src/Example/**", "test/Example/**"}, Targets: []string{"example-test"}},
			warm:    []string{"dist-newstyle"},
			setup:   "cabal update",
			caches:  []string{"~/.cabal/store"},
			network: []string{"hackage.haskell.org"},
			consume: `printf 'packages: . {snapshot}\n' > cabal.project.local`,
		}
	case ToolGo:
		return toolDraft{
			marker:  "go.mod",
			build:   "go build ./...",
			full:    "go test ./...",
			scoped:  "go test {targets}",
			example: Scope{Paths: []string{"internal/example/**"}, Targets: []string{"./internal/example/..."}},
			setup:   "go mod download",
			caches:  []string{"~/go/pkg/mod"},
			network: []string{"proxy.golang.org", "sum.golang.org"},
			consume: "go work init . {snapshot}",
		}
	case ToolNPM:
		d := toolDraft{
			marker:  "package.json",
			full:    "npm test",
			scoped:  "npm test -- {targets}",
			example: Scope{Paths: []string{"src/example/**"}, Targets: []string{"src/example"}},
			warm:    []string{"node_modules"},
			setup:   "npm ci",
			caches:  []string{"~/.npm"},
			network: []string{"registry.npmjs.org"},
			consume: "npm link {snapshot}",
		}
		if npmHasScript(dir, "build") {
			d.build = "npm run build"
		}
		return d
	case ToolCargo:
		return toolDraft{
			marker:  "Cargo.toml",
			build:   "cargo build",
			full:    "cargo test",
			scoped:  "cargo test {targets}",
			example: Scope{Paths: []string{"src/example/**"}, Targets: []string{"example"}},
			warm:    []string{"target"},
			setup:   "cargo fetch",
			caches:  []string{"~/.cargo/registry"},
			network: []string{"crates.io", "static.crates.io", "index.crates.io"},
		}
	default: // ToolMake
		return toolDraft{
			marker:  "Makefile",
			build:   "make",
			full:    "make test",
			scoped:  "make test TESTS='{targets}'",
			example: Scope{Paths: []string{"src/example/**"}, Targets: []string{"example"}},
		}
	}
}

// render writes the draft YAML. Values are quoted with q so commands with
// YAML-special characters stay strings.
func render(dir, name string, tools []string, d toolDraft) []byte {
	var b strings.Builder
	line := func(format string, args ...any) { fmt.Fprintf(&b, format+"\n", args...) }

	line("# Conflux repo profile for %s, drafted by `conflux profile init`.", name)
	line("# Detected build tool: %s (from %s).", tools[0], d.marker)
	if len(tools) > 1 {
		line("# Also found: %s. Check the commands below are the ones you want.", strings.Join(tools[1:], ", "))
	}
	line("# Review every line before committing it. A personal override can go in")
	line("# ~/.config/conflux/repos/%s.yaml; it wins field by field.", name)
	line("version: 1")
	if d.build != "" {
		line("build: %s", q(d.build))
	} else {
		line("# build: %s", q("npm run build"))
	}
	line("test:")
	line("  full: %s", q(d.full))
	line("  # How to run only some tests; {targets} is replaced by the targets.")
	line("  # scoped: %s", q(d.scoped))
	line("  # Which tests cover which files. A changed file that matches no entry")
	line("  # runs the full suite. Needs scoped.")
	line("  # scope:")
	line("  #   - paths: %s", qList(d.example.Paths))
	line("  #     targets: %s", qList(d.example.Targets))
	line("# merge_test: full                  # full | scoped | a command")

	changelog := exists(dir, "CHANGELOG.md")
	line("# Files the integrator owns: item changes are dropped and the handler")
	line("# applies the item's entries (changelog, union, regenerate, command).")
	if changelog {
		line("owned_files:")
		line("  - path: CHANGELOG.md")
		line("    handler: changelog")
		line("    heading: Unreleased")
	} else {
		line("# owned_files:")
		line("#   - path: CHANGELOG.md")
		line("#     handler: changelog")
		line("#     heading: Unreleased")
	}
	if len(d.caches) > 0 {
		line("# caches: %s   # shared caches agents may write to", qList(d.caches))
	}
	line("# warm:")
	if len(d.warm) > 0 {
		line("#   copy: %s   # copied from the integrator worktree into new worktrees", qList(d.warm))
	} else {
		line("#   copy: []   # folders copied from the integrator worktree into new worktrees")
	}
	if d.setup != "" {
		line("#   setup: %s   # run once per new worktree", q(d.setup))
	} else {
		line("#   setup: \"\"   # command run once per new worktree")
	}
	if len(d.network) > 0 {
		line("# network: %s   # extra hosts the sandbox allows", qList(d.network))
	} else {
		line("# network: []   # extra hosts the sandbox allows")
	}
	line("# How to build against another repo's snapshot ({snapshot} is its path).")
	line("# The command may only write ignored files.")
	line("# consumes:")
	if d.consume != "" {
		line("#   other-repo: %s", q(d.consume))
	} else {
		line("#   other-repo: \"<command>\"")
	}
	return []byte(b.String())
}

// q returns s as a YAML double-quoted scalar. JSON strings are valid YAML.
func q(s string) string {
	var b strings.Builder
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s)
	return strings.TrimSuffix(b.String(), "\n")
}

func qList(items []string) string {
	parts := make([]string, len(items))
	for i, s := range items {
		parts[i] = q(s)
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

func oneLine(s string) string {
	return strings.Join(strings.Fields(s), " ")
}

func exists(dir, name string) bool {
	info, err := os.Stat(filepath.Join(dir, name))
	return err == nil && !info.IsDir()
}

func hasGlob(dir, pattern string) bool {
	return firstGlob(dir, pattern) != ""
}

func firstGlob(dir, pattern string) string {
	matches, _ := filepath.Glob(filepath.Join(dir, pattern))
	for _, m := range matches {
		if info, err := os.Stat(m); err == nil && !info.IsDir() {
			return filepath.Base(m)
		}
	}
	return ""
}

// npmHasScript reports whether package.json in dir defines the script.
func npmHasScript(dir, script string) bool {
	data, err := os.ReadFile(filepath.Join(dir, "package.json"))
	if err != nil {
		return false
	}
	var pkg struct {
		Scripts map[string]string `json:"scripts"`
	}
	if json.Unmarshal(data, &pkg) != nil {
		return false
	}
	_, ok := pkg.Scripts[script]
	return ok
}
