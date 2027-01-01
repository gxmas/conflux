package engine_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gxmas/conflux/internal/agentcli"
	"github.com/gxmas/conflux/internal/runcli"
)

// TestMain lets the test binary act as conflux-agent and conflux-run when
// an agent runs it through the run's bin symlinks (the engine links its
// own executable, which is this test binary), and as an engine of its own
// when a crash test starts it with engineProcEnv set.
func TestMain(m *testing.M) {
	switch filepath.Base(os.Args[0]) {
	case "conflux-agent":
		os.Exit(agentcli.Run(os.Args[1:], os.Stdout, os.Stderr))
	case "conflux-run":
		os.Exit(runcli.Run(os.Args[1:], os.Stdout, os.Stderr))
	}
	if spec := os.Getenv(engineProcEnv); spec != "" {
		os.Exit(runEngineProc(spec))
	}
	os.Exit(m.Run())
}
