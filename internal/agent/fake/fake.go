// Package fake is a deterministic agent adapter for tests. It runs a script
// of actions in the task's worktree instead of a coding agent. It is never
// registered in the shipped binary.
//
// A script is chosen by key, first "<item>/<attempt>" and then
// "<role>/<item>". The attempt number comes from the task's OutDir, whose
// last element the engine names "attempt-<n>". For an OutDir inside an
// attempt folder (the verifier's), the first key is
// "<role>/<item>/<attempt>" instead.
//
// Each action does its parts in this order: Write, Commit, Agent, Sleep,
// Exit. A non-zero Exit ends the session with that code; a script that runs
// to its end exits 0.
package fake

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/gxmas/conflux/internal/agent"
)

// Name is the adapter's name.
const Name = "fake"

// InterruptedCode is the exit code of a stopped session.
const InterruptedCode = 130

// Action is one step of a fake agent's script.
type Action struct {
	// Write maps worktree-relative paths to file contents.
	Write map[string]string
	// Commit, if non-empty, stages everything (git add -A) and commits
	// with this message.
	Commit string
	// Agent, if non-empty, runs conflux-agent with these arguments, found
	// on the task's PATH (PathPrepend first) and run with the task's Env.
	// A refusal is recorded as an event and the script goes on, as a real
	// agent would read the error and carry on.
	Agent []string
	// Sleep waits this long; Stop and context cancellation cut it short.
	Sleep time.Duration
	// Exit, if non-zero, ends the session with this exit code.
	Exit int
}

type adapter struct {
	scripts map[string][]Action
}

// New returns an adapter that runs the given scripts, keyed
// "<item>/<attempt>", "<role>/<item>/<attempt>" or "<role>/<item>".
func New(scripts map[string][]Action) agent.Adapter {
	return &adapter{scripts: scripts}
}

func (a *adapter) Name() string { return Name }

func (a *adapter) Capabilities() agent.Capabilities { return agent.Capabilities{} }

// Keys returns the script keys tried for t, in order.
func Keys(t agent.Task) []string {
	var keys []string
	if n, ok := attempt(t.OutDir); ok {
		keys = append(keys, t.ItemID+"/"+strconv.Itoa(n))
	} else if n, ok := attempt(filepath.Dir(t.OutDir)); ok {
		keys = append(keys, string(t.Role)+"/"+t.ItemID+"/"+strconv.Itoa(n))
	}
	return append(keys, string(t.Role)+"/"+t.ItemID)
}

func attempt(outDir string) (int, bool) {
	if outDir == "" {
		return 0, false
	}
	s, ok := strings.CutPrefix(filepath.Base(outDir), "attempt-")
	if !ok {
		return 0, false
	}
	n, err := strconv.Atoi(s)
	return n, err == nil
}

