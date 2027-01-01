package agentcli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
)

const goodReport = `# Report

## Built
- the thing

## Decisions
none

## Deviations
none

## Left out
- retries: proposed as "Add retries"
- the config format: asked as a question

## Overlap
none

## Risks
none

## For review
none

## Owned files
none

## Tests
go test ./... passed
`

// session sets up a git worktree with a base commit and an output folder,
// and points the conflux-agent environment at them.
type session struct {
	t        *testing.T
	worktree string
	out      string
	base     string
}

func newSession(t *testing.T) *session {
	t.Helper()
	s := &session{t: t, worktree: t.TempDir(), out: filepath.Join(t.TempDir(), "attempt-1")}
	s.git("init", "-q")
	s.write("a.txt", "one\n")
	s.git("add", "a.txt")
	s.git("commit", "-q", "-m", "base")
	s.base = strings.TrimSpace(s.git("rev-parse", "HEAD"))
	t.Setenv(EnvOut, s.out)
	t.Setenv(EnvWorktree, s.worktree)
	t.Setenv(EnvBase, s.base)
	return s
}

func (s *session) git(args ...string) string {
	s.t.Helper()
	cmd := exec.Command("git", append([]string{"-C", s.worktree,
		"-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false"}, args...)...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		s.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
	return string(out)
}

func (s *session) write(name, content string) {
	s.t.Helper()
	if err := os.WriteFile(filepath.Join(s.worktree, name), []byte(content), 0o644); err != nil {
		s.t.Fatal(err)
	}
}

func (s *session) commit() {
	s.t.Helper()
	s.write("b.txt", "two\n")
	s.git("add", "b.txt")
	s.git("commit", "-q", "-m", "work")
}

// file writes content to a temp file outside the worktree and returns its path.
func file(t *testing.T, name, content string) string {
	t.Helper()
	p := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func run(args ...string) (code int, stdout, stderr string) {
	var o, e bytes.Buffer
	code = Run(args, &o, &e)
	return code, o.String(), e.String()
}

func readOutcome(t *testing.T, dir string) Outcome {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(dir, OutcomeFile))
	if err != nil {
		t.Fatalf("outcome.json: %v", err)
	}
	var o Outcome
	if err := json.Unmarshal(data, &o); err != nil {
		t.Fatalf("outcome.json: %v\n%s", err, data)
	}
	return o
}

func wantRefusal(t *testing.T, code int, stderr string, contains ...string) {
	t.Helper()
	if code != 2 {
		t.Fatalf("exit code = %d, want 2 (stderr %q)", code, stderr)
	}
	for _, c := range contains {
		if !strings.Contains(stderr, c) {
			t.Errorf("stderr = %q, want it to contain %q", stderr, c)
		}
	}
}

func noOutcome(t *testing.T, dir string) {
	t.Helper()
	if _, err := os.Stat(filepath.Join(dir, OutcomeFile)); err == nil {
		t.Errorf("outcome.json written despite the refusal")
	}
}

func propose(t *testing.T, title string) {
	t.Helper()
	if code, _, stderr := run("propose", "--title", title, "--spec", file(t, "spec.md", "## Goal\nx\n")); code != 0 {
		t.Fatalf("propose: exit %d: %s", code, stderr)
	}
}

// ---- done ----

func TestDoneAccepts(t *testing.T) {
	s := newSession(t)
	s.commit()
	propose(t, "Add retries")
	code, stdout, stderr := run("done", "--report", file(t, "r.md", goodReport))
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if stderr != "" {
		t.Errorf("stderr = %q, want empty", stderr)
	}
	if !strings.Contains(stdout, "Done recorded") {
		t.Errorf("stdout = %q", stdout)
	}
	o := readOutcome(t, s.out)
	if o.Kind != "done" || o.Report != ReportFile || o.NoChange {
		t.Errorf("outcome = %+v", o)
	}
	got, _ := os.ReadFile(filepath.Join(s.out, ReportFile))
	if string(got) != goodReport {
		t.Errorf("report.md differs from the input")
	}
}

func TestDoneIgnoresUntrackedFiles(t *testing.T) {
	s := newSession(t)
	s.commit()
	propose(t, "Add retries")
	s.write("scratch.log", "x")
	if code, _, stderr := run("done", "--report", file(t, "r.md", goodReport)); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
}

func TestDoneRefusesMissingSections(t *testing.T) {
	s := newSession(t)
	s.commit()
	propose(t, "Add retries")
	report := strings.Replace(goodReport, "## Risks\nnone\n", "", 1)
	report = strings.Replace(report, "## For review\n", "## Review\n", 1)
	code, _, stderr := run("done", "--report", file(t, "r.md", report))
	wantRefusal(t, code, stderr, "missing these sections", "## Risks", "## For review")
	noOutcome(t, s.out)
}

func TestDoneSectionInCodeFenceDoesNotCount(t *testing.T) {
	s := newSession(t)
	s.commit()
	propose(t, "Add retries")
	report := strings.Replace(goodReport, "## Tests\ngo test ./... passed\n", "```\n## Tests\n```\n", 1)
	code, _, stderr := run("done", "--report", file(t, "r.md", report))
	wantRefusal(t, code, stderr, "## Tests")
}

func TestDoneRefusesLeftOutWithoutProposalOrQuestion(t *testing.T) {
	s := newSession(t)
	s.commit()
	// No proposal "Add retries" was made, so that bullet names nothing.
	code, _, stderr := run("done", "--report", file(t, "r.md", goodReport))
	wantRefusal(t, code, stderr, `"Left out"`, `retries: proposed as \"Add retries\"`, "no proposals have been made yet")
	if strings.Contains(stderr, "config format") {
		t.Errorf("the question bullet was refused: %q", stderr)
	}
	noOutcome(t, s.out)
}

func TestDoneLeftOutNoneAccepted(t *testing.T) {
	s := newSession(t)
	s.commit()
	report := strings.Replace(goodReport,
		"- retries: proposed as \"Add retries\"\n- the config format: asked as a question\n", "- none\n", 1)
	if code, _, stderr := run("done", "--report", file(t, "r.md", report)); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
}

func TestDoneRefusesUncommittedChanges(t *testing.T) {
	s := newSession(t)
	s.commit()
	propose(t, "Add retries")
	s.write("a.txt", "changed\n")
	code, _, stderr := run("done", "--report", file(t, "r.md", goodReport))
	wantRefusal(t, code, stderr, "uncommitted changes", "a.txt", "commit them")
	noOutcome(t, s.out)
}

// TestDoneIntegratorSkipsCommitCheck: the integrator's resolution is left
// uncommitted, with no commits since the base, and done accepts it.
func TestDoneIntegratorSkipsCommitCheck(t *testing.T) {
	s := newSession(t)
	t.Setenv(EnvRole, "integrator")
	s.write("a.txt", "resolved\n")
	propose(t, "Add retries")
	if code, _, stderr := run("done", "--report", file(t, "r.md", goodReport)); code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if o := readOutcome(t, s.out); o.Kind != "done" {
		t.Errorf("outcome = %+v", o)
	}
}

func TestDoneRefusesZeroCommits(t *testing.T) {
	s := newSession(t)
	propose(t, "Add retries")
	code, _, stderr := run("done", "--report", file(t, "r.md", goodReport))
	wantRefusal(t, code, stderr, "no commits", s.base, "--no-change --reason")
	noOutcome(t, s.out)
}

func TestDoneNoChange(t *testing.T) {
	s := newSession(t)
	propose(t, "Add retries")
	code, _, stderr := run("done", "--report", file(t, "r.md", goodReport), "--no-change", "--reason", "already done upstream")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	o := readOutcome(t, s.out)
	if o.Kind != "done" || !o.NoChange || o.Reason != "already done upstream" {
		t.Errorf("outcome = %+v", o)
	}
}

func TestDoneNoChangeNeedsReason(t *testing.T) {
	s := newSession(t)
	code, _, stderr := run("done", "--report", file(t, "r.md", goodReport), "--no-change")
	wantRefusal(t, code, stderr, "--no-change needs --reason")
	noOutcome(t, s.out)
}

func TestDoneReasonWithoutNoChange(t *testing.T) {
	newSession(t)
	code, _, stderr := run("done", "--report", file(t, "r.md", goodReport), "--reason", "x")
	wantRefusal(t, code, stderr, "--reason is only used with --no-change")
}

func TestDoneRefusesMissingReportFile(t *testing.T) {
	s := newSession(t)
	code, _, stderr := run("done")
	wantRefusal(t, code, stderr, "--report is required")
	code, _, stderr = run("done", "--report", filepath.Join(s.out, "nope.md"))
	wantRefusal(t, code, stderr, "cannot read --report file")
	code, _, stderr = run("done", "--report", file(t, "r.md", " \n"))
	wantRefusal(t, code, stderr, "is empty")
}

func TestDoneWarnsOnLongReport(t *testing.T) {
	s := newSession(t)
	s.commit()
	propose(t, "Add retries")
	report := goodReport + strings.Repeat("more detail\n", ReportSoftLimit)
	code, _, stderr := run("done", "--report", file(t, "r.md", report))
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if !strings.Contains(stderr, "warning") || !strings.Contains(stderr, fmt.Sprint(ReportSoftLimit)) {
		t.Errorf("stderr = %q, want a warning naming the limit", stderr)
	}
	if readOutcome(t, s.out).Kind != "done" {
		t.Errorf("long report not accepted")
	}
}

func TestDoneRefusesWithoutEnvironment(t *testing.T) {
	s := newSession(t)
	s.commit()
	propose(t, "Add retries")
	t.Setenv(EnvWorktree, "")
	code, _, stderr := run("done", "--report", file(t, "r.md", goodReport))
	wantRefusal(t, code, stderr, EnvWorktree+" is not set")
	t.Setenv(EnvOut, "")
	code, _, stderr = run("done", "--report", file(t, "r.md", goodReport))
	wantRefusal(t, code, stderr, EnvOut+" is not set")
}

// ---- ask ----

func TestAsk(t *testing.T) {
	s := newSession(t)
	code, stdout, stderr := run("ask", "--question", "Which format?", "--option", "YAML", "--option", "TOML",
		"--recommend", "1", "--tried", "read the design")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if stdout != AskReply+"\n" {
		t.Errorf("stdout = %q, want %q", stdout, AskReply)
	}
	o := readOutcome(t, s.out)
	if o.Kind != "ask" || o.Question != "Which format?" || len(o.Options) != 2 || o.Options[1] != "TOML" ||
		o.Recommend != 1 || o.Tried != "read the design" {
		t.Errorf("outcome = %+v", o)
	}
}

func TestAskRefusals(t *testing.T) {
	newSession(t)
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"no question", []string{"--option", "a", "--recommend", "1", "--tried", "x"}, "--question is required"},
		{"no options", []string{"--question", "q", "--recommend", "1", "--tried", "x"}, "at least one --option"},
		{"blank option", []string{"--question", "q", "--option", " ", "--recommend", "1", "--tried", "x"}, "--option number 1 is blank"},
		{"recommend out of range", []string{"--question", "q", "--option", "a", "--recommend", "2", "--tried", "x"}, "from 1 to 1; got 2"},
		{"no recommend", []string{"--question", "q", "--option", "a", "--tried", "x"}, "--recommend must be"},
		{"no tried", []string{"--question", "q", "--option", "a", "--recommend", "1"}, "--tried is required"},
		{"stray argument", []string{"--question", "q", "extra"}, `unexpected argument "extra"`},
		{"unknown flag", []string{"--bogus"}, "flag provided but not defined"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, _, stderr := run(append([]string{"ask"}, c.args...)...)
			wantRefusal(t, code, stderr, c.want)
		})
	}
}

