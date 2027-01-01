package engine_test

import (
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/gxmas/conflux/internal/engine"
)

var updateGolden = flag.Bool("update", false, "rewrite the golden files under testdata")

// reportRun is a recorded run directory: two repos; items a and b merged in
// app (b after a resolved conflict and an overlap review), c merged in lib
// after a question, d dropped, the proposal docs-page added and merged, the
// proposal display-width made by a and b and rejected, x done outside the
// unit, and a final check that failed once, then passed after a review.
const reportRun = "testdata/report/demo-20261231-1a2b"

// reportGolden is the unit report of reportRun.
const reportGolden = "testdata/report/report.golden"

func TestReportGolden(t *testing.T) {
	got, err := engine.Report(reportRun)
	if err != nil {
		t.Fatal(err)
	}
	if *updateGolden {
		if err := os.WriteFile(reportGolden, []byte(got), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	want, err := os.ReadFile(reportGolden)
	if err != nil {
		t.Fatalf("%v (run go test ./internal/engine -run TestReportGolden -update to create it)", err)
	}
	if got != string(want) {
		t.Errorf("%s differs from the golden file; run go test ./internal/engine -run TestReportGolden -update and review the diff.\n--- got ---\n%s", reportGolden, got)
	}
}

// TestWriteReport: WriteReport writes the report into the run's directory.
func TestWriteReport(t *testing.T) {
	dir := filepath.Join(t.TempDir(), filepath.Base(reportRun))
	if err := os.CopyFS(dir, os.DirFS(reportRun)); err != nil {
		t.Fatal(err)
	}
	text, err := engine.WriteReport(dir)
	if err != nil {
		t.Fatal(err)
	}
	written, err := os.ReadFile(filepath.Join(dir, engine.ReportFile))
	if err != nil {
		t.Fatal(err)
	}
	if string(written) != text {
		t.Errorf("report.md holds %q, want %q", written, text)
	}
}
