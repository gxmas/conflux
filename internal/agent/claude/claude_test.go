package claude

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/gxmas/conflux/internal/agent"
)

// fakeClaude records its arguments, stdin and environment into $FAKE_LOG,
// prints $FAKE_STREAM, and exits with $FAKE_EXIT. With FAKE_WAIT=1 it
// instead prints the init record and waits for SIGINT, then prints an
// interrupted result record and exits 0, as Claude Code does (E1 (c)).
const fakeClaude = `#!/bin/sh
printf '%s\n' "$@" > "$FAKE_LOG/args"
env > "$FAKE_LOG/env"
pwd > "$FAKE_LOG/pwd"
if [ -n "$FAKE_WAIT" ]; then
  : > "$FAKE_LOG/stdin"
  trap 'echo INT > "$FAKE_LOG/signal"; kill $child 2>/dev/null; printf "%s\n" "{\"type\":\"result\",\"subtype\":\"error_during_execution\",\"is_error\":true,\"terminal_reason\":\"aborted_tools\",\"session_id\":\"x\",\"total_cost_usd\":0.25}"; exit 0' INT
  sleep 30 &
  child=$!
  echo '{"type":"system","subtype":"init","session_id":"x","model":"m"}'
  wait $child
  exit 3
fi
cat > "$FAKE_LOG/stdin"
cat "$FAKE_STREAM"
exit "${FAKE_EXIT:-0}"
`

type fixture struct {
	t        *testing.T
	bin      string
	log      string
	worktree string
	out      string
	stream   string
}

func newFixture(t *testing.T) *fixture {
	t.Helper()
	dir := t.TempDir()
	f := &fixture{
		t:        t,
		bin:      filepath.Join(dir, "bin"),
		log:      filepath.Join(dir, "log"),
		worktree: filepath.Join(dir, "wt"),
		out:      filepath.Join(dir, "runs", "attempt-1"),
		stream:   filepath.Join(dir, "stream.jsonl"),
	}
	for _, d := range []string{f.bin, f.log, f.worktree} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.WriteFile(filepath.Join(f.bin, "claude"), []byte(fakeClaude), 0o755); err != nil {
		t.Fatal(err)
	}
	f.writeStream("")
	return f
}

