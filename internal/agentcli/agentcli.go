// Package agentcli implements the conflux-agent command. Agents call it to
// report their results. It only checks its input and writes files into the
// attempt's output folder, named by $CONFLUX_OUT; it never talks to the
// engine. The engine reads the folder when the agent exits.
//
// Files written into $CONFLUX_OUT:
//
//	outcome.json       {"kind":"done"|"ask"|"verdict"|"rework", ...}; the last call wins
//	report.md          the item report (done)
//	findings.md        the verifier's findings (verdict)
//	notes.md           the integrator's notes for the item agent (rework)
//	proposals/<n>.md   proposed items: front matter (title, repo, depends_on), body spec
//	resolutions.jsonl  one {"file","kind","note"} line per resolved conflict
package agentcli

import (
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"github.com/gxmas/conflux/internal/agent"
)

// Environment variables the engine sets for every agent session, but
// EnvRole, set only for integrator sessions.
const (
	EnvOut      = "CONFLUX_OUT"      // the attempt's output folder
	EnvWorktree = "CONFLUX_WORKTREE" // the item's worktree
	EnvBase     = "CONFLUX_BASE"     // the commit the item started from
	EnvRole     = "CONFLUX_ROLE"     // the session's agent.Role
)

// Output file names inside $CONFLUX_OUT.
const (
	OutcomeFile     = "outcome.json"
	ReportFile      = "report.md"
	FindingsFile    = "findings.md"
	NotesFile       = "notes.md"
	ProposalsDir    = "proposals"
	ResolutionsFile = "resolutions.jsonl"
)

// ReportSoftLimit is the report length, in lines, above which done warns.
const ReportSoftLimit = 150

// RequiredSections are the "##" sections every report must have, in order.
var RequiredSections = []string{
	"Built", "Decisions", "Deviations", "Left out", "Overlap",
	"Risks", "For review", "Owned files", "Tests",
}

// AskReply is what ask prints after recording a question.
const AskReply = "Question recorded. End your session now."

// ReworkReply is what rework prints after recording the notes.
const ReworkReply = "Rework recorded. End your session now."

// Outcome is the content of outcome.json. Fields not used by a kind are
// left out.
type Outcome struct {
	Kind string `json:"kind"` // "done", "ask", "verdict" or "rework"

	// done
	Report   string `json:"report,omitempty"`
	NoChange bool   `json:"no_change,omitempty"`
	Reason   string `json:"reason,omitempty"`

	// ask
	Question  string   `json:"question,omitempty"`
	Options   []string `json:"options,omitempty"`
	Recommend int      `json:"recommend,omitempty"` // 1-based index into Options
	Tried     string   `json:"tried,omitempty"`

	// verdict
	Verdict  string `json:"verdict,omitempty"` // "pass" or "fail"
	Findings string `json:"findings,omitempty"`

	// rework
	Notes string `json:"notes,omitempty"`
}

// Resolution is one line of resolutions.jsonl.
type Resolution struct {
	File string `json:"file"`
	Kind string `json:"kind"`
	Note string `json:"note"`
}

// refusal is an error the agent must fix; it exits 2.
type refusal struct{ msg string }

func (r refusal) Error() string { return r.msg }

func refuse(format string, a ...any) error {
	return refusal{fmt.Sprintf(format, a...)}
}

// Run executes conflux-agent with args (without the program name) and
// returns the exit code: 0 on success, 2 on any refusal or usage error.
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		usage(stderr)
		return 2
	}
	var err error
	switch args[0] {
	case "done":
		err = runDone(args[1:], stdout, stderr)
	case "ask":
		err = runAsk(args[1:], stdout, stderr)
	case "propose":
		err = runPropose(args[1:], stdout, stderr)
	case "resolve":
		err = runResolve(args[1:], stdout, stderr)
	case "verdict":
		err = runVerdict(args[1:], stdout, stderr)
	case "rework":
		err = runRework(args[1:], stdout, stderr)
	case "help", "-h", "--help":
		usage(stdout)
		return 0
	default:
		fmt.Fprintf(stderr, "conflux-agent: unknown command %q\n", args[0])
		usage(stderr)
		return 2
	}
	if err == nil {
		return 0
	}
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	fmt.Fprintf(stderr, "conflux-agent %s: %v\n", args[0], err)
	return 2
}

