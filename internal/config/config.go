// Package config reads the engine's per-user config and locates the
// Conflux home. The config file is $XDG_CONFIG_HOME/conflux/config.yaml
// (~/.config/conflux/config.yaml by default). The Conflux home, where run
// state and worktrees live, is $CONFLUX_HOME, else $XDG_STATE_HOME/conflux
// (~/.local/state/conflux by default). See
// docs/design/AUTOMATE-WORK-LOCAL-DESIGN.md, sections 2 and 3.
//
// The file looks like this; every key is optional:
//
//	clones:                       # remote (host/owner/repo) -> local clone
//	  example.com/acme/app: ~/src/app
//	slots:
//	  agents: 4                   # 0 means the engine default
//	  heavy: 1
//	worktrees:                    # repo (remote or local path) -> worktree root
//	  example.com/acme/app: /Volumes/fast/conflux-worktrees
//	models:
//	  item: opus
//	  integrator: sonnet
//	  verifier: sonnet
//	agent: claude
//	notifiers: [desktop, cli]
package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"
)

// FileName is the name of the config file inside Dir().
const FileName = "config.yaml"

// Config is the engine's per-user config. Zero values mean "use the
// engine default"; Load applies no defaults of its own.
type Config struct {
	// Clones maps a normalized remote (host/owner/repo, see NormalizeRemote)
	// to the absolute path of its local clone.
	Clones map[string]string
	Slots  struct{ Agents, Heavy int }
	// Worktrees maps a repo, by normalized remote or absolute local path, to
	// the directory its worktrees go under instead of the Conflux home.
	Worktrees map[string]string
	Models    struct{ Item, Integrator, Verifier string }
	Agent     string
	Notifiers []string
}

type fileConfig struct {
	Clones map[string]string `yaml:"clones"`
	Slots  struct {
		Agents int `yaml:"agents"`
		Heavy  int `yaml:"heavy"`
	} `yaml:"slots"`
	Worktrees map[string]string `yaml:"worktrees"`
	Models    struct {
		Item       string `yaml:"item"`
		Integrator string `yaml:"integrator"`
		Verifier   string `yaml:"verifier"`
	} `yaml:"models"`
	Agent     string   `yaml:"agent"`
	Notifiers []string `yaml:"notifiers"`
}

// Load reads the config file at Path(). A missing file is an empty config,
// not an error.
func Load() (*Config, error) {
	return LoadFile(Path())
}

// LoadFile reads the config file at path. A missing file is an empty
// config. Unknown keys are errors. Clone and worktree paths have a leading
// "~" expanded and are made absolute; remote keys are normalized.
func LoadFile(path string) (*Config, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return &Config{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("config: %w", err)
	}
	var f fileConfig
	dec := yaml.NewDecoder(bytes.NewReader(data))
	dec.KnownFields(true)
	if err := dec.Decode(&f); err != nil && !errors.Is(err, io.EOF) {
		return nil, fmt.Errorf("config %s: %w", path, err)
	}
	if f.Slots.Agents < 0 || f.Slots.Heavy < 0 {
		return nil, fmt.Errorf("config %s: slots must not be negative", path)
	}

	c := &Config{
		Agent:     f.Agent,
		Notifiers: f.Notifiers,
	}
	c.Slots.Agents, c.Slots.Heavy = f.Slots.Agents, f.Slots.Heavy
	c.Models.Item, c.Models.Integrator, c.Models.Verifier = f.Models.Item, f.Models.Integrator, f.Models.Verifier

	if len(f.Clones) > 0 {
		c.Clones = make(map[string]string, len(f.Clones))
		for k, v := range f.Clones {
			key, ok := NormalizeRemote(k)
			if !ok {
				return nil, fmt.Errorf("config %s: clones: %q is not a remote (want host/owner/repo or a git URL)", path, k)
			}
			if err := put(c.Clones, key, k, v); err != nil {
				return nil, fmt.Errorf("config %s: clones: %w", path, err)
			}
		}
	}
	if len(f.Worktrees) > 0 {
		c.Worktrees = make(map[string]string, len(f.Worktrees))
		for k, v := range f.Worktrees {
			key, ok := NormalizeRemote(k)
			if !ok {
				key = ExpandPath(k)
			}
			if err := put(c.Worktrees, key, k, v); err != nil {
				return nil, fmt.Errorf("config %s: worktrees: %w", path, err)
			}
		}
	}
	return c, nil
}