func (f *fixture) writeStream(s string) {
	f.t.Helper()
	if err := os.WriteFile(f.stream, []byte(s), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

func (f *fixture) task() agent.Task {
	prompt := filepath.Join(f.out, "..", "prompt.md")
	os.MkdirAll(filepath.Dir(prompt), 0o755)
	if err := os.WriteFile(prompt, []byte("do the item\n"), 0o644); err != nil {
		f.t.Fatal(err)
	}
	return agent.Task{
		Role:           agent.RoleItem,
		ItemID:         "a",
		Worktree:       f.worktree,
		PromptFile:     prompt,
		SystemFile:     "/x/system.md",
		OutDir:         f.out,
		TranscriptPath: filepath.Join(f.out, "transcript.jsonl"),
		PathPrepend:    "/x/confluxbin",
		Model:          "sonnet",
		Env: []string{
			"PATH=" + f.bin + ":/usr/bin:/bin",
			"FAKE_LOG=" + f.log,
			"FAKE_STREAM=" + f.stream,
			"CONFLUX_OUT=" + f.out,
		},
	}
}

func (f *fixture) read(name string) string {
	f.t.Helper()
	data, err := os.ReadFile(filepath.Join(f.log, name))
	if err != nil {
		f.t.Fatal(err)
	}
	return string(data)
}

func (f *fixture) args() []string {
	return strings.Split(strings.TrimSuffix(f.read("args"), "\n"), "\n")
}

func run(t *testing.T, a agent.Adapter, task agent.Task) (agent.Session, []agent.Event, agent.Exit) {
	t.Helper()
	s, err := a.Start(context.Background(), task)
	if err != nil {
		t.Fatal(err)
	}
	var evs []agent.Event
	for e := range s.Events() {
		evs = append(evs, e)
	}
	exit, err := s.Wait()
	if err != nil {
		t.Fatal(err)
	}
	return s, evs, exit
}

const stream = `{"type":"system","subtype":"hook_started"}
{"type":"system","subtype":"init","session_id":"SID","model":"claude-sonnet-5-5"}
{"type":"assistant","message":{"content":[{"type":"text","text":"Pushing."},{"type":"tool_use","name":"Bash","input":{"command":"git push origin HEAD"}}]}}
{"type":"user","message":{"content":[{"type":"tool_result","content":"Permission to use Bash with command git push origin HEAD has been denied.","is_error":true}]}}
not json
{"type":"result","subtype":"success","is_error":false,"session_id":"SID","total_cost_usd":0.5,"result":"done","terminal_reason":"completed","permission_denials":[{"tool_name":"Bash","tool_input":{"command":"git push origin HEAD"}}]}`

func TestStartArgsStdinAndEvents(t *testing.T) {
	f := newFixture(t)
	task := f.task()
	task.ReadOnlyDirs = []string{"/snap/lib"}
	task.CostLimitUSD = 2.5
	a := New("")
	s0, err := a.Start(context.Background(), task)
	if err != nil {
		t.Fatal(err)
	}
	sid := s0.ResumeToken()
	for range s0.Events() {
	}
	s0.Wait()
	if !regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-4[0-9a-f]{3}-[89ab][0-9a-f]{3}-[0-9a-f]{12}$`).MatchString(sid) {
		t.Fatalf("session ID %q is not a v4 UUID", sid)
	}
	settings := filepath.Join(f.out, SettingsFile)
	want := []string{
		"-p", "--output-format", "stream-json", "--verbose",
		"--session-id", sid,
		"--append-system-prompt-file", "/x/system.md",
		"--settings", settings,
		"--add-dir", "/snap/lib",
		"--model", "sonnet",
		"--max-budget-usd", "2.5",
	}
	if got := f.args(); !slices.Equal(got, want) {
		t.Fatalf("args\n got %q\nwant %q", got, want)
	}
	if got := f.read("stdin"); got != "do the item\n" {
		t.Fatalf("stdin = %q", got)
	}
	if got := strings.TrimSpace(f.read("pwd")); got != f.worktree {
		if r, _ := filepath.EvalSymlinks(f.worktree); got != r {
			t.Fatalf("pwd = %q, want %q", got, f.worktree)
		}
	}

	// Events and cost, with a canned stream.
	f.writeStream(strings.ReplaceAll(stream, "SID", "other-session"))
	_, evs, exit := run(t, a, task)
	kinds := []string{}
	for _, e := range evs {
		kinds = append(kinds, e.Kind)
	}
	wantKinds := []string{KindSystem, KindInit, KindWarning, KindText, KindTool, KindToolResult, KindOutput, KindDenied, KindResult}
	if !slices.Equal(kinds, wantKinds) {
		t.Fatalf("kinds\n got %q\nwant %q", kinds, wantKinds)
	}
	if evs[4].Text != "Bash: git push origin HEAD" || evs[7].Text != "Bash: git push origin HEAD" {
		t.Errorf("tool/denied texts: %q, %q", evs[4].Text, evs[7].Text)
	}
	res := evs[len(evs)-1]
	if res.CostUSD != 0.5 || res.Text != "success (completed): done" || len(res.Raw) == 0 {
		t.Errorf("result event = %+v", res)
	}
	if exit.Code != 0 || exit.CostUSD != 0.5 || exit.Interrupted {
		t.Errorf("exit = %+v", exit)
	}
	tr, err := os.ReadFile(task.TranscriptPath)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(tr), `"total_cost_usd":0.5`) || !strings.Contains(string(tr), "not json") {
		t.Errorf("transcript lacks the stream:\n%s", tr)
	}
}

func TestNeverSkipsPermissions(t *testing.T) {
	for _, resume := range []string{"", "tok"} {
		task := agent.Task{ResumeToken: resume, Model: "m", CostLimitUSD: 1, ReadOnlyDirs: []string{"/a"}}
		for _, a := range Args(task, "sid", "/s.json") {
			if strings.Contains(a, "dangerously") || strings.Contains(a, "bypass") {
				t.Fatalf("argument %q", a)
			}
		}
	}
}

func TestSettingsDenyRules(t *testing.T) {
	f := newFixture(t)
	task := f.task()
	task.ReadOnlyDirs = []string{"/snap/lib"}
	task.Policy = agent.Policy{
		WriteDirs:    []string{f.worktree, "/cache/go", "/repo/.git"},
		ReadDirs:     []string{"/snap/lib", "/snap/other"},
		DenyCommands: []string{"git push", "git remote", "gh", "git config --global", "Bash(rm -rf /:*)", "rm * /*", " "},
		AllowHosts:   []string{"proxy.golang.org"},
	}
	run(t, New(""), task)
	data, err := os.ReadFile(filepath.Join(f.out, SettingsFile))
	if err != nil {
		t.Fatal(err)
	}
	var s Settings
	if err := json.Unmarshal(data, &s); err != nil {
		t.Fatal(err)
	}
	wantDeny := []string{
		"Bash(git push:*)", "Bash(git remote:*)", "Bash(gh:*)", "Bash(git config --global:*)", "Bash(rm -rf /:*)", "Bash(rm * /*)",
		"Edit(//snap/lib/**)", "Edit(//snap/other/**)",
	}
	if !slices.Equal(s.Permissions.Deny, wantDeny) {
		t.Errorf("deny\n got %q\nwant %q", s.Permissions.Deny, wantDeny)
	}
	if !slices.Contains(s.Permissions.Allow, "Bash") || !slices.Contains(s.Permissions.Allow, "Edit") ||
		!slices.Contains(s.Permissions.Allow, "WebFetch(domain:proxy.golang.org)") {
		t.Errorf("allow = %q", s.Permissions.Allow)
	}
	if want := []string{"/cache/go", "/repo/.git"}; !slices.Equal(s.Permissions.AdditionalDirectories, want) {
		t.Errorf("additionalDirectories = %q", s.Permissions.AdditionalDirectories)
	}
	args := f.args()
	var addDirs []string
	for i, a := range args {
		if a == "--add-dir" {
			addDirs = append(addDirs, args[i+1])
		}
	}
	if want := []string{"/snap/lib", "/snap/other"}; !slices.Equal(addDirs, want) {
		t.Errorf("--add-dir %q", addDirs)
	}
}

func TestEnvironment(t *testing.T) {
	t.Setenv("GH_TOKEN", "secret-gh")
	t.Setenv("SSH_AUTH_SOCK", "/tmp/agent.sock")
	t.Setenv("AWS_SECRET_ACCESS_KEY", "secret-aws")
	t.Setenv("ANTHROPIC_API_KEY", "sk-test")
	t.Setenv("HOME", "/home/tester")
	for _, k := range CredentialEnv[1:] {
		t.Setenv(k, "")
		os.Unsetenv(k)
	}
	f := newFixture(t)
	task := f.task()
	run(t, New(""), task)
	env := map[string]string{}
	for _, l := range strings.Split(f.read("env"), "\n") {
		if k, v, ok := strings.Cut(l, "="); ok {
			env[k] = v
		}
	}
	for _, k := range []string{"GH_TOKEN", "SSH_AUTH_SOCK", "AWS_SECRET_ACCESS_KEY"} {
		if _, ok := env[k]; ok {
			t.Errorf("%s reached claude", k)
		}
	}
	if env["HOME"] != "/home/tester" || env["ANTHROPIC_API_KEY"] != "sk-test" || env["CONFLUX_OUT"] != f.out {
		t.Errorf("env = %v", env)
	}
	if want := "/x/confluxbin:" + f.bin + ":/usr/bin:/bin"; env["PATH"] != want {
		t.Errorf("PATH = %q, want %q", env["PATH"], want)
	}

	// Env alone: nothing beyond the task's Env, HOME, PATH and credentials.
	got := Env(agent.Task{Env: []string{"A=1"}})
	var keys []string
	for _, kv := range got {
		k, _, _ := strings.Cut(kv, "=")
		keys = append(keys, k)
	}
	if want := []string{"A", "HOME", "ANTHROPIC_API_KEY", "PATH"}; !slices.Equal(keys, want) {
		t.Errorf("Env keys = %q, want %q", keys, want)
	}
}

func TestResume(t *testing.T) {
	f := newFixture(t)
	a := New(filepath.Join(f.bin, "claude"))
	first := f.task()
	f.writeStream(`{"type":"result","subtype":"success","session_id":"tok-1","total_cost_usd":0.25}` + "\n")
	first.ResumeToken = "tok-1" // a session this adapter instance hasn't seen
	first.ResumeMessage = "earlier answer"
	_, _, exit := run(t, a, first)
	if exit.CostUSD != 0.25 {
		t.Fatalf("first cost = %v", exit.CostUSD)
	}

	task := f.task()
	task.ResumeToken = "tok-1"
	task.ResumeMessage = "Answer: use option B"
	task.SystemFile = ""
	task.Model = ""
	f.writeStream(`{"type":"result","subtype":"success","session_id":"tok-1","total_cost_usd":0.75}`)
	s, _, exit := run(t, a, task)
	want := []string{"-p", "--output-format", "stream-json", "--verbose", "--resume", "tok-1", "--settings", filepath.Join(f.out, SettingsFile)}
	if got := f.args(); !slices.Equal(got, want) {
		t.Fatalf("args\n got %q\nwant %q", got, want)
	}
	if got := f.read("stdin"); got != "Answer: use option B" {
		t.Errorf("stdin = %q", got)
	}
	if s.ResumeToken() != "tok-1" {
		t.Errorf("ResumeToken = %q", s.ResumeToken())
	}
	// total_cost_usd is cumulative for the session: this run cost 0.5.
	if exit.CostUSD != 0.5 {
		t.Errorf("resumed cost = %v, want 0.5", exit.CostUSD)
	}

	// A new adapter (an engine restart) finds the last total in the transcript.
	f.writeStream(`{"type":"result","subtype":"success","session_id":"tok-1","total_cost_usd":1.0}`)
	_, _, exit = run(t, New(""), task)
	if exit.CostUSD != 0.25 {
		t.Errorf("cost after restart = %v, want 0.25", exit.CostUSD)
	}
}

func TestBudgetExceeded(t *testing.T) {
	f := newFixture(t)
	task := f.task()
	task.Env = append(task.Env, "FAKE_EXIT=1")
	f.writeStream(`{"type":"result","subtype":"error_max_budget_usd","is_error":true,"terminal_reason":"budget_exhausted","errors":["Reached maximum budget ($0.01)"],"total_cost_usd":0.044959}`)
	_, evs, exit := run(t, New(""), task)
	if exit.Code != 1 || exit.CostUSD != 0.044959 || exit.Interrupted {
		t.Errorf("exit = %+v", exit)
	}
	last := evs[len(evs)-1]
	if last.Kind != KindResult || !strings.HasPrefix(last.Text, SubtypeBudgetExceeded+" (budget_exhausted): Reached maximum budget") {
		t.Errorf("last event = %+v", last)
	}
}

func TestStopSendsSIGINT(t *testing.T) {
	f := newFixture(t)
	task := f.task()
	task.Env = append(task.Env, "FAKE_WAIT=1")
	s, err := New("").Start(context.Background(), task)
	if err != nil {
		t.Fatal(err)
	}
	// Wait for the init record, then stop.
	var evs []agent.Event
	for e := range s.Events() {
		evs = append(evs, e)
		if e.Kind == KindInit {
			break
		}
	}
	start := time.Now()
	s.Stop(agent.StopGraceful)
	s.Stop(agent.StopNow) // idempotent
	for e := range s.Events() {
		evs = append(evs, e)
	}
	exit, err := s.Wait()
	if err != nil {
		t.Fatal(err)
	}
	if time.Since(start) > 5*time.Second {
		t.Errorf("stop took %v; SIGINT should be enough", time.Since(start))
	}
	if got := strings.TrimSpace(f.read("signal")); got != "INT" {
		t.Errorf("signal = %q", got)
	}
	if exit.Code != 0 || !exit.Interrupted || exit.CostUSD != 0.25 {
		t.Errorf("exit = %+v", exit)
	}
	if last := evs[len(evs)-1]; last.Kind != KindResult || !strings.HasPrefix(last.Text, SubtypeInterrupted) {
		t.Errorf("last event = %+v", last)
	}
	s.Stop(agent.StopNow) // safe after the end
}

func TestStopEscalatesToSIGTERM(t *testing.T) {
	old := termGrace
	termGrace = 100 * time.Millisecond
	defer func() { termGrace = old }()
	f := newFixture(t)
	script := "#!/bin/sh\ntrap 'echo INT >> \"$FAKE_LOG/signal\"' INT\ntrap 'echo TERM >> \"$FAKE_LOG/signal\"; exit 143' TERM\necho '{\"type\":\"system\",\"subtype\":\"init\"}'\nwhile :; do sleep 0.05; done\n"
	if err := os.WriteFile(filepath.Join(f.bin, "claude"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	s, err := New("").Start(ctx, f.task())
	if err != nil {
		t.Fatal(err)
	}
	for e := range s.Events() {
		if e.Kind == KindInit {
			break
		}
	}
	cancel() // context cancellation stops the session
	for range s.Events() {
	}
	exit, err := s.Wait()
	if err != nil {
		t.Fatal(err)
	}
	if got := f.read("signal"); got != "INT\nTERM\n" {
		t.Errorf("signals = %q", got)
	}
	if exit.Code != 143 || !exit.Interrupted {
		t.Errorf("exit = %+v", exit)
	}
}

func TestCapabilitiesAndStartErrors(t *testing.T) {
	a := New("")
	c := a.Capabilities()
	if a.Name() != "claude" || !c.Resume || !c.CostReport || c.NativeSandbox || !slices.Equal(c.Hosts, []string{"api.anthropic.com"}) {
		t.Errorf("capabilities = %+v", c)
	}
	f := newFixture(t)
	for name, mod := range map[string]func(*agent.Task){
		"no worktree":       func(t *agent.Task) { t.Worktree = "" },
		"no prompt":         func(t *agent.Task) { t.PromptFile = "" },
		"resume no message": func(t *agent.Task) { t.ResumeToken = "x"; t.PromptFile = "" },
		"no binary":         func(t *agent.Task) { t.Env = []string{"PATH=/nonexistent"} },
	} {
		task := f.task()
		mod(&task)
		if _, err := New("claude-not-installed-xyz").Start(context.Background(), task); err == nil {
			t.Errorf("%s: no error", name)
		}
	}
}
