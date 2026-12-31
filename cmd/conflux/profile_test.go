package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func goRepoDir(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "go.mod"), []byte("module x\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return dir
}

func TestProfileInitPrints(t *testing.T) {
	dir := goRepoDir(t)
	var stdout, stderr bytes.Buffer
	// The flag may follow the directory.
	if code := run([]string{"profile", "init", dir, "--name", "svc"}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d, stderr %s", code, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{"version: 1", `full: "go test ./..."`, "repos/svc.yaml"} {
		if !strings.Contains(out, want) {
			t.Errorf("stdout lacks %q:\n%s", want, out)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, ".conflux.yaml")); err == nil {
		t.Error("printing wrote the file")
	}
}

func TestProfileInitWrite(t *testing.T) {
	dir := goRepoDir(t)
	var stdout, stderr bytes.Buffer
	if code := run([]string{"profile", "init", "--write", dir}, &stdout, &stderr); code != 0 {
		t.Fatalf("exit %d, stderr %s", code, stderr.String())
	}
	data, err := os.ReadFile(filepath.Join(dir, ".conflux.yaml"))
	if err != nil || !strings.Contains(string(data), "go build ./...") {
		t.Fatalf("written file: %v %q", err, data)
	}

	// A second --write refuses and leaves the file alone.
	if err := os.WriteFile(filepath.Join(dir, ".conflux.yaml"), []byte("mine\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	stdout.Reset()
	stderr.Reset()
	if code := run([]string{"profile", "init", dir, "--write"}, &stdout, &stderr); code != 1 {
		t.Fatalf("exit %d, want 1", code)
	}
	if !strings.Contains(stderr.String(), "already exists") {
		t.Errorf("stderr = %q", stderr.String())
	}
	data, _ = os.ReadFile(filepath.Join(dir, ".conflux.yaml"))
	if string(data) != "mine\n" {
		t.Errorf("file changed: %q", data)
	}
}

func TestProfileInitErrors(t *testing.T) {
	cases := []struct {
		args []string
		code int
	}{
		{[]string{"profile"}, 2},
		{[]string{"profile", "nope"}, 2},
		{[]string{"profile", "init"}, 2},
		{[]string{"profile", "init", "a", "b"}, 2},
		{[]string{"profile", "init", "--bogus", "a"}, 2},
		{[]string{"profile", "init", t.TempDir()}, 1}, // no build tool
	}
	for _, c := range cases {
		var stdout, stderr bytes.Buffer
		if code := run(c.args, &stdout, &stderr); code != c.code {
			t.Errorf("%v: exit %d, want %d (stderr %s)", c.args, code, c.code, stderr.String())
		}
		if stdout.Len() != 0 {
			t.Errorf("%v: stdout = %q", c.args, stdout.String())
		}
	}
}
