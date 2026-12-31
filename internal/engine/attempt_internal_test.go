package engine

import (
	"maps"
	"os"
	"path/filepath"
	"testing"

	"github.com/gxmas/conflux/internal/agentcli"
	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/model"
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