func (a *adapter) Start(ctx context.Context, t agent.Task) (agent.Session, error) {
	if t.Worktree == "" {
		return nil, errors.New("fake agent: task has no worktree")
	}
	keys := Keys(t)
	var script []Action
	var found bool
	for _, k := range keys {
		if script, found = a.scripts[k]; found {
			break
		}
	}
	if !found {
		return nil, fmt.Errorf("fake agent: no script for %s", strings.Join(keys, " or "))
	}
	var transcript *os.File
	if t.TranscriptPath != "" {
		if err := os.MkdirAll(filepath.Dir(t.TranscriptPath), 0o755); err != nil {
			return nil, fmt.Errorf("fake agent: %w", err)
		}
		f, err := os.OpenFile(t.TranscriptPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
		if err != nil {
			return nil, fmt.Errorf("fake agent: %w", err)
		}
		transcript = f
	}
	runCtx, cancel := context.WithCancel(ctx)
	if t.TimeLimit > 0 {
		runCtx, cancel = context.WithTimeout(ctx, t.TimeLimit)
	}
	s := &session{
		task:       t,
		script:     script,
		ctx:        runCtx,
		cancel:     cancel,
		graceful:   make(chan struct{}),
		events:     make(chan agent.Event, 5*len(script)+4),
		done:       make(chan struct{}),
		transcript: transcript,
	}
	go s.run()
	return s, nil
}

type session struct {
	task   agent.Task
	script []Action

	ctx      context.Context
	cancel   context.CancelFunc
	graceful chan struct{}
	stopOnce sync.Once
	gOnce    sync.Once

	events     chan agent.Event
	transcript *os.File

	done chan struct{}
	exit agent.Exit
	err  error
}

func (s *session) Events() <-chan agent.Event { return s.events }

func (s *session) Wait() (agent.Exit, error) {
	<-s.done
	return s.exit, s.err
}

// Stop: StopGraceful lets the current action finish and runs no more;
// StopNow also cuts the current action short.
func (s *session) Stop(m agent.StopMode) {
	s.gOnce.Do(func() { close(s.graceful) })
	if m == agent.StopNow {
		s.stopOnce.Do(s.cancel)
	}
}

func (s *session) ResumeToken() string { return "" }

// emit never blocks: the channel holds every event a script can produce.
func (s *session) emit(kind, text string) {
	e := agent.Event{Kind: kind, Text: text}
	if s.transcript != nil {
		line, _ := json.Marshal(map[string]string{"kind": kind, "text": text})
		s.transcript.Write(append(line, '\n'))
	}
	select {
	case s.events <- e:
	default:
	}
}

func (s *session) stopped() bool {
	if s.ctx.Err() != nil {
		return true
	}
	select {
	case <-s.graceful:
		return true
	default:
		return false
	}
}

func (s *session) run() {
	defer close(s.done)
	defer s.cancel()
	defer close(s.events)
	defer func() {
		if s.transcript != nil {
			s.transcript.Close()
		}
	}()

	for i, a := range s.script {
		if s.stopped() {
			s.finishInterrupted()
			return
		}
		code, err := s.do(a)
		if err != nil {
			if s.ctx.Err() != nil {
				s.finishInterrupted()
				return
			}
			s.emit("error", err.Error())
			s.exit = agent.Exit{Code: 1}
			s.err = fmt.Errorf("fake agent: action %d: %w", i+1, err)
			return
		}
		if code != 0 {
			s.emit("exit", strconv.Itoa(code))
			s.exit = agent.Exit{Code: code}
			return
		}
	}
	s.emit("exit", "0")
	s.exit = agent.Exit{Code: 0}
}

func (s *session) finishInterrupted() {
	s.emit("stopped", "session stopped")
	s.exit = agent.Exit{Code: InterruptedCode, Interrupted: true}
}

func (s *session) do(a Action) (int, error) {
	if len(a.Write) > 0 {
		paths := make([]string, 0, len(a.Write))
		for p := range a.Write {
			paths = append(paths, p)
		}
		slices.Sort(paths)
		for _, p := range paths {
			if err := s.write(p, a.Write[p]); err != nil {
				return 0, err
			}
		}
		s.emit("write", strings.Join(paths, ", "))
	}
	if a.Commit != "" {
		if _, err := s.git("add", "-A"); err != nil {
			return 0, err
		}
		if _, err := s.git("-c", "user.name=Conflux Fake", "-c", "user.email=fake@conflux.invalid",
			"commit", "-q", "-m", a.Commit); err != nil {
			return 0, err
		}
		s.emit("commit", a.Commit)
	}
	if len(a.Agent) > 0 {
		if err := s.agent(a.Agent); err != nil {
			return 0, err
		}
	}
	if a.Sleep > 0 {
		s.emit("sleep", a.Sleep.String())
		t := time.NewTimer(a.Sleep)
		select {
		case <-t.C:
		case <-s.ctx.Done():
			t.Stop()
			return 0, s.ctx.Err()
		}
	}
	return a.Exit, nil
}

func (s *session) write(rel, content string) error {
	if rel == "" || filepath.IsAbs(rel) || !filepath.IsLocal(filepath.FromSlash(rel)) {
		return fmt.Errorf("write %q: path must be relative and inside the worktree", rel)
	}
	p := filepath.Join(s.task.Worktree, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		return err
	}
	return os.WriteFile(p, []byte(content), 0o644)
}

func (s *session) git(args ...string) (string, error) {
	cmd := exec.CommandContext(s.ctx, "git", append([]string{"-C", s.task.Worktree}, args...)...)
	cmd.Env = s.env()
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	if err := cmd.Run(); err != nil {
		return out.String(), fmt.Errorf("git %s: %v: %s", strings.Join(args, " "), err, strings.TrimSpace(out.String()))
	}
	return out.String(), nil
}

// agent runs conflux-agent. A non-zero exit is an event, not an error.
func (s *session) agent(args []string) error {
	env := s.env()
	bin, err := lookPath("conflux-agent", envValue(env, "PATH"))
	if err != nil {
		return err
	}
	cmd := exec.CommandContext(s.ctx, bin, args...)
	cmd.Dir = s.task.Worktree
	cmd.Env = env
	var out bytes.Buffer
	cmd.Stdout, cmd.Stderr = &out, &out
	err = cmd.Run()
	text := "conflux-agent " + strings.Join(args, " ")
	if o := strings.TrimSpace(out.String()); o != "" {
		text += "\n" + o
	}
	var ee *exec.ExitError
	switch {
	case err == nil:
		s.emit("agent", text)
	case errors.As(err, &ee) && s.ctx.Err() == nil:
		s.emit("agent", fmt.Sprintf("%s\nexit %d", text, ee.ExitCode()))
	default:
		return fmt.Errorf("run conflux-agent: %w", err)
	}
	return nil
}

// env is the task's environment with PathPrepend put first on PATH. When
// the task sets no PATH, the current process's PATH follows PathPrepend.
func (s *session) env() []string {
	path, ok := lookupEnv(s.task.Env, "PATH")
	if !ok {
		path = os.Getenv("PATH")
	}
	if s.task.PathPrepend != "" {
		if path == "" {
			path = s.task.PathPrepend
		} else {
			path = s.task.PathPrepend + string(os.PathListSeparator) + path
		}
	}
	env := make([]string, 0, len(s.task.Env)+1)
	for _, kv := range s.task.Env {
		if !strings.HasPrefix(kv, "PATH=") {
			env = append(env, kv)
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

func envValue(env []string, key string) string {
	v, _ := lookupEnv(env, key)
	return v
}

// lookPath finds an executable on the given PATH value, not the current
// process's.
func lookPath(name, path string) (string, error) {
	for _, dir := range filepath.SplitList(path) {
		if dir == "" {
			continue
		}
		p := filepath.Join(dir, name)
		if fi, err := os.Stat(p); err == nil && !fi.IsDir() && fi.Mode()&0o111 != 0 {
			return p, nil
		}
	}
	return "", fmt.Errorf("%s not found on the task's PATH %q", name, path)
}
