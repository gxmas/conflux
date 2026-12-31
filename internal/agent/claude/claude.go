// Package claude is the Claude Code agent adapter (design section "6. The
// agent adapter", decision "Claude Code"), built on the findings of
// docs/experiments/e1-claude-headless.md.
//
// A fresh session runs
//
//	claude -p --output-format stream-json --verbose --session-id <uuid>
//	  [--append-system-prompt-file <SystemFile>] --settings <settings.json>
//	  [--add-dir <dir>...] [--model <Model>] [--max-budget-usd <limit>]
//
// in the worktree with the prompt file on stdin. A resumed session passes
// --resume <token> instead of --session-id, with ResumeMessage on stdin.
// The adapter chooses the session UUID, so the resume token is known before
// claude prints anything. It never passes --dangerously-skip-permissions.
package claude

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/gxmas/conflux/internal/agent"
)

// Name is the adapter's name.
const Name = "claude"

// SettingsFile is the name of the generated settings file, written into
// the task's OutDir when it has one.
const SettingsFile = "claude-settings.json"

// Event kinds produced by the adapter.
const (
	KindInit       = "init"        // system/init: session ID and model
	KindSystem     = "system"      // other system records (hooks and so on)
	KindText       = "text"        // assistant text
	KindThinking   = "thinking"    // assistant thinking
	KindTool       = "tool"        // assistant tool call
	KindToolResult = "tool_result" // the result of a tool call
	KindDenied     = "denied"      // a tool call refused by the permission rules
	KindResult     = "result"      // the final result record; carries the cost
	KindOutput     = "output"      // a stdout line that isn't stream-json
	KindStderr     = "stderr"      // a stderr line
	KindWarning    = "warning"     // something the adapter noticed, such as a session ID mismatch
)

// Result subtypes and terminal reasons seen in E1.
const (
	SubtypeSuccess        = "success"
	SubtypeInterrupted    = "error_during_execution" // with terminal_reason aborted_tools after SIGINT
	SubtypeBudgetExceeded = "error_max_budget_usd"   // exit 1, terminal_reason budget_exhausted
	ReasonAbortedTools    = "aborted_tools"
)

// CredentialEnv lists the environment variables passed through to claude
// from the engine's environment when set.
var CredentialEnv = []string{"ANTHROPIC_API_KEY", "ANTHROPIC_AUTH_TOKEN", "CLAUDE_CODE_OAUTH_TOKEN"}

// AllowedTools are allowed in full by the generated settings, before the
// deny rules: in -p mode anything not allowed is refused (E1 (b)).
var AllowedTools = []string{
	"Bash", "Read", "Edit", "Write", "MultiEdit", "NotebookEdit",
	"Glob", "Grep", "LS", "TodoWrite", "Task",
}

// Timings of Stop, variables so tests can shorten them.
var (
	termGrace = 10 * time.Second // SIGINT, then SIGTERM after this
	killGrace = 10 * time.Second // SIGTERM, then SIGKILL after this
	pipeGrace = 5 * time.Second  // how long to wait for output pipes after exit
)

type adapter struct {
	binary string

	mu       sync.Mutex
	lastCost map[string]float64 // session ID -> last total_cost_usd seen
}

// New returns the Claude Code adapter. binary is the claude executable: a
// path, or a name looked up on the task's PATH; empty means "claude".
func New(binary string) agent.Adapter {
	if binary == "" {
		binary = "claude"
	}
	return &adapter{binary: binary, lastCost: map[string]float64{}}
}

func (a *adapter) Name() string { return Name }

func (a *adapter) Capabilities() agent.Capabilities {
	return agent.Capabilities{
		Resume:        true,
		CostReport:    true,
		Hosts:         []string{"api.anthropic.com"},
		CredentialEnv: append([]string(nil), CredentialEnv...),
	}
}

// Settings is the generated --settings file.
type Settings struct {
	Permissions Permissions `json:"permissions"`
}

// Permissions is the permissions block of a Claude Code settings file.
type Permissions struct {
	Allow                 []string `json:"allow"`
	Deny                  []string `json:"deny"`
	AdditionalDirectories []string `json:"additionalDirectories,omitempty"`
}