// ---- propose ----

func TestPropose(t *testing.T) {
	s := newSession(t)
	spec := file(t, "spec.md", "## Goal\nRetry failed fetches.")
	code, stdout, stderr := run("propose", "--title", `Add "retries"`, "--spec", spec,
		"--depends-on", "12", "--depends-on", "13", "--repo", "lib")
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if !strings.Contains(stdout, "Proposal 1 recorded") {
		t.Errorf("stdout = %q", stdout)
	}
	got, err := os.ReadFile(filepath.Join(s.out, ProposalsDir, "1.md"))
	if err != nil {
		t.Fatal(err)
	}
	want := "---\ntitle: \"Add \\\"retries\\\"\"\nrepo: \"lib\"\ndepends_on: [\"12\",\"13\"]\n---\n## Goal\nRetry failed fetches.\n"
	if string(got) != want {
		t.Errorf("proposal =\n%s\nwant\n%s", got, want)
	}
	if _, err := os.Stat(filepath.Join(s.out, OutcomeFile)); err == nil {
		t.Errorf("propose wrote outcome.json")
	}

	code, stdout, stderr = run("propose", "--title", "Second", "--spec", spec)
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	got, _ = os.ReadFile(filepath.Join(s.out, ProposalsDir, "2.md"))
	if !strings.HasPrefix(string(got), "---\ntitle: \"Second\"\ndepends_on: []\n---\n") {
		t.Errorf("second proposal =\n%s", got)
	}
	titles, err := proposalTitles(s.out)
	if err != nil || len(titles) != 2 || titles[0] != `Add "retries"` || titles[1] != "Second" {
		t.Errorf("proposalTitles = %q, %v", titles, err)
	}
}

