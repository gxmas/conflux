package cli

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/gxmas/conflux/internal/agent/fake"
	"github.com/gxmas/conflux/internal/config"
	"github.com/gxmas/conflux/internal/engine"
	"github.com/gxmas/conflux/skill"
)

// cliJSONDoc is the document whose examples the --json output must match.
const cliJSONDoc = "../../docs/cli-json.md"

// exampleFence starts an example in cliJSONDoc: "```json <name>".
const exampleFence = "```json "

// docExamples returns the examples of cliJSONDoc by name.
func docExamples(t *testing.T) map[string]string {
	t.Helper()
	data, err := os.ReadFile(cliJSONDoc)
	if err != nil {
		t.Fatal(err)
	}
	examples := map[string]string{}
	name := ""
	var b strings.Builder
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := sc.Text()
		switch {
		case name == "" && strings.HasPrefix(line, exampleFence):
			name = strings.TrimPrefix(line, exampleFence)
			b.Reset()
		case name != "" && line == "```":
			examples[name] = b.String()
			name = ""
		case name != "":
			b.WriteString(line + "\n")
		}
	}
	return examples
}

// shapeDiffs lists where got differs from want in shape: an object with
// other keys, or a value of another JSON type. Each element of a got list
// is compared with the first element of the want list.
func shapeDiffs(path string, got, want any) []string {
	switch w := want.(type) {
	case map[string]any:
		g, ok := got.(map[string]any)
		if !ok {
			return []string{fmt.Sprintf("%s: got %T, want an object", path, got)}
		}
		var diffs []string
		for k := range w {
			if _, ok := g[k]; !ok {
				diffs = append(diffs, path+"."+k+": missing")
			}
		}
		for k, v := range g {
			wv, ok := w[k]
			if !ok {
				diffs = append(diffs, path+"."+k+": not in the example")
				continue
			}
			diffs = append(diffs, shapeDiffs(path+"."+k, v, wv)...)
		}
		sort.Strings(diffs)
		return diffs
	case []any:
		g, ok := got.([]any)
		if !ok {
			return []string{fmt.Sprintf("%s: got %T, want a list", path, got)}
		}
		var diffs []string
		for i, v := range g {
			diffs = append(diffs, shapeDiffs(fmt.Sprintf("%s[%d]", path, i), v, w[0])...)
		}
		return diffs
	default:
		if fmt.Sprintf("%T", got) != fmt.Sprintf("%T", want) {
			return []string{fmt.Sprintf("%s: got %T, want %T", path, got, want)}
		}
		return nil
	}
}

// decodeLines decodes each non-empty line of s as one JSON value.
func decodeLines(t *testing.T, s string) []any {
	t.Helper()
	var out []any
	for _, line := range strings.Split(strings.TrimSpace(s), "\n") {
		var v any
		if err := json.Unmarshal([]byte(line), &v); err != nil {
			t.Fatalf("line %q: %v", line, err)
		}
		out = append(out, v)
	}
	return out
}

// checkDoc fails t when out, the --json output of a command, doesn't
// have the shape of example name of cliJSONDoc. The watch example is one
// value per line, like its output.
func checkDoc(t *testing.T, name, out string) {
	t.Helper()
	ex, ok := docExamples(t)[name]
	if !ok {
		t.Fatalf("%s has no example %q", cliJSONDoc, name)
	}
	var got, want []any
	if name == "watch" {
		got, want = decodeLines(t, out), decodeLines(t, ex)
	} else {
		var g, w any
		if err := json.Unmarshal([]byte(out), &g); err != nil {
			t.Fatalf("%s output %q: %v", name, out, err)
		}
		if err := json.Unmarshal([]byte(ex), &w); err != nil {
			t.Fatalf("%s example: %v", name, err)
		}
		got, want = []any{g}, []any{w}
	}
	for i, g := range got {
		if diffs := shapeDiffs(name, g, want[0]); len(diffs) > 0 {
			t.Errorf("%s output line %d differs from the example:\n%s\noutput:\n%s", name, i+1, strings.Join(diffs, "\n"), out)
		}
	}
}

