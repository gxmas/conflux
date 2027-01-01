package cli

import (
	"bytes"
	"strings"
	"testing"
)

func TestExportProposedUsage(t *testing.T) {
	for _, args := range [][]string{{"export-proposed"}, {"export-proposed", "r1", "r2"}, {"export-proposed", "--to"}} {
		var stdout, stderr bytes.Buffer
		if code := Run(args, &stdout, &stderr); code != 2 {
			t.Errorf("%q: exit %d, want 2", args, code)
		}
		if !strings.Contains(stderr.String(), "usage: conflux export-proposed [--json] <run> [--to <dir>]") {
			t.Errorf("%q: stderr = %q", args, stderr.String())
		}
	}
}