func TestProposeRefusals(t *testing.T) {
	newSession(t)
	spec := file(t, "spec.md", "## Goal\nx\n")
	propose(t, "Taken")
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"no title", []string{"--spec", spec}, "--title is required"},
		{"multi-line title", []string{"--title", "a\nb", "--spec", spec}, "--title must be a single line"},
		{"no spec", []string{"--title", "t"}, "--spec is required"},
		{"empty spec", []string{"--title", "t", "--spec", file(t, "e.md", "")}, "is empty"},
		{"duplicate title", []string{"--title", "taken", "--spec", spec}, `a proposal titled "Taken" already exists`},
		{"blank depends-on", []string{"--title", "t", "--spec", spec, "--depends-on", ""}, "--depends-on is required"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, _, stderr := run(append([]string{"propose"}, c.args...)...)
			wantRefusal(t, code, stderr, c.want)
		})
	}
}

// ---- resolve ----

func TestResolve(t *testing.T) {
	s := newSession(t)
	for _, args := range [][]string{
		{"--file", "go.mod", "--kind", "mechanical", "--note", "kept both requires"},
		{"--file", "main.go", "--kind", "intent", "--note", "both change the default"},
	} {
		if code, _, stderr := run(append([]string{"resolve"}, args...)...); code != 0 {
			t.Fatalf("exit %d: %s", code, stderr)
		}
	}
	data, err := os.ReadFile(filepath.Join(s.out, ResolutionsFile))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 2 {
		t.Fatalf("resolutions.jsonl has %d lines, want 2:\n%s", len(lines), data)
	}
	var r Resolution
	if err := json.Unmarshal([]byte(lines[1]), &r); err != nil {
		t.Fatal(err)
	}
	if r != (Resolution{File: "main.go", Kind: "intent", Note: "both change the default"}) {
		t.Errorf("resolution = %+v", r)
	}
	if _, err := os.Stat(filepath.Join(s.out, OutcomeFile)); err == nil {
		t.Errorf("resolve wrote outcome.json")
	}
}