// BuildSettings translates the task's policy into Claude Code permission
// rules: every tool in AllowedTools is allowed, WebFetch only for
// Policy.AllowHosts; each Policy.DenyCommands entry becomes a
// "Bash(<command>:*)" deny rule, or "Bash(<pattern>)" for an entry with a
// "*" wildcard (an entry already written as a rule, such as
// "Bash(rm -rf /:*)", is kept as is); read-only folders get Edit deny
// rules. Write folders other than the worktree become additional
// directories.
func BuildSettings(t agent.Task) Settings {
	p := Permissions{Allow: append([]string(nil), AllowedTools...), Deny: []string{}}
	for _, h := range t.Policy.AllowHosts {
		if h = strings.TrimSpace(h); h != "" {
			p.Allow = append(p.Allow, "WebFetch(domain:"+h+")")
		}
	}
	for _, c := range t.Policy.DenyCommands {
		c = strings.TrimSpace(c)
		switch {
		case c == "":
		case isRule(c):
			p.Deny = append(p.Deny, c)
		case strings.Contains(c, "*"):
			p.Deny = append(p.Deny, "Bash("+c+")")
		default:
			p.Deny = append(p.Deny, "Bash("+c+":*)")
		}
	}
	for _, d := range readOnlyDirs(t) {
		p.Deny = append(p.Deny, "Edit("+absRule(d)+"/**)")
	}
	for _, d := range t.Policy.WriteDirs {
		if d != "" && filepath.Clean(d) != filepath.Clean(t.Worktree) {
			p.AdditionalDirectories = appendUnique(p.AdditionalDirectories, d)
		}
	}
	return Settings{Permissions: p}
}

// isRule reports whether s is already a permission rule, "Tool(...)".
func isRule(s string) bool {
	i := strings.IndexByte(s, '(')
	if i <= 0 || !strings.HasSuffix(s, ")") {
		return false
	}
	for _, r := range s[:i] {
		if !(r >= 'A' && r <= 'Z' || r >= 'a' && r <= 'z') {
			return false
		}
	}
	return s[0] >= 'A' && s[0] <= 'Z'
}

// absRule writes an absolute path the way Claude Code permission rules
// expect it ("//abs/path"); relative paths stay as they are.
func absRule(d string) string {
	d = filepath.ToSlash(filepath.Clean(d))
	if strings.HasPrefix(d, "/") {
		return "/" + d
	}
	return d
}

func readOnlyDirs(t agent.Task) []string {
	var dirs []string
	for _, d := range append(append([]string(nil), t.ReadOnlyDirs...), t.Policy.ReadDirs...) {
		if d != "" {
			dirs = appendUnique(dirs, d)
		}
	}
	return dirs
}

func appendUnique(list []string, s string) []string {
	for _, x := range list {
		if x == s {
			return list
		}
	}
	return append(list, s)
}

// Args returns claude's arguments for the task, given the session ID (for
// a fresh session) and the settings file path.
func Args(t agent.Task, sessionID, settingsPath string) []string {
	args := []string{"-p", "--output-format", "stream-json", "--verbose"}
	if t.ResumeToken != "" {
		args = append(args, "--resume", t.ResumeToken)
	} else {
		args = append(args, "--session-id", sessionID)
	}
	if t.SystemFile != "" {
		args = append(args, "--append-system-prompt-file", t.SystemFile)
	}
	args = append(args, "--settings", settingsPath)
	for _, d := range readOnlyDirs(t) {
		args = append(args, "--add-dir", d)
	}
	if t.Model != "" {
		args = append(args, "--model", t.Model)
	}
	if t.CostLimitUSD > 0 {
		args = append(args, "--max-budget-usd", strconv.FormatFloat(t.CostLimitUSD, 'f', -1, 64))
	}
	return args
}

// Env returns claude's environment: exactly the task's Env, plus HOME and
// the credential variables from the engine's environment when the task
// doesn't set them, plus PATH (the task's, or the engine's when the task
// sets none) with PathPrepend first.
func Env(t agent.Task) []string {
	env := make([]string, 0, len(t.Env)+len(CredentialEnv)+2)
	for _, kv := range t.Env {
		if !strings.HasPrefix(kv, "PATH=") {
			env = append(env, kv)
		}
	}
	for _, k := range append([]string{"HOME"}, CredentialEnv...) {
		if _, ok := lookupEnv(t.Env, k); ok {
			continue
		}
		if v, ok := os.LookupEnv(k); ok {
			env = append(env, k+"="+v)
		}
	}
	path, ok := lookupEnv(t.Env, "PATH")
	if !ok {
		path = os.Getenv("PATH")
	}
	if t.PathPrepend != "" {
		if path == "" {
			path = t.PathPrepend
		} else {
			path = t.PathPrepend + string(os.PathListSeparator) + path
		}
	}
	return append(env, "PATH="+path)
}

