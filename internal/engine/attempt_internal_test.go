package engine

import (
	"maps"
	"os"
	"path/filepath"
	"slices"
	"testing"

	"github.com/gxmas/conflux/internal/agentcli"
	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/model"
	"github.com/gxmas/conflux/internal/profile"
)

func TestReportsOfFinishedItems(t *testing.T) {
	home := t.TempDir()
	u := &model.Unit{Name: "u", Items: map[string]*model.Item{
		"done":    {ID: "done"},
		"running": {ID: "running"},
		"lost":    {ID: "lost"},
	}}
	r := &activeRun{id: "run", unit: u, state: core.NewRun("run", u)}
	r.state.Items["done"].Commit, r.state.Items["done"].Attempt = "c1", 2
	r.state.Items["lost"].Commit, r.state.Items["lost"].Attempt = "c2", 1
	r.state.Items["running"].Attempt = 1

	for item, attempt := range map[string]int{"done": 2, "running": 1} {
		out := AttemptDir(home, "run", item, attempt)
		if err := os.MkdirAll(out, 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(filepath.Join(out, agentcli.ReportFile), []byte("report of "+item), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	want := map[string]string{"done": "report of done"}
	if got := r.reports(home); !maps.Equal(got, want) {
		t.Errorf("reports = %v, want %v", got, want)
	}
}

func TestCacheDir(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	for in, want := range map[string]string{
		"~/.cache/go": filepath.Join(home, ".cache/go"),
		"/abs/cache":  "/abs/cache",
		"target":      "/wt/target",
	} {
		if got := cacheDir(in, "/wt"); got != want {
			t.Errorf("cacheDir(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestVerifierPolicyWritesOnlyOutDir(t *testing.T) {
	prof := &profile.Profile{Caches: []string{"~/.cache/go"}, Network: []string{"proxy.golang.org"}}
	p := verifierPolicy("/out", prof, []string{"api.example.com"})
	if !slices.Equal(p.WriteDirs, []string{"/out"}) {
		t.Errorf("WriteDirs = %v, want only the output folder", p.WriteDirs)
	}
	if !slices.Equal(p.AllowHosts, []string{"api.example.com", "proxy.golang.org"}) {
		t.Errorf("AllowHosts = %v", p.AllowHosts)
	}
	if !slices.Equal(p.DenyCommands, DenyCommands) {
		t.Errorf("DenyCommands = %v", p.DenyCommands)
	}
}