func TestResolveRefusals(t *testing.T) {
	newSession(t)
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"no file", []string{"--kind", "mechanical", "--note", "n"}, "--file is required"},
		{"bad kind", []string{"--file", "f", "--kind", "easy", "--note", "n"}, `--kind must be one of mechanical, compatible or intent; got "easy"`},
		{"no note", []string{"--file", "f", "--kind", "compatible"}, "--note is required"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, _, stderr := run(append([]string{"resolve"}, c.args...)...)
			wantRefusal(t, code, stderr, c.want)
		})
	}
}

// ---- verdict ----

func TestVerdict(t *testing.T) {
	for _, tc := range []struct {
		verdict string
		args    func(f string) []string
	}{
		{"pass", func(f string) []string { return []string{"verdict", "pass", "--findings", f} }},
		{"fail", func(f string) []string { return []string{"verdict", "--findings", f, "fail"} }},
	} {
		t.Run(tc.verdict, func(t *testing.T) {
			s := newSession(t)
			f := file(t, "findings.md", "- acceptance point 2 is not met\n")
			if code, _, stderr := run(tc.args(f)...); code != 0 {
				t.Fatalf("exit %d: %s", code, stderr)
			}
			o := readOutcome(t, s.out)
			if o.Kind != "verdict" || o.Verdict != tc.verdict || o.Findings != FindingsFile {
				t.Errorf("outcome = %+v", o)
			}
			got, _ := os.ReadFile(filepath.Join(s.out, FindingsFile))
			if string(got) != "- acceptance point 2 is not met\n" {
				t.Errorf("findings.md = %q", got)
			}
		})
	}
}