func lookupEnv(env []string, key string) (string, bool) {
	for i := len(env) - 1; i >= 0; i-- {
		if v, ok := strings.CutPrefix(env[i], key+"="); ok {
			return v, true
		}
	}
	return "", false
}

// newSessionID returns a random (version 4) UUID.
func newSessionID() (string, error) {
	var b [16]byte
	if _, err := rand.Read(b[:]); err != nil {
		return "", err
	}
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:16]), nil
}

func (a *adapter) Start(ctx context.Context, t agent.Task) (agent.Session, error) {
	if t.Worktree == "" {
		return nil, errors.New("claude agent: task has no worktree")
	}
	sessionID := t.ResumeToken
	var stdin io.Reader
	if t.ResumeToken != "" {
		switch {
		case t.ResumeMessage != "":
			stdin = strings.NewReader(t.ResumeMessage)
		case t.PromptFile != "":
			data, err := os.ReadFile(t.PromptFile)
			if err != nil {
				return nil, fmt.Errorf("claude agent: %w", err)
			}
			stdin = bytes.NewReader(data)
		default:
			return nil, errors.New("claude agent: resume needs a ResumeMessage or a PromptFile")
		}
	} else {
		if t.PromptFile == "" {
			return nil, errors.New("claude agent: task has no prompt file")
		}
		data, err := os.ReadFile(t.PromptFile)
		if err != nil {
			return nil, fmt.Errorf("claude agent: %w", err)
		}
		stdin = bytes.NewReader(data)
		if sessionID, err = newSessionID(); err != nil {
			return nil, fmt.Errorf("claude agent: session ID: %w", err)
		}
	}

	env := Env(t)
	bin, err := a.lookPath(envValue(env, "PATH"))
	if err != nil {
		return nil, err
	}

	// The settings file goes into the attempt's output folder, where it
	// stays as a record; without one, into a temporary folder removed
	// when the session ends.
	settingsDir, tmpDir := t.OutDir, ""
	if settingsDir == "" {
		if tmpDir, err = os.MkdirTemp("", "conflux-claude-"); err != nil {
			return nil, fmt.Errorf("claude agent: %w", err)
		}
		settingsDir = tmpDir
	}
	cleanup := func() {
		if tmpDir != "" {
			os.RemoveAll(tmpDir)
		}
	}
	settingsPath := filepath.Join(settingsDir, SettingsFile)
	data, _ := json.MarshalIndent(BuildSettings(t), "", "  ")
	if err := os.MkdirAll(settingsDir, 0o755); err != nil {
		cleanup()
		return nil, fmt.Errorf("claude agent: %w", err)
	}
	if err := os.WriteFile(settingsPath, append(data, '\n'), 0o644); err != nil {
		cleanup()
		return nil, fmt.Errorf("claude agent: %w", err)
	}

	prior, known := a.priorCost(sessionID)
	if t.ResumeToken != "" && !known {
		prior = transcriptCost(t.TranscriptPath, sessionID)
	}

	var transcript *os.File
	if t.TranscriptPath != "" {
		if err := os.MkdirAll(filepath.Dir(t.TranscriptPath), 0o755); err != nil {
			cleanup()
			return nil, fmt.Errorf("claude agent: %w", err)
		}
		if transcript, err = os.OpenFile(t.TranscriptPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644); err != nil {
			cleanup()
			return nil, fmt.Errorf("claude agent: %w", err)
		}
	}

	s := &session{
		adapter:    a,
		sessionID:  sessionID,
		prior:      prior,
		events:     make(chan agent.Event, 1024),
		transcript: transcript,
		done:       make(chan struct{}),
		cleanup:    cleanup,
		termGrace:  termGrace,
		killGrace:  killGrace,
	}
	cmd := exec.Command(bin, Args(t, sessionID, settingsPath)...)
	cmd.Dir = t.Worktree
	cmd.Env = env
	cmd.Stdin = stdin
	s.stdout = &lineWriter{fn: s.stdoutLine}
	s.stderr = &lineWriter{fn: s.stderrLine}
	cmd.Stdout = s.stdout
	cmd.Stderr = s.stderr
	cmd.WaitDelay = pipeGrace
	s.cmd = cmd
	if err := cmd.Start(); err != nil {
		if transcript != nil {
			transcript.Close()
		}
		cleanup()
		return nil, fmt.Errorf("claude agent: start %s: %w", bin, err)
	}
	go s.watch(ctx, t.TimeLimit)
	go s.run()
	return s, nil
}