func usage(w io.Writer) {
	fmt.Fprint(w, `usage: conflux-agent <command> [flags]

commands:
  done --report <file> [--no-change --reason <text>]
      finish the item with a report
  ask --question <text> --option <text>... --recommend <n> --tried <text>
      ask the human a question, then end the session
  propose --title <text> --spec <file> [--depends-on <id>...] [--repo <name>]
      propose a new item
  resolve --file <path> --kind mechanical|compatible|intent --note <text>
      record how a merge conflict was resolved (integrator)
  verdict pass|fail --findings <file>
      record the verifier's verdict
  rework --notes <file>
      send the item back to its agent with notes, then end the session (integrator)
`)
}

// newFlagSet returns a flag set whose parse errors and help go to stderr.
func newFlagSet(name string, stderr io.Writer) *flag.FlagSet {
	fs := flag.NewFlagSet("conflux-agent "+name, flag.ContinueOnError)
	fs.SetOutput(stderr)
	return fs
}

// parse parses args and refuses leftover positional arguments.
func parse(fs *flag.FlagSet, args []string) error {
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return err
		}
		return refuse("%v (run with -h for the flags)", err)
	}
	if fs.NArg() > 0 {
		return refuse("unexpected argument %q; put text values in quotes after their flag", fs.Arg(0))
	}
	return nil
}

// multiFlag collects a flag given several times.
type multiFlag []string

func (m *multiFlag) String() string     { return strings.Join(*m, ",") }
func (m *multiFlag) Set(v string) error { *m = append(*m, v); return nil }

// outDir returns $CONFLUX_OUT, creating the folder if needed.
func outDir() (string, error) {
	dir := os.Getenv(EnvOut)
	if dir == "" {
		return "", refuse("%s is not set; conflux-agent must run inside a session started by Conflux", EnvOut)
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", refuse("cannot create the output folder %s (from %s): %v", dir, EnvOut, err)
	}
	return dir, nil
}

// readInput reads a file the agent names, refusing a missing or empty one.
func readInput(flagName, path string) ([]byte, error) {
	if path == "" {
		return nil, refuse("--%s is required; pass the path of the file", flagName)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, refuse("cannot read --%s file %s: %v; write the file first, then pass its path", flagName, path, err)
	}
	if strings.TrimSpace(string(data)) == "" {
		return nil, refuse("--%s file %s is empty; write its content first", flagName, path)
	}
	return data, nil
}

func writeOutcome(dir string, o Outcome) error {
	data, err := json.MarshalIndent(o, "", "  ")
	if err != nil {
		return err
	}
	return writeFile(filepath.Join(dir, OutcomeFile), append(data, '\n'))
}

// writeFile writes through a temporary file and a rename, so the engine
// never reads a half-written file.
func writeFile(path string, data []byte) error {
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o644); err != nil {
		return refuse("cannot write %s: %v", path, err)
	}
	if err := os.Rename(tmp, path); err != nil {
		os.Remove(tmp)
		return refuse("cannot write %s: %v", path, err)
	}
	return nil
}

func oneLine(flagName, v string) error {
	if strings.TrimSpace(v) == "" {
		return refuse("--%s is required and must not be blank", flagName)
	}
	if strings.ContainsAny(v, "\r\n") {
		return refuse("--%s must be a single line; remove the line breaks", flagName)
	}
	return nil
}

func required(flagName, v string) error {
	if strings.TrimSpace(v) == "" {
		return refuse("--%s is required and must not be blank", flagName)
	}
	return nil
}

// ---- done ----