// put stores ExpandPath(value) under key, refusing an empty value or a key
// already set by another spelling.
func put(m map[string]string, key, raw, value string) error {
	if value == "" {
		return fmt.Errorf("%q has an empty path", raw)
	}
	if _, dup := m[key]; dup {
		return fmt.Errorf("%q is listed twice (as %s)", raw, key)
	}
	m[key] = ExpandPath(value)
	return nil
}

// Clone returns the local clone mapped to remote, matched by its normalized
// host/owner/repo form.
func (c *Config) Clone(remote string) (string, bool) {
	if c == nil {
		return "", false
	}
	key, ok := NormalizeRemote(remote)
	if !ok {
		return "", false
	}
	dir, ok := c.Clones[key]
	return dir, ok
}

// NormalizeRemote turns a git remote into "host/owner/repo": the host
// lowercased, any user, port, scheme and ".git" suffix dropped. It accepts
// "host/owner/repo", "user@host:owner/repo.git" and "scheme://[user@]host[:port]/owner/repo[.git]".
// Paths ("/x", "~/x", "./x") and strings with fewer than three parts are
// not remotes. No host is special.
func NormalizeRemote(remote string) (string, bool) {
	s := strings.TrimSpace(remote)
	if s == "" || strings.HasPrefix(s, "/") || strings.HasPrefix(s, "~") || strings.HasPrefix(s, ".") {
		return "", false
	}
	var host, rest string
	if scheme, after, ok := strings.Cut(s, "://"); ok {
		if scheme == "" || scheme == "file" {
			return "", false
		}
		host, rest, ok = strings.Cut(after, "/")
		if !ok {
			return "", false
		}
		if i := strings.LastIndex(host, "@"); i >= 0 {
			host = host[i+1:]
		}
		if h, _, ok := strings.Cut(host, ":"); ok {
			host = h
		}
	} else if h, after, ok := strings.Cut(s, ":"); ok && !strings.Contains(h, "/") {
		// scp-like: [user@]host:owner/repo
		host, rest = h, after
		if i := strings.LastIndex(host, "@"); i >= 0 {
			host = host[i+1:]
		}
	} else {
		host, rest, ok = strings.Cut(s, "/")
		if !ok {
			return "", false
		}
	}
	rest = strings.TrimSuffix(strings.Trim(rest, "/"), ".git")
	rest = strings.Trim(rest, "/")
	if host == "" || rest == "" || !strings.Contains(rest, "/") {
		return "", false
	}
	for _, part := range strings.Split(rest, "/") {
		if part == "" || part == "." || part == ".." {
			return "", false
		}
	}
	return strings.ToLower(host) + "/" + rest, true
}

// ExpandPath expands a leading "~" to the user's home directory and makes
// p absolute and clean. An empty p stays empty.
func ExpandPath(p string) string {
	if p == "" {
		return ""
	}
	if p == "~" || strings.HasPrefix(p, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			p = filepath.Join(home, p[1:])
		}
	}
	if abs, err := filepath.Abs(p); err == nil {
		return abs
	}
	return filepath.Clean(p)
}

// Dir is the config directory: $XDG_CONFIG_HOME/conflux, or
// ~/.config/conflux.
func Dir() string {
	return xdg("XDG_CONFIG_HOME", ".config")
}

// Path is the config file: Dir()/config.yaml.
func Path() string {
	return filepath.Join(Dir(), FileName)
}

// ProfileDir is where repo profile overrides live, Dir()/repos, to pass as
// the overrideDir argument of profile.Load.
func ProfileDir() string {
	return filepath.Join(Dir(), "repos")
}

// Home is the Conflux home: $CONFLUX_HOME, else $XDG_STATE_HOME/conflux,
// else ~/.local/state/conflux.
func Home() string {
	if h := os.Getenv("CONFLUX_HOME"); h != "" {
		return ExpandPath(h)
	}
	return xdg("XDG_STATE_HOME", filepath.Join(".local", "state"))
}

// xdg returns $env/conflux when env holds an absolute path (the XDG spec
// says relative values are ignored), else ~/fallback/conflux.
func xdg(env, fallback string) string {
	if d := os.Getenv(env); d != "" && filepath.IsAbs(d) {
		return filepath.Join(d, "conflux")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		home = "."
	}
	return filepath.Join(home, fallback, "conflux")
}