func (a *adapter) lookPath(path string) (string, error) {
	if strings.ContainsRune(a.binary, os.PathSeparator) {
		return a.binary, nil
	}
	for _, dir := range filepath.SplitList(path) {
		if dir == "" {
			continue
		}
		p := filepath.Join(dir, a.binary)
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() && fi.Mode()&0o111 != 0 {
			return p, nil
		}
	}
	if p, err := exec.LookPath(a.binary); err == nil {
		return p, nil
	}
	return "", fmt.Errorf("claude agent: %s not found on the task's PATH %q", a.binary, path)
}

func envValue(env []string, key string) string {
	v, _ := lookupEnv(env, key)
	return v
}

func (a *adapter) priorCost(sessionID string) (float64, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	c, ok := a.lastCost[sessionID]
	return c, ok
}

func (a *adapter) recordCost(sessionID string, total float64) {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.lastCost[sessionID] = total
}

// transcriptCost returns the last total_cost_usd of the session found in
// an existing transcript, or 0.
func transcriptCost(path, sessionID string) float64 {
	if path == "" {
		return 0
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	var cost float64
	for _, line := range bytes.Split(data, []byte("\n")) {
		var r record
		if json.Unmarshal(line, &r) == nil && r.Type == "result" && r.SessionID == sessionID && r.TotalCostUSD != nil {
			cost = *r.TotalCostUSD
		}
	}
	return cost
}

type session struct {
	adapter   *adapter
	cmd       *exec.Cmd
	stdout    *lineWriter
	stderr    *lineWriter
	sessionID string
	prior     float64 // the session's total cost before this run

	mu          sync.Mutex // guards the fields below and the transcript
	transcript  *os.File
	cost        float64 // this run's cost so far
	sawResult   bool
	interrupted bool // the result record says the run was interrupted
	stopped     bool // Stop was called or the context ended
	exited      bool
	closed      bool

	events   chan agent.Event
	stopOnce sync.Once
	done     chan struct{}

	termGrace, killGrace time.Duration
	cleanup              func()

	exit agent.Exit
	err  error
}

func (s *session) Events() <-chan agent.Event { return s.events }

func (s *session) Wait() (agent.Exit, error) {
	<-s.done
	return s.exit, s.err
}

func (s *session) ResumeToken() string { return s.sessionID }

// Stop sends SIGINT, then SIGTERM after a grace period (and SIGKILL after
// a second one). Claude Code has nothing gentler than SIGINT, so both modes
// behave the same; after SIGINT it rejects the running tool call and writes
// a final result record (E1 (c)).
func (s *session) Stop(agent.StopMode) {
	s.stopOnce.Do(func() {
		s.mu.Lock()
		s.stopped = true
		exited := s.exited
		s.mu.Unlock()
		if exited {
			return
		}
		go s.escalate()
	})
}

func (s *session) escalate() {
	p := s.cmd.Process
	p.Signal(os.Interrupt)
	steps := []struct {
		after time.Duration
		sig   os.Signal
	}{{s.termGrace, syscall.SIGTERM}, {s.killGrace, os.Kill}}
	for _, st := range steps {
		t := time.NewTimer(st.after)
		select {
		case <-s.done:
			t.Stop()
			return
		case <-t.C:
			p.Signal(st.sig)
		}
	}
}

// watch stops the session when the context ends or the time limit passes.
func (s *session) watch(ctx context.Context, limit time.Duration) {
	var timeout <-chan time.Time
	if limit > 0 {
		t := time.NewTimer(limit)
		defer t.Stop()
		timeout = t.C
	}
	select {
	case <-ctx.Done():
		s.Stop(agent.StopNow)
	case <-timeout:
		s.Stop(agent.StopNow)
	case <-s.done:
	}
}

func (s *session) run() {
	err := s.cmd.Wait()
	if !errors.Is(err, exec.ErrWaitDelay) {
		// The copying goroutines are done; pass on unterminated last lines.
		s.stdout.flush()
		s.stderr.flush()
	}
	s.mu.Lock()
	s.exited = true
	code := s.cmd.ProcessState.ExitCode()
	var ee *exec.ExitError
	switch {
	case err == nil, errors.As(err, &ee):
	case errors.Is(err, exec.ErrWaitDelay):
		// claude exited but a child kept its output open; the exit code stands.
	default:
		s.err = fmt.Errorf("claude agent: %w", err)
	}
	if code < 0 { // killed by a signal
		code = 128 + signalNumber(s.cmd.ProcessState)
	}
	s.exit = agent.Exit{
		Code:        code,
		CostUSD:     s.cost,
		Interrupted: s.stopped || s.interrupted,
	}
	if !s.sawResult && s.err == nil && !s.stopped {
		s.emitLocked(agent.Event{Kind: KindWarning, Text: "claude exited without a result record"})
	}
	s.closed = true
	close(s.events)
	if s.transcript != nil {
		s.transcript.Close()
	}
	s.mu.Unlock()
	s.cleanup()
	close(s.done)
}

func signalNumber(ps *os.ProcessState) int {
	if ws, ok := ps.Sys().(syscall.WaitStatus); ok && ws.Signaled() {
		return int(ws.Signal())
	}
	return 0
}

// emitLocked sends an event without blocking; s.mu must be held. The
// transcript is the full record, so a slow reader only loses live events.
func (s *session) emitLocked(e agent.Event) {
	if s.closed {
		return
	}
	select {
	case s.events <- e:
	default:
	}
}

func (s *session) writeTranscriptLocked(line []byte) {
	if s.transcript != nil {
		s.transcript.Write(append(append([]byte(nil), line...), '\n'))
	}
}

func (s *session) stderrLine(line []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	rec, _ := json.Marshal(map[string]string{"type": "conflux_stderr", "text": string(line)})
	s.writeTranscriptLocked(rec)
	s.emitLocked(agent.Event{Kind: KindStderr, Text: string(line)})
}

func (s *session) stdoutLine(line []byte) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if len(bytes.TrimSpace(line)) == 0 {
		return
	}
	s.writeTranscriptLocked(line)
	var r record
	if err := json.Unmarshal(line, &r); err != nil || r.Type == "" {
		s.emitLocked(agent.Event{Kind: KindOutput, Text: string(line)})
		return
	}
	raw := json.RawMessage(append([]byte(nil), line...))
	for _, e := range s.translateLocked(r) {
		e.Raw = raw
		s.emitLocked(e)
	}
}