func runDone(args []string, stdout, stderr io.Writer) error {
	fs := newFlagSet("done", stderr)
	report := fs.String("report", "", "path of the report (Markdown with the required ## sections)")
	noChange := fs.Bool("no-change", false, "finish without commits; needs --reason")
	reason := fs.String("reason", "", "why the item needs no change (with --no-change)")
	if err := parse(fs, args); err != nil {
		return err
	}
	if *noChange && strings.TrimSpace(*reason) == "" {
		return refuse("--no-change needs --reason <text> saying why the item needs no change")
	}
	if !*noChange && *reason != "" {
		return refuse("--reason is only used with --no-change; drop --reason, or add --no-change if there is nothing to commit")
	}
	data, err := readInput("report", *report)
	if err != nil {
		return err
	}
	dir, err := outDir()
	if err != nil {
		return err
	}
	proposals, err := proposalTitles(dir)
	if err != nil {
		return err
	}
	lines, err := CheckReport(string(data), proposals)
	if err != nil {
		return err
	}
	// The integrator leaves its resolution uncommitted; the engine commits it.
	if !*noChange && os.Getenv(EnvRole) != string(agent.RoleIntegrator) {
		if err := checkCommits(); err != nil {
			return err
		}
	}
	if err := writeFile(filepath.Join(dir, ReportFile), data); err != nil {
		return err
	}
	o := Outcome{Kind: "done", Report: ReportFile, NoChange: *noChange}
	if *noChange {
		o.Reason = *reason
	}
	if err := writeOutcome(dir, o); err != nil {
		return err
	}
	if lines > ReportSoftLimit {
		fmt.Fprintf(stderr, "conflux-agent done: warning: the report has %d lines, over the soft limit of %d; it was accepted, but keep reports shorter\n", lines, ReportSoftLimit)
	}
	fmt.Fprintln(stdout, "Done recorded.")
	return nil
}

// checkCommits refuses tracked uncommitted changes in $CONFLUX_WORKTREE
// and an item branch with no commits since $CONFLUX_BASE.
func checkCommits() error {
	wt := os.Getenv(EnvWorktree)
	if wt == "" {
		return refuse("%s is not set; conflux-agent must run inside a session started by Conflux", EnvWorktree)
	}
	base := os.Getenv(EnvBase)
	if base == "" {
		return refuse("%s is not set; conflux-agent must run inside a session started by Conflux", EnvBase)
	}
	out, err := git(wt, "status", "--porcelain")
	if err != nil {
		return refuse("cannot run git status in %s: %v", wt, err)
	}
	var dirty []string
	for _, l := range strings.Split(out, "\n") {
		if l == "" || strings.HasPrefix(l, "??") || strings.HasPrefix(l, "!!") {
			continue
		}
		dirty = append(dirty, strings.TrimSpace(l[min(3, len(l)):]))
	}
	if len(dirty) > 0 {
		return refuse("the worktree %s has uncommitted changes to tracked files: %s; commit them (or restore them), then run done again",
			wt, strings.Join(dirty, ", "))
	}
	out, err = git(wt, "rev-list", "--count", base+"..HEAD")
	if err != nil {
		return refuse("cannot count commits since %s (%s) in %s: %v", base, EnvBase, wt, err)
	}
	n, err := strconv.Atoi(strings.TrimSpace(out))
	if err != nil {
		return refuse("unexpected output from git rev-list: %q", out)
	}
	if n == 0 {
		return refuse("there are no commits on this branch since %s; commit your work, or pass --no-change --reason <text> if the item needs no change", base)
	}
	return nil
}

func git(dir string, args ...string) (string, error) {
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	var stderr strings.Builder
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		if msg := strings.TrimSpace(stderr.String()); msg != "" {
			return "", fmt.Errorf("%w: %s", err, msg)
		}
		return "", err
	}
	return string(out), nil
}

var (
	headingRe  = regexp.MustCompile(`^##\s+(.+?)\s*#*\s*$`)
	bulletRe   = regexp.MustCompile(`^(?:[-*+]|\d+[.)])\s+(.*)$`)
	questionRe = regexp.MustCompile(`(?i)\bquestions?\b`)
	noneRe     = regexp.MustCompile(`(?i)^(none|nothing)\.?$`)
)

