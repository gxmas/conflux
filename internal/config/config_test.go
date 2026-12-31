package config

import (
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestNormalizeRemote(t *testing.T) {
	tests := []struct {
		in, want string
		ok       bool
	}{
		{"example.com/acme/app", "example.com/acme/app", true},
		{"Example.COM/acme/app.git", "example.com/acme/app", true},
		{"git@example.com:acme/app.git", "example.com/acme/app", true},
		{"https://example.com/acme/app", "example.com/acme/app", true},
		{"https://example.com/acme/app.git/", "example.com/acme/app", true},
		{"ssh://git@example.com:2222/acme/app.git", "example.com/acme/app", true},
		{"https://user:tok@git.corp.example/group/sub/app.git", "git.corp.example/group/sub/app", true},
		{"github.com/gxmas/pantry", "github.com/gxmas/pantry", true},
		{"", "", false},
		{"acme/app", "", false},
		{"/src/app", "", false},
		{"~/src/app", "", false},
		{"./app", "", false},
		{"file:///src/app", "", false},
		{"example.com", "", false},
		{"example.com/acme/../app", "", false},
	}
	for _, tt := range tests {
		got, ok := NormalizeRemote(tt.in)
		if got != tt.want || ok != tt.ok {
			t.Errorf("NormalizeRemote(%q) = %q, %v; want %q, %v", tt.in, got, ok, tt.want, tt.ok)
		}
	}
}

func TestLocations(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)

	t.Setenv("XDG_CONFIG_HOME", "")
	t.Setenv("XDG_STATE_HOME", "")
	t.Setenv("CONFLUX_HOME", "")
	check := func(name, got, want string) {
		t.Helper()
		if got != want {
			t.Errorf("%s = %q, want %q", name, got, want)
		}
	}
	check("Dir", Dir(), filepath.Join(home, ".config", "conflux"))
	check("Path", Path(), filepath.Join(home, ".config", "conflux", "config.yaml"))
	check("ProfileDir", ProfileDir(), filepath.Join(home, ".config", "conflux", "repos"))
	check("Home", Home(), filepath.Join(home, ".local", "state", "conflux"))

	t.Setenv("XDG_CONFIG_HOME", "/xdg/config")
	t.Setenv("XDG_STATE_HOME", "/xdg/state")
	check("Path", Path(), "/xdg/config/conflux/config.yaml")
	check("Home", Home(), "/xdg/state/conflux")

	t.Setenv("XDG_STATE_HOME", "relative/state") // ignored per the XDG spec
	check("Home", Home(), filepath.Join(home, ".local", "state", "conflux"))

	t.Setenv("CONFLUX_HOME", "~/ch")
	check("Home", Home(), filepath.Join(home, "ch"))
}

func write(t *testing.T, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), "config.yaml")
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestLoadFile(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	p := write(t, `
clones:
  git@example.com:acme/app.git: ~/src/app
  example.com/acme/lib: /src/lib
slots: { agents: 4, heavy: 2 }
worktrees:
  example.com/acme/app: /fast/wt
  ~/src/other: /fast/other
models: { item: opus, integrator: sonnet, verifier: haiku }
agent: claude
notifiers: [desktop, cli]
`)
	c, err := LoadFile(p)
	if err != nil {
		t.Fatal(err)
	}
	want := &Config{
		Clones: map[string]string{
			"example.com/acme/app": filepath.Join(home, "src", "app"),
			"example.com/acme/lib": "/src/lib",
		},
		Worktrees: map[string]string{
			"example.com/acme/app":           "/fast/wt",
			filepath.Join(home, "src/other"): "/fast/other",
		},
		Agent:     "claude",
		Notifiers: []string{"desktop", "cli"},
	}
	want.Slots.Agents, want.Slots.Heavy = 4, 2
	want.Models.Item, want.Models.Integrator, want.Models.Verifier = "opus", "sonnet", "haiku"
	if !reflect.DeepEqual(c, want) {
		t.Errorf("LoadFile =\n%+v\nwant\n%+v", c, want)
	}

	for _, remote := range []string{"https://example.com/acme/app", "example.com/acme/app.git", "ssh://git@EXAMPLE.com/acme/app"} {
		if dir, ok := c.Clone(remote); !ok || dir != filepath.Join(home, "src", "app") {
			t.Errorf("Clone(%q) = %q, %v", remote, dir, ok)
		}
	}
	if _, ok := c.Clone("example.com/acme/nope"); ok {
		t.Error("Clone of an unmapped remote found a clone")
	}
	var nilCfg *Config
	if _, ok := nilCfg.Clone("example.com/acme/app"); ok {
		t.Error("nil config found a clone")
	}
}

func TestLoadFileMissingIsEmpty(t *testing.T) {
	c, err := LoadFile(filepath.Join(t.TempDir(), "nope.yaml"))
	if err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(c, &Config{}) {
		t.Errorf("got %+v, want empty", c)
	}
	e, err := LoadFile(write(t, ""))
	if err != nil || !reflect.DeepEqual(e, &Config{}) {
		t.Errorf("empty file: %+v, %v", e, err)
	}
}

func TestLoadFileErrors(t *testing.T) {
	tests := map[string]struct{ content, want string }{
		"unknown key":    {"clone: {}\n", "field clone not found"},
		"negative slots": {"slots: { agents: -1 }\n", "slots must not be negative"},
		"bad clone key":  {"clones: { acme/app: /src/app }\n", `"acme/app" is not a remote`},
		"empty clone":    {"clones: { example.com/a/b: \"\" }\n", "empty path"},
		"duplicate clone": {
			"clones:\n  example.com/a/b: /x\n  git@example.com:a/b.git: /y\n", "listed twice",
		},
		"malformed": {"clones: [\n", "config "},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			_, err := LoadFile(write(t, tt.content))
			if err == nil || !strings.Contains(err.Error(), tt.want) {
				t.Errorf("err = %v, want it to contain %q", err, tt.want)
			}
		})
	}
}

func TestLoadUsesXDGConfigHome(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("XDG_CONFIG_HOME", dir)
	if err := os.MkdirAll(filepath.Join(dir, "conflux"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "conflux", FileName), []byte("agent: fake\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	c, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if c.Agent != "fake" {
		t.Errorf("Agent = %q, want fake", c.Agent)
	}
}