// runJSON runs the command and returns its stdout, failing t when the exit
// code isn't want.
func runJSON(t *testing.T, want int, args ...string) string {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := Run(args, &stdout, &stderr); code != want {
		t.Fatalf("%q: exit %d, want %d (stdout %q, stderr %q)", args, code, want, stdout.String(), stderr.String())
	}
	return stdout.String()
}

// decodeInto decodes out into v, failing t on an error.
func decodeInto(t *testing.T, out string, v any) {
	t.Helper()
	if err := json.Unmarshal([]byte(out), v); err != nil {
		t.Fatalf("decode %q: %v", out, err)
	}
}

// TestDocExamplesCoverCommands: every command that prints JSON has an
// example, and every example is valid JSON.
func TestDocExamplesCoverCommands(t *testing.T) {
	examples := docExamples(t)
	for _, name := range []string{"start", "status", "status-report", "answer", "pause", "resume", "cancel", "clean", "watch", "export-proposed", "profile-init", "skill-install", "version"} {
		ex, ok := examples[name]
		if !ok {
			t.Errorf("no example for %s", name)
			continue
		}
		dec := json.NewDecoder(strings.NewReader(ex))
		for dec.More() {
			var v any
			if err := dec.Decode(&v); err != nil {
				t.Errorf("example %s: %v", name, err)
				break
			}
		}
	}
}

// jsonAskScript asks one question with two options.
func jsonAskScript() []fake.Action {
	return []fake.Action{{Agent: []string{"ask", "--question", "Which table?", "--option", "users", "--option", "accounts", "--recommend", "2", "--tried", "read the schema"}}}
}

// jsonWait is how long TestJSONRunCommands waits for the engine.
const jsonWait = 30 * time.Second

