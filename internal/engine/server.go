// Package engine is the conflux engine: the one background process per user
// (`conflux serve`) that runs every unit and is the only writer of run
// state. See docs/design/AUTOMATE-WORK-LOCAL-DESIGN.md, sections "1." and
// "3.".
//
// The engine holds the lock, restores every run from disk and resumes the
// unfinished ones (reconcile.go), serves the rpc commands on the socket
// (start.go, questions.go, proposals.go, controls.go, slots.go), runs items
// and their checks and verifier (runloop.go, checks.go, verifier.go),
// merges them with owned-file handlers, conflict and overlap sessions
// (integrator.go, owned.go, conflict.go, overlap.go), runs the end-of-run
// review and final check (finalcheck.go), writes the unit report
// (report.go) and watches unit folders (watch.go). Commands register a
// handler with Handle.
package engine

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"sync"
	"syscall"

	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/rpc"
)

// ErrAlreadyRunning matches (with errors.Is) the error Open returns when
// another engine holds the lock.
var ErrAlreadyRunning = errors.New("engine already running")

// AlreadyRunningError is returned by Open when another engine holds the
// lock. PID is 0 when the lock file doesn't name it.
type AlreadyRunningError struct{ PID int }

func (e *AlreadyRunningError) Error() string {
	if e.PID == 0 {
		return "engine already running"
	}
	return fmt.Sprintf("engine already running (pid %d)", e.PID)
}

func (e *AlreadyRunningError) Is(target error) bool { return target == ErrAlreadyRunning }

// HandlerFunc serves one command. args is the request's raw Args (may be
// null). The returned value becomes the response's Data; an error becomes
// its Error. ctx ends when the client disconnects or the engine stops.
type HandlerFunc func(ctx context.Context, args json.RawMessage) (any, error)

// Engine is one engine process's state.
type Engine struct {
	home string
	log  *log.Logger

	mu       sync.Mutex
	handlers map[string]HandlerFunc
	runs     map[string]*core.RunState

	lock *os.File
	ln   net.Listener

	// AppendEvent, when set, replaces how the engine writes events it
	// makes outside the run loop (source.changed) to a run's log; tests
	// set it. Unset, appendEvent writes through the run loop, or opens the
	// log of a run that isn't in it.
	AppendEvent AppendFunc
	watch       watchState

	loop  *runLoop   // runs started by this process (start.go, runloop.go)
	heavy heavySlots // heavy-step slots (slots.go)
}

// New returns an engine for the Conflux home, logging to logw. It answers
// "ping" once opened.
func New(home string, logw io.Writer) *Engine {
	if logw == nil {
		logw = io.Discard
	}
	e := &Engine{
		home:     home,
		log:      log.New(logw, "conflux engine: ", log.LstdFlags),
		handlers: map[string]HandlerFunc{},
		runs:     map[string]*core.RunState{},
	}
	e.Handle(rpc.CmdPing, func(context.Context, json.RawMessage) (any, error) {
		return rpc.PingData{PID: os.Getpid()}, nil
	})
	e.initRuns()
	e.initControls()
	e.initHeavy()
	return e
}

// Home returns the engine's Conflux home.
func (e *Engine) Home() string { return e.home }

// Handle registers h for cmd, replacing any handler already registered.
func (e *Engine) Handle(cmd string, h HandlerFunc) {
	e.mu.Lock()
	defer e.mu.Unlock()
	e.handlers[cmd] = h
}

// Run returns the restored state of run runID. The state belongs to the
// engine: callers must not change it.
func (e *Engine) Run(runID string) (*core.RunState, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	s, ok := e.runs[runID]
	return s, ok
}

// RunIDs returns the IDs of the runs the engine holds, sorted.
func (e *Engine) RunIDs() []string {
	e.mu.Lock()
	defer e.mu.Unlock()
	ids := make([]string, 0, len(e.runs))
	for id := range e.runs {
		ids = append(ids, id)
	}
	sort.Strings(ids)
	return ids
}

