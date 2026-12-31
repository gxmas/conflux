package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/gxmas/conflux/internal/engine"
)

func TestTranscriptLines(t *testing.T) {
	cases := []struct {
		line string
		want []string
	}{
		{`{"type":"system","subtype":"init","session_id":"s","model":"opus"}`, []string{"-- session started (opus)"}},
		{`{"type":"system","subtype":"hook_response"}`, nil},
		{`{"type":"assistant","message":{"content":[{"type":"thinking","thinking":"hm"},{"type":"text","text":"Reading the code."},{"type":"tool_use","name":"Bash","input":{"command":"go test ./..."}}]}}`,
			[]string{"Reading the code.", "> Bash: go test ./..."}},
		{`{"type":"assistant","message":{"content":[{"type":"tool_use","name":"TodoWrite","input":{}}]}}`, []string{"> TodoWrite"}},
		{`{"type":"user","message":{"content":[{"type":"tool_result","content":"ok"}]}}`, nil},
		{`{"type":"result","subtype":"success","result":"Done.\nAll good."}`, []string{"-- result: success: Done. All good."}},
		{`{"type":"conflux_stderr","text":"boom"}`, []string{"stderr: boom"}},
		{`{"kind":"commit","text":"add a"}`, []string{"[commit] add a"}},
		{`not json`, []string{"not json"}},
		{`{"other":1}`, []string{`{"other":1}`}},
		{`   `, nil},
	}
	for _, c := range cases {
		if got := transcriptLines([]byte(c.line)); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %q, want %q", c.line, got, c.want)
		}
	}
}

// TestWatchFollowsLatestAttempt: watch works without an engine, waits for
// the first attempt, prints new lines as they are written (a partial line
// only once complete), and moves to a newer attempt.
func TestWatchFollowsLatestAttempt(t *testing.T) {
	home := shortHome(t)
	writeFollowRun(t, home, "demo-1")
	itemDir := filepath.Join(engine.RunDir(home, "demo-1"), "items", "a")

	stdout, stderr, stop := runInterruptible(t, []string{"watch", "demo-1", "a"})
	waitFor(t, "waiting line", func() bool { return strings.Contains(stdout.String(), "waiting for a") })

	att1 := filepath.Join(itemDir, "attempt-1")
	os.MkdirAll(att1, 0o755)
	f, err := os.Create(filepath.Join(att1, TranscriptFile))
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	f.WriteString(`{"type":"assistant","message":{"content":[{"type":"text","text":"hello"}]}}` + "\n" + `{"kind":"wri`)
	waitFor(t, "first line", func() bool { return strings.Contains(stdout.String(), "hello") })
	f.WriteString(`te","text":"a.txt"}` + "\n")
	waitFor(t, "completed line", func() bool { return strings.Contains(stdout.String(), "[write] a.txt") })

	att2 := filepath.Join(itemDir, "attempt-2")
	os.MkdirAll(att2, 0o755)
	os.WriteFile(filepath.Join(att2, TranscriptFile), []byte(`{"kind":"exit","text":"0"}`+"\n"), 0o644)
	waitFor(t, "second attempt", func() bool { return strings.Contains(stdout.String(), "[exit] 0") })

	if code := stop(); code != 0 {
		t.Errorf("exit %d, stderr %s", code, stderr.String())
	}
	out := stdout.String()
	for _, want := range []string{"-- attempt 1\n", "-- attempt 2\n"} {
		if strings.Count(out, want) != 1 {
			t.Errorf("output should hold %q once:\n%s", want, out)
		}
	}
	if strings.Index(out, "-- attempt 2") < strings.Index(out, "[write] a.txt") {
		t.Errorf("attempt 2 before attempt 1's lines:\n%s", out)
	}
}

func TestWatchErrors(t *testing.T) {
	home := shortHome(t)
	writeFollowRun(t, home, "demo-1")
	for _, c := range []struct {
		args []string
		code int
	}{
		{[]string{"watch"}, 2},
		{[]string{"watch", "demo-1"}, 2},
		{[]string{"watch", "demo-1", "a", "b"}, 2},
		{[]string{"watch", "nope", "a"}, 1},
		{[]string{"watch", "demo-1", "zzz"}, 1},
	} {
		var stdout, stderr bytes.Buffer
		if code := Run(c.args, &stdout, &stderr); code != c.code {
			t.Errorf("%v: exit %d, want %d (stderr %s)", c.args, code, c.code, stderr.String())
		}
	}
}