// record is the part of a stream-json line the adapter reads.
type record struct {
	Type           string   `json:"type"`
	Subtype        string   `json:"subtype"`
	SessionID      string   `json:"session_id"`
	Model          string   `json:"model"`
	TotalCostUSD   *float64 `json:"total_cost_usd"`
	IsError        bool     `json:"is_error"`
	Result         string   `json:"result"`
	TerminalReason string   `json:"terminal_reason"`
	Errors         []string `json:"errors"`
	Message        struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
	PermissionDenials []struct {
		ToolName  string          `json:"tool_name"`
		ToolInput json.RawMessage `json:"tool_input"`
	} `json:"permission_denials"`
}

type block struct {
	Type     string          `json:"type"`
	Text     string          `json:"text"`
	Thinking string          `json:"thinking"`
	Name     string          `json:"name"`
	Input    json.RawMessage `json:"input"`
	Content  json.RawMessage `json:"content"`
	IsError  bool            `json:"is_error"`
}

func (s *session) translateLocked(r record) []agent.Event {
	switch r.Type {
	case "system":
		if r.Subtype == "init" {
			evs := []agent.Event{{Kind: KindInit, Text: strings.TrimSpace("session " + r.SessionID + " model " + r.Model), CostUSD: s.cost}}
			if r.SessionID != "" && r.SessionID != s.sessionID {
				evs = append(evs, agent.Event{Kind: KindWarning, Text: fmt.Sprintf("claude reports session %s, expected %s", r.SessionID, s.sessionID), CostUSD: s.cost})
			}
			return evs
		}
		return []agent.Event{{Kind: KindSystem, Text: r.Subtype, CostUSD: s.cost}}
	case "assistant", "user":
		var evs []agent.Event
		for _, b := range contentBlocks(r.Message.Content) {
			switch b.Type {
			case "text":
				evs = append(evs, agent.Event{Kind: KindText, Text: b.Text, CostUSD: s.cost})
			case "thinking":
				evs = append(evs, agent.Event{Kind: KindThinking, Text: b.Thinking, CostUSD: s.cost})
			case "tool_use":
				evs = append(evs, agent.Event{Kind: KindTool, Text: toolSummary(b.Name, b.Input), CostUSD: s.cost})
			case "tool_result":
				text := shorten(resultText(b.Content), 500)
				if b.IsError {
					text = "error: " + text
				}
				evs = append(evs, agent.Event{Kind: KindToolResult, Text: text, CostUSD: s.cost})
			}
		}
		return evs
	case "result":
		s.sawResult = true
		if r.TotalCostUSD != nil {
			total := *r.TotalCostUSD
			// After --resume, total_cost_usd covers the whole session
			// (E1 (d)): this run's cost is the difference.
			s.cost = max(total-s.prior, 0)
			s.adapter.recordCost(s.sessionID, total)
		}
		if r.Subtype == SubtypeInterrupted && r.TerminalReason == ReasonAbortedTools {
			s.interrupted = true
		}
		var evs []agent.Event
		for _, d := range r.PermissionDenials {
			evs = append(evs, agent.Event{Kind: KindDenied, Text: toolSummary(d.ToolName, d.ToolInput), CostUSD: s.cost})
		}
		text := r.Subtype
		if r.TerminalReason != "" {
			text += " (" + r.TerminalReason + ")"
		}
		detail := r.Result
		if detail == "" && len(r.Errors) > 0 {
			detail = strings.Join(r.Errors, "; ")
		}
		if detail != "" {
			text += ": " + shorten(detail, 500)
		}
		return append(evs, agent.Event{Kind: KindResult, Text: text, CostUSD: s.cost})
	default:
		return []agent.Event{{Kind: r.Type, Text: r.Subtype, CostUSD: s.cost}}
	}
}

