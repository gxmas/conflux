package engine_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/gxmas/conflux/internal/agentcli"
)

// TestMain lets the test binary act as conflux-agent when the fake agent
// runs it through the run's bin symlink (the engine links its own
// executable, which is this test binary).
func TestMain(m *testing.M) {
	if filepath.Base(os.Args[0]) == "conflux-agent" {
		os.Exit(agentcli.Run(os.Args[1:], os.Stdout, os.Stderr))
	}
	os.Exit(m.Run())
}