// CheckReport checks a report against the required sections and the
// "Left out" rule, given the titles of the proposals made so far. It
// returns the report's line count. All problems are listed in one error.
func CheckReport(report string, proposals []string) (int, error) {
	text := strings.ReplaceAll(report, "\r\n", "\n")
	lines := strings.Split(strings.TrimRight(text, "\n"), "\n")

	sections := map[string][]string{} // lower-case name -> body lines
	var current string
	inSection, inFence := false, false
	for _, l := range lines {
		if t := strings.TrimSpace(l); strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~") {
			inFence = !inFence
		}
		if !inFence {
			if m := headingRe.FindStringSubmatch(l); m != nil {
				current = strings.ToLower(m[1])
				inSection = true
				if _, ok := sections[current]; !ok {
					sections[current] = nil
				}
				continue
			}
			if strings.HasPrefix(l, "# ") {
				inSection = false
				continue
			}
		}
		if inSection {
			sections[current] = append(sections[current], l)
		}
	}

	var problems []string
	var missing []string
	for _, name := range RequiredSections {
		if _, ok := sections[strings.ToLower(name)]; !ok {
			missing = append(missing, "## "+name)
		}
	}
	if len(missing) > 0 {
		problems = append(problems, fmt.Sprintf("the report is missing these sections: %s; add each as a \"## <name>\" heading (write \"none\" under it if it is empty)",
			strings.Join(missing, ", ")))
	}

	var bad []string
	for _, l := range sections["left out"] {
		m := bulletRe.FindStringSubmatch(l) // top-level bullets only
		if m == nil {
			continue
		}
		entry := strings.TrimSpace(m[1])
		if IsNone(entry) || questionRe.MatchString(entry) || namesProposal(entry, proposals) {
			continue
		}
		bad = append(bad, entry)
	}
	if len(bad) > 0 {
		hint := "no proposals have been made yet"
		if len(proposals) > 0 {
			hint = "proposals made so far: " + quoteAll(proposals)
		}
		problems = append(problems, fmt.Sprintf("every \"Left out\" entry must name a proposed item (its title, after conflux-agent propose) or say it became a question (after conflux-agent ask); these entries name neither: %s (%s)",
			quoteAll(bad), hint))
	}

	if len(problems) > 0 {
		return len(lines), refuse("%s", strings.Join(problems, "; and "))
	}
	return len(lines), nil
}

// IsNone reports whether a report entry says there is nothing: "none" or
// "nothing", in any case, with an optional final period.
func IsNone(entry string) bool {
	return noneRe.MatchString(strings.TrimSpace(entry))
}

func namesProposal(entry string, proposals []string) bool {
	e := strings.ToLower(entry)
	for _, p := range proposals {
		if p = strings.ToLower(strings.TrimSpace(p)); p != "" && strings.Contains(e, p) {
			return true
		}
	}
	return false
}

func quoteAll(ss []string) string {
	q := make([]string, len(ss))
	for i, s := range ss {
		q[i] = strconv.Quote(s)
	}
	return strings.Join(q, ", ")
}

// ---- ask ----

func runAsk(args []string, stdout, stderr io.Writer) error {
	fs := newFlagSet("ask", stderr)
	question := fs.String("question", "", "the question for the human")
	var options multiFlag
	fs.Var(&options, "option", "one possible answer; give --option once per answer")
	recommend := fs.Int("recommend", 0, "the number (1-based) of the option you recommend")
	tried := fs.String("tried", "", "what you tried before asking")
	if err := parse(fs, args); err != nil {
		return err
	}
	if err := required("question", *question); err != nil {
		return err
	}
	if len(options) == 0 {
		return refuse("give at least one --option <text>, once per possible answer")
	}
	for i, o := range options {
		if strings.TrimSpace(o) == "" {
			return refuse("--option number %d is blank; give each option some text", i+1)
		}
	}
	if *recommend < 1 || *recommend > len(options) {
		return refuse("--recommend must be the number of one of the %d options, from 1 to %d; got %d", len(options), len(options), *recommend)
	}
	if err := required("tried", *tried); err != nil {
		return err
	}
	dir, err := outDir()
	if err != nil {
		return err
	}
	if err := writeOutcome(dir, Outcome{
		Kind: "ask", Question: *question, Options: options, Recommend: *recommend, Tried: *tried,
	}); err != nil {
		return err
	}
	fmt.Fprintln(stdout, AskReply)
	return nil
}