func contentBlocks(raw json.RawMessage) []block {
	var blocks []block
	if json.Unmarshal(raw, &blocks) == nil {
		return blocks
	}
	var text string
	if json.Unmarshal(raw, &text) == nil && text != "" {
		return []block{{Type: "text", Text: text}}
	}
	return nil
}

func resultText(raw json.RawMessage) string {
	var text string
	if json.Unmarshal(raw, &text) == nil {
		return text
	}
	var parts []string
	for _, b := range contentBlocks(raw) {
		if b.Text != "" {
			parts = append(parts, b.Text)
		}
	}
	return strings.Join(parts, "\n")
}

// toolSummary is "Name: <command or path>" for a tool call.
func toolSummary(name string, input json.RawMessage) string {
	var in map[string]any
	json.Unmarshal(input, &in)
	for _, k := range []string{"command", "file_path", "path", "pattern", "url", "description"} {
		if v, ok := in[k].(string); ok && v != "" {
			return name + ": " + shorten(v, 300)
		}
	}
	return name
}

func shorten(s string, n int) string {
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}

// lineWriter calls fn for each complete line written to it; flush passes
// on a last line without a newline.
type lineWriter struct {
	fn  func([]byte)
	buf []byte
}

func (w *lineWriter) Write(p []byte) (int, error) {
	w.buf = append(w.buf, p...)
	for {
		i := bytes.IndexByte(w.buf, '\n')
		if i < 0 {
			break
		}
		w.fn(bytes.TrimSuffix(w.buf[:i], []byte("\r")))
		w.buf = w.buf[i+1:]
	}
	return len(p), nil
}

func (w *lineWriter) flush() {
	if len(w.buf) > 0 {
		w.fn(w.buf)
		w.buf = nil
	}
}