// Open takes the engine lock (home/engine.lock, an flock held for the life
// of the process), restores every run under home/runs, and listens on
// home/engine.sock. It returns an *AlreadyRunningError when another engine
// holds the lock. Call Serve next, or Close to give everything back.
func (e *Engine) Open() error {
	if err := os.MkdirAll(e.home, 0o700); err != nil {
		return fmt.Errorf("engine: %w", err)
	}
	if err := e.takeLock(); err != nil {
		return err
	}
	e.restoreRuns()

	sock := rpc.SocketPath(e.home)
	// We hold the lock, so a socket file left here is from an engine that
	// died without cleaning up.
	if err := os.Remove(sock); err != nil && !os.IsNotExist(err) {
		e.Close()
		return fmt.Errorf("engine: remove stale socket: %w", err)
	}
	ln, err := net.Listen("unix", sock)
	if err != nil {
		e.Close()
		return fmt.Errorf("engine: listen on %s: %w", sock, err)
	}
	if err := os.Chmod(sock, 0o600); err != nil {
		ln.Close()
		e.Close()
		return fmt.Errorf("engine: %w", err)
	}
	e.ln = ln
	e.log.Printf("listening on %s (pid %d, %d runs restored)", sock, os.Getpid(), len(e.runs))
	return nil
}

func (e *Engine) takeLock() error {
	path := filepath.Join(e.home, LockFile)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_RDWR, 0o600)
	if err != nil {
		return fmt.Errorf("engine: %w", err)
	}
	if err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		f.Close()
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return &AlreadyRunningError{PID: readPID(path)}
		}
		return fmt.Errorf("engine: lock %s: %w", path, err)
	}
	// Record our pid for the message a second engine prints.
	if err := f.Truncate(0); err == nil {
		f.WriteAt([]byte(strconv.Itoa(os.Getpid())+"\n"), 0)
	}
	e.lock = f
	return nil
}

func readPID(path string) int {
	data, err := os.ReadFile(path)
	if err != nil {
		return 0
	}
	n, err := strconv.Atoi(string(bytes.TrimSpace(data)))
	if err != nil || n <= 0 {
		return 0
	}
	return n
}

// restoreRuns rebuilds the state of every run under home/runs with
// core.Restore, then resumes each unfinished one (reconcile) and watches its
// unit folder. A run that can't be restored or resumed is logged; it does
// not stop the engine.
func (e *Engine) restoreRuns() {
	ids, err := ListRuns(e.home)
	if err != nil {
		e.log.Printf("list runs: %v", err)
		return
	}
	for _, id := range ids {
		dir := RunDir(e.home, id)
		u, err := ReadUnit(dir)
		if err != nil {
			e.log.Printf("run %s not restored: %v", id, err)
			continue
		}
		s, err := core.Restore(dir, u)
		if err != nil {
			e.log.Printf("run %s not restored: %v", id, err)
			continue
		}
		e.mu.Lock()
		e.runs[id] = s
		e.mu.Unlock()
		if st := s.UnitState(); st == core.UnitComplete || st == core.UnitCancelled {
			continue
		}
		if err := e.loop.reconcile(id, u, s); err != nil {
			e.log.Printf("run %s restored but not resumed: %v", id, err)
		}
		if u.Key != "" {
			e.watchUnit(id, u.Key)
		}
	}
}

// Serve answers requests until ctx is cancelled, then removes the socket
// and releases the lock. Open must have succeeded.
func (e *Engine) Serve(ctx context.Context) error {
	if e.ln == nil {
		return errors.New("engine: Serve before Open")
	}
	err := rpc.Serve(ctx, e.ln, e.handle)
	e.Close()
	e.log.Printf("stopped")
	return err
}

// ListenAndServe is Open then Serve.
func (e *Engine) ListenAndServe(ctx context.Context) error {
	if err := e.Open(); err != nil {
		return err
	}
	return e.Serve(ctx)
}

// Close stops the unit folder watchers, then the agent sessions of the
// runs it started (their results are not recorded), stops listening, removes the socket and releases the
// lock. The socket goes first, so a new engine never loses its socket to
// us.
func (e *Engine) Close() {
	// Watchers first: they write through the run loop's open logs.
	e.stopWatches()
	e.loop.close()
	if e.ln != nil {
		e.ln.Close()
		os.Remove(rpc.SocketPath(e.home))
		e.ln = nil
	}
	if e.lock != nil {
		e.lock.Truncate(0)
		e.lock.Close() // releases the flock
		e.lock = nil
	}
}

func (e *Engine) handle(ctx context.Context, req rpc.Request) rpc.Response {
	e.mu.Lock()
	h := e.handlers[req.Cmd]
	e.mu.Unlock()
	if h == nil {
		return rpc.Fail(fmt.Errorf("unknown command %q", req.Cmd))
	}
	data, err := h(ctx, req.Args)
	if err != nil {
		return rpc.Fail(err)
	}
	return rpc.OK(data)
}