// ---- propose ----

func runPropose(args []string, stdout, stderr io.Writer) error {
	fs := newFlagSet("propose", stderr)
	title := fs.String("title", "", "the proposed item's title (one line)")
	spec := fs.String("spec", "", "path of the proposed item's spec (Markdown)")
	var deps multiFlag
	fs.Var(&deps, "depends-on", "an item ID the proposed item depends on; give once per ID")
	repo := fs.String("repo", "", "the repo the proposed item belongs to (default: the item's repo)")
	if err := parse(fs, args); err != nil {
		return err
	}
	if err := oneLine("title", *title); err != nil {
		return err
	}
	for _, d := range deps {
		if err := oneLine("depends-on", d); err != nil {
			return err
		}
	}
	if *repo != "" {
		if err := oneLine("repo", *repo); err != nil {
			return err
		}
	}
	body, err := readInput("spec", *spec)
	if err != nil {
		return err
	}
	dir, err := outDir()
	if err != nil {
		return err
	}
	titles, err := proposalTitles(dir)
	if err != nil {
		return err
	}
	for _, t := range titles {
		if strings.EqualFold(strings.TrimSpace(t), strings.TrimSpace(*title)) {
			return refuse("a proposal titled %q already exists; give this one a different title", t)
		}
	}
	pdir := filepath.Join(dir, ProposalsDir)
	if err := os.MkdirAll(pdir, 0o755); err != nil {
		return refuse("cannot create %s: %v", pdir, err)
	}
	n := 1
	for ; ; n++ {
		if _, err := os.Stat(filepath.Join(pdir, fmt.Sprintf("%d.md", n))); errors.Is(err, os.ErrNotExist) {
			break
		}
	}
	path := filepath.Join(pdir, fmt.Sprintf("%d.md", n))
	if err := writeFile(path, proposalFile(*title, *repo, deps, body)); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Proposal %d recorded: %q. Name it in your report's \"Left out\" section if it covers work you left out.\n", n, *title)
	return nil
}

// proposalFile renders a proposal: YAML front matter, then the spec.
// Values are JSON-encoded, which is valid YAML and needs no YAML library.
func proposalFile(title, repo string, deps []string, spec []byte) []byte {
	var b strings.Builder
	b.WriteString("---\n")
	b.WriteString("title: " + jsonString(title) + "\n")
	if repo != "" {
		b.WriteString("repo: " + jsonString(repo) + "\n")
	}
	if deps == nil {
		deps = []string{}
	}
	d, _ := json.Marshal(deps)
	b.WriteString("depends_on: " + string(d) + "\n")
	b.WriteString("---\n")
	b.Write(spec)
	if len(spec) > 0 && spec[len(spec)-1] != '\n' {
		b.WriteString("\n")
	}
	return []byte(b.String())
}

func jsonString(s string) string {
	b, _ := json.Marshal(s)
	return string(b)
}

// proposalTitles returns the titles of the proposals in dir/proposals.
func proposalTitles(dir string) ([]string, error) {
	paths, err := filepath.Glob(filepath.Join(dir, ProposalsDir, "*.md"))
	if err != nil {
		return nil, err
	}
	var titles []string
	for _, p := range paths {
		data, err := os.ReadFile(p)
		if err != nil {
			return nil, refuse("cannot read proposal %s: %v", p, err)
		}
		if t, ok := frontMatterTitle(string(data)); ok {
			titles = append(titles, t)
		}
	}
	return titles, nil
}