// TestJSONRunCommands drives one run through the engine commands with
// --json, against an engine in this process with the fake agent: start,
// status, answer (accepted, then refused), pause, resume, cancel,
// export-proposed and clean.
func TestJSONRunCommands(t *testing.T) {
	home := shortHome(t)
	t.Setenv("XDG_CONFIG_HOME", t.TempDir())
	t.Setenv("GIT_CONFIG_GLOBAL", os.DevNull)
	t.Setenv("GIT_CONFIG_NOSYSTEM", "1")
	for _, k := range []string{"GIT_AUTHOR", "GIT_COMMITTER"} {
		t.Setenv(k+"_NAME", "t")
		t.Setenv(k+"_EMAIL", "t@example.invalid")
	}

	repo := t.TempDir()
	os.WriteFile(filepath.Join(repo, ".conflux.yaml"), []byte("version: 1\ntest:\n  full: \"true\"\n"), 0o644)
	for _, args := range [][]string{{"init", "-q", "-b", "main"}, {"add", "-A"}, {"commit", "-q", "-m", "base"}} {
		if out, err := exec.Command("git", append([]string{"-C", repo}, args...)...).CombinedOutput(); err != nil {
			t.Fatalf("git %v: %v\n%s", args, err, out)
		}
	}
	unit := filepath.Join(t.TempDir(), "demo")
	os.MkdirAll(filepath.Join(unit, "items"), 0o755)
	os.WriteFile(filepath.Join(unit, "UNIT.md"), []byte("---\nstatus: ready\nrepos:\n  app: { path: "+repo+", base: main }\n---\nGoal.\n"), 0o644)
	for _, id := range []string{"a", "b"} {
		os.WriteFile(filepath.Join(unit, "items", id+".md"), []byte("---\nrepo: app\n---\nDo "+id+".\n\n## Acceptance\n\n- ok\n"), 0o644)
	}

	var logs bytes.Buffer
	e := engine.New(home, &logs)
	e.SetConfig(&config.Config{Agent: fake.Name})
	e.RegisterAdapter(fake.Name, fake.New(map[string][]fake.Action{
		"a/1": jsonAskScript(),
		"b/1": {{Sleep: jsonWait}},
	}))
	if err := e.Open(); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- e.Serve(ctx) }()
	defer func() {
		cancel()
		<-done
		if t.Failed() {
			t.Logf("engine log:\n%s", logs.String())
		}
	}()

	out := runJSON(t, 0, "start", "--json", unit)
	checkDoc(t, "start", out)
	var started engine.StartData
	decodeInto(t, out, &started)
	runID := started.RunID

	deadline := time.Now().Add(jsonWait)
	for {
		st, err := engine.ReadStatus(home, runID)
		if err == nil && len(st.Runs) == 1 && len(st.Runs[0].Questions) > 0 {
			break
		}
		if time.Now().After(deadline) {
			ev, _ := os.ReadFile(filepath.Join(engine.RunDir(home, runID), "events.jsonl"))
			t.Fatalf("no question asked; events:\n%s", ev)
		}
		time.Sleep(20 * time.Millisecond)
	}
	checkDoc(t, "status", runJSON(t, 0, "status", runID, "--json"))
	out = runJSON(t, 0, "status", "--report", runID, "--json")
	checkDoc(t, "status-report", out)
	var rep reportResult
	decodeInto(t, out, &rep)
	if written, err := os.ReadFile(rep.Path); err != nil || string(written) != rep.Report {
		t.Errorf("%s holds %q (%v), want the printed report %q", rep.Path, written, err, rep.Report)
	}

	out = runJSON(t, 0, "answer", "--json", runID, "Q-1", "2")
	checkDoc(t, "answer", out)
	var ans answerResult
	decodeInto(t, out, &ans)
	if ans != (answerResult{RunID: runID, QuestionID: "Q-1", Accepted: true}) {
		t.Errorf("answer = %+v", ans)
	}
	out = runJSON(t, 1, "answer", "--json", runID, "Q-1", "1")
	checkDoc(t, "answer", out)
	decodeInto(t, out, &ans)
	if ans.Accepted || ans.Reason == "" {
		t.Errorf("second answer = %+v, want refused with a reason", ans)
	}

	for _, c := range []struct {
		args   []string
		result string
	}{
		{[]string{"pause", runID, "--json"}, "paused"},
		{[]string{"resume", "--json", runID}, "resumed"},
		{[]string{"cancel", "--json", runID}, "cancelled"},
	} {
		out := runJSON(t, 0, c.args...)
		checkDoc(t, c.args[0], out)
		var res controlResult
		decodeInto(t, out, &res)
		if res != (controlResult{RunID: runID, Result: c.result}) {
			t.Errorf("%q: %+v", c.args, res)
		}
	}

	// An accepted proposal, written as the engine keeps one.
	proposed := filepath.Join(engine.RunDir(home, runID), engine.ProposedDir)
	os.MkdirAll(proposed, 0o755)
	os.WriteFile(filepath.Join(proposed, "cache.md"), []byte("---\nrepo: app\n---\nCache.\n"), 0o644)
	to := t.TempDir()
	out = runJSON(t, 0, "export-proposed", "--json", runID, "--to", to)
	checkDoc(t, "export-proposed", out)
	var exported engine.ExportData
	decodeInto(t, out, &exported)
	if want := filepath.Join(to, "items", "cache.md"); len(exported.Files) != 1 || exported.Files[0] != want {
		t.Errorf("exported %v, want [%s]", exported.Files, want)
	}
	os.RemoveAll(proposed)
	if out := runJSON(t, 0, "export-proposed", "--json", runID, "--to", t.TempDir()); !strings.Contains(out, `"files": []`) {
		t.Errorf("no proposals: files should be [], got %s", out)
	}

	runJSON(t, 2, "clean", "--json", runID)
	out = runJSON(t, 0, "clean", "--yes", "--json", runID)
	checkDoc(t, "clean", out)
	var res controlResult
	decodeInto(t, out, &res)
	if res != (controlResult{RunID: runID, Result: "cleaned"}) {
		t.Errorf("clean: %+v", res)
	}
}