func TestVerdictRefusals(t *testing.T) {
	s := newSession(t)
	f := file(t, "findings.md", "ok\n")
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"bad verdict", []string{"maybe", "--findings", f}, `the verdict must be pass or fail; got "maybe"`},
		{"no verdict", []string{"--findings", f}, "give exactly one verdict"},
		{"no findings", []string{"pass"}, "--findings is required"},
		{"two verdicts", []string{"pass", "fail", "--findings", f}, `unexpected argument "fail"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, _, stderr := run(append([]string{"verdict"}, c.args...)...)
			wantRefusal(t, code, stderr, c.want)
		})
	}
	noOutcome(t, s.out)
}

// ---- rework ----

func TestRework(t *testing.T) {
	s := newSession(t)
	code, stdout, stderr := run("rework", "--notes", file(t, "notes.md", "- rename Foo to Bar\n"))
	if code != 0 {
		t.Fatalf("exit %d: %s", code, stderr)
	}
	if strings.TrimSpace(stdout) != ReworkReply {
		t.Errorf("stdout = %q", stdout)
	}
	if o := readOutcome(t, s.out); o.Kind != "rework" || o.Notes != NotesFile {
		t.Errorf("outcome = %+v", o)
	}
	if got, _ := os.ReadFile(filepath.Join(s.out, NotesFile)); string(got) != "- rename Foo to Bar\n" {
		t.Errorf("notes.md = %q", got)
	}
}

func TestReworkRefusals(t *testing.T) {
	s := newSession(t)
	cases := []struct {
		name string
		args []string
		want string
	}{
		{"no notes", nil, "--notes is required"},
		{"empty notes", []string{"--notes", file(t, "n.md", " \n")}, "is empty"},
		{"extra argument", []string{"--notes", file(t, "n.md", "x\n"), "now"}, `unexpected argument "now"`},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			code, _, stderr := run(append([]string{"rework"}, c.args...)...)
			wantRefusal(t, code, stderr, c.want)
		})
	}
	noOutcome(t, s.out)
}

// ---- top level ----

func TestUnknownAndMissingCommand(t *testing.T) {
	code, _, stderr := run()
	wantRefusal(t, code, stderr, "usage: conflux-agent")
	code, _, stderr = run("finish")
	wantRefusal(t, code, stderr, `unknown command "finish"`)
}

func TestHelp(t *testing.T) {
	if code, stdout, _ := run("help"); code != 0 || !strings.Contains(stdout, "done --report") {
		t.Errorf("help: exit %d, stdout %q", code, stdout)
	}
	if code, _, _ := run("done", "-h"); code != 0 {
		t.Errorf("done -h: exit %d, want 0", code)
	}
}

func TestIsNone(t *testing.T) {
	for entry, want := range map[string]bool{
		"none": true, "None.": true, "Nothing": true, " nothing. ": true,
		"none yet": false, "the parser": false, "": false,
	} {
		if got := IsNone(entry); got != want {
			t.Errorf("IsNone(%q) = %v, want %v", entry, got, want)
		}
	}
}