func frontMatterTitle(doc string) (string, bool) {
	lines := strings.Split(doc, "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return "", false
	}
	for _, l := range lines[1:] {
		if strings.TrimSpace(l) == "---" {
			break
		}
		v, ok := strings.CutPrefix(l, "title:")
		if !ok {
			continue
		}
		v = strings.TrimSpace(v)
		var s string
		if err := json.Unmarshal([]byte(v), &s); err == nil {
			return s, true
		}
		return strings.Trim(v, `"'`), true
	}
	return "", false
}

// ---- resolve ----

var resolveKinds = []string{"mechanical", "compatible", "intent"}

func runResolve(args []string, stdout, stderr io.Writer) error {
	fs := newFlagSet("resolve", stderr)
	file := fs.String("file", "", "the conflicting file's path")
	kind := fs.String("kind", "", "mechanical, compatible or intent")
	note := fs.String("note", "", "how the conflict was resolved, or why it is an intent conflict")
	if err := parse(fs, args); err != nil {
		return err
	}
	if err := oneLine("file", *file); err != nil {
		return err
	}
	valid := false
	for _, k := range resolveKinds {
		valid = valid || *kind == k
	}
	if !valid {
		return refuse("--kind must be one of mechanical, compatible or intent; got %q", *kind)
	}
	if err := required("note", *note); err != nil {
		return err
	}
	dir, err := outDir()
	if err != nil {
		return err
	}
	line, err := json.Marshal(Resolution{File: *file, Kind: *kind, Note: *note})
	if err != nil {
		return err
	}
	path := filepath.Join(dir, ResolutionsFile)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return refuse("cannot open %s: %v", path, err)
	}
	if _, err := f.Write(append(line, '\n')); err != nil {
		f.Close()
		return refuse("cannot write %s: %v", path, err)
	}
	if err := f.Close(); err != nil {
		return refuse("cannot write %s: %v", path, err)
	}
	fmt.Fprintf(stdout, "Resolution recorded for %s (%s).\n", *file, *kind)
	return nil
}

// ---- verdict ----

func runVerdict(args []string, stdout, stderr io.Writer) error {
	fs := newFlagSet("verdict", stderr)
	findings := fs.String("findings", "", "path of the findings (Markdown)")
	// Accept the verdict before or after the flags.
	var verdict string
	if len(args) > 0 && !strings.HasPrefix(args[0], "-") {
		verdict, args = args[0], args[1:]
		if err := parse(fs, args); err != nil {
			return err
		}
	} else {
		if err := fs.Parse(args); err != nil {
			if errors.Is(err, flag.ErrHelp) {
				return err
			}
			return refuse("%v (run with -h for the flags)", err)
		}
		if fs.NArg() != 1 {
			return refuse("give exactly one verdict, pass or fail: conflux-agent verdict pass|fail --findings <file>")
		}
		verdict = fs.Arg(0)
	}
	if verdict != "pass" && verdict != "fail" {
		return refuse("the verdict must be pass or fail; got %q", verdict)
	}
	data, err := readInput("findings", *findings)
	if err != nil {
		return err
	}
	dir, err := outDir()
	if err != nil {
		return err
	}
	if err := writeFile(filepath.Join(dir, FindingsFile), data); err != nil {
		return err
	}
	if err := writeOutcome(dir, Outcome{Kind: "verdict", Verdict: verdict, Findings: FindingsFile}); err != nil {
		return err
	}
	fmt.Fprintf(stdout, "Verdict recorded: %s.\n", verdict)
	return nil
}

// ---- rework ----

func runRework(args []string, stdout, stderr io.Writer) error {
	fs := newFlagSet("rework", stderr)
	notes := fs.String("notes", "", "path of the notes for the item's agent (Markdown)")
	if err := parse(fs, args); err != nil {
		return err
	}
	data, err := readInput("notes", *notes)
	if err != nil {
		return err
	}
	dir, err := outDir()
	if err != nil {
		return err
	}
	if err := writeFile(filepath.Join(dir, NotesFile), data); err != nil {
		return err
	}
	if err := writeOutcome(dir, Outcome{Kind: "rework", Notes: NotesFile}); err != nil {
		return err
	}
	fmt.Fprintln(stdout, ReworkReply)
	return nil
}