// TestJSONFileCommands checks the --json output of the commands that don't
// need the engine: status, version, profile init and watch.
func TestJSONFileCommands(t *testing.T) {
	home := shortHome(t)
	writeStatusRun(t, home)
	checkDoc(t, "status", runJSON(t, 0, "status", "--json"))

	out := runJSON(t, 0, "version", "--json")
	checkDoc(t, "version", out)
	var v versionResult
	decodeInto(t, out, &v)
	if v.Version != Version {
		t.Errorf("version = %q, want %q", v.Version, Version)
	}

	dir := goRepoDir(t)
	for _, write := range []bool{false, true} {
		args := []string{"profile", "init", dir, "--json"}
		if write {
			args = append(args, "--write")
		}
		out := runJSON(t, 0, args...)
		checkDoc(t, "profile-init", out)
		var p profileResult
		decodeInto(t, out, &p)
		if p.Path != filepath.Join(dir, ".conflux.yaml") || p.Written != write || !strings.Contains(p.Draft, "go build ./...") {
			t.Errorf("profile init (write %v) = %+v", write, p)
		}
	}

	writeFollowRun(t, home, "demo-1")
	att := filepath.Join(engine.RunDir(home, "demo-1"), "items", "a", "attempt-1")
	stdout, stderr, stop := runInterruptible(t, []string{"watch", "--json", "demo-1", "a"})
	waitFor(t, "waiting line", func() bool { return strings.Contains(stdout.String(), `"waiting"`) })
	os.MkdirAll(att, 0o755)
	os.WriteFile(filepath.Join(att, TranscriptFile), []byte(`{"kind":"write","text":"a.txt"}`+"\n"), 0o644)
	waitFor(t, "transcript line", func() bool { return strings.Contains(stdout.String(), "[write] a.txt") })
	if code := stop(); code != 0 {
		t.Fatalf("watch: exit %d, stderr %s", code, stderr.String())
	}
	checkDoc(t, "watch", stdout.String())
	want := `{"event":"waiting","attempt":0,"text":""}
{"event":"attempt","attempt":1,"text":""}
{"event":"line","attempt":1,"text":"[write] a.txt"}
`
	if stdout.String() != want {
		t.Errorf("watch output:\n%s\nwant\n%s", stdout.String(), want)
	}
}

// TestSkillInstall: install writes the embedded SKILL.md (to
// ~/.claude/skills/conflux without --dir), does nothing when the file is
// already there, refuses to replace a different file without --force, and
// replaces it with --force.
func TestSkillInstall(t *testing.T) {
	if !bytes.HasPrefix(skill.Content, []byte("---\nname: conflux\n")) {
		t.Fatalf("SKILL.md front matter doesn't start with name: conflux:\n%.80s", skill.Content)
	}
	home := t.TempDir()
	t.Setenv("HOME", home)
	path := filepath.Join(home, ".claude", "skills", "conflux", "SKILL.md")

	out := runJSON(t, 0, "skill", "install", "--json")
	checkDoc(t, "skill-install", out)
	var res skillResult
	decodeInto(t, out, &res)
	if res != (skillResult{Path: path, Written: true}) {
		t.Errorf("install = %+v", res)
	}
	if data, err := os.ReadFile(path); err != nil || !bytes.Equal(data, skill.Content) {
		t.Fatalf("installed file: %v, equal %v", err, bytes.Equal(data, skill.Content))
	}

	decodeInto(t, runJSON(t, 0, "skill", "install", "--json"), &res)
	if res.Written {
		t.Error("second install wrote the file again")
	}

	dir := t.TempDir()
	custom := filepath.Join(dir, "SKILL.md")
	os.WriteFile(custom, []byte("mine\n"), 0o644)
	var stdout, stderr bytes.Buffer
	if code := Run([]string{"skill", "install", "--dir", dir}, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "--force") {
		t.Errorf("install over a different file: exit %d, stderr %q", code, stderr.String())
	}
	if data, _ := os.ReadFile(custom); string(data) != "mine\n" {
		t.Errorf("file replaced without --force: %q", data)
	}
	runJSON(t, 0, "skill", "install", "--dir", dir, "--force")
	if data, _ := os.ReadFile(custom); !bytes.Equal(data, skill.Content) {
		t.Error("--force did not replace the file")
	}

	for _, args := range [][]string{{"skill"}, {"skill", "nope"}, {"skill", "install", "extra"}} {
		runJSON(t, 2, args...)
	}
}
