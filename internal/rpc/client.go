package rpc

import (
	"bufio"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"sync"
	"syscall"
	"time"
)

// EngineLog is the file in the Conflux home that an engine started by Dial
// writes its output to.
const EngineLog = "engine.log"

// EngineCommand returns the command Dial runs to start the engine in home:
// by default this executable with the argument "serve" and CONFLUX_HOME set
// to home. Tests replace it.
var EngineCommand = func(home string) (*exec.Cmd, error) {
	self, err := os.Executable()
	if err != nil {
		return nil, err
	}
	cmd := exec.Command(self, "serve")
	cmd.Env = append(os.Environ(), "CONFLUX_HOME="+home)
	return cmd, nil
}

// StartTimeout is how long Dial waits for an engine it started to listen.
var StartTimeout = 10 * time.Second

// Client is a connection to the engine. Its methods are safe for concurrent
// use; calls are sent one at a time.
type Client struct {
	mu   sync.Mutex
	conn net.Conn
	r    *bufio.Reader
}

// RemoteError is an error the engine returned for a call.
type RemoteError struct {
	Cmd string
	Msg string
}

func (e *RemoteError) Error() string { return e.Cmd + ": " + e.Msg }

// Dial connects to the engine of the Conflux home. When the socket can't be
// reached and autostart is true, it starts the engine in the background
// (output to home/engine.log) and waits up to StartTimeout for it to listen.
// Two clients starting the engine at once is harmless: the second engine
// exits because the first holds the lock, and both clients connect to the
// first.
func Dial(home string, autostart bool) (*Client, error) {
	sock := SocketPath(home)
	conn, err := net.Dial("unix", sock)
	if err == nil {
		return newClient(conn), nil
	}
	if !autostart {
		return nil, fmt.Errorf("engine not running (%s): %w", sock, err)
	}
	if serr := startEngine(home); serr != nil {
		return nil, fmt.Errorf("start engine: %w", serr)
	}
	deadline := time.Now().Add(StartTimeout)
	for {
		conn, err = net.Dial("unix", sock)
		if err == nil {
			return newClient(conn), nil
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("engine did not start within %s (see %s): %w",
				StartTimeout, filepath.Join(home, EngineLog), err)
		}
		time.Sleep(20 * time.Millisecond)
	}
}

func newClient(conn net.Conn) *Client {
	return &Client{conn: conn, r: bufio.NewReader(conn)}
}

// startEngine runs EngineCommand(home) detached in its own session, so it
// outlives the client and doesn't get the terminal's signals.
func startEngine(home string) error {
	if err := os.MkdirAll(home, 0o700); err != nil {
		return err
	}
	logf, err := os.OpenFile(filepath.Join(home, EngineLog), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		return err
	}
	defer logf.Close()
	cmd, err := EngineCommand(home)
	if err != nil {
		return err
	}
	cmd.Stdin = nil
	cmd.Stdout, cmd.Stderr = logf, logf
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setsid = true
	if err := cmd.Start(); err != nil {
		return err
	}
	// Reap the child if it exits while this process still runs.
	go cmd.Wait()
	return nil
}

// Call sends cmd with args (marshalled as JSON; nil sends null) and waits
// for the answer. When out is not nil the response's Data is unmarshalled
// into it. An error answer from the engine is a *RemoteError.
func (c *Client) Call(cmd string, args, out any) error {
	var raw json.RawMessage
	if args != nil {
		b, err := json.Marshal(args)
		if err != nil {
			return fmt.Errorf("%s: marshal args: %w", cmd, err)
		}
		raw = b
	}
	line, err := json.Marshal(Request{Cmd: cmd, Args: raw})
	if err != nil {
		return fmt.Errorf("%s: %w", cmd, err)
	}
	line = append(line, '\n')

	c.mu.Lock()
	defer c.mu.Unlock()
	if _, err := c.conn.Write(line); err != nil {
		return fmt.Errorf("%s: send: %w", cmd, err)
	}
	reply, err := c.r.ReadBytes('\n')
	if err != nil {
		return fmt.Errorf("%s: read reply: %w", cmd, err)
	}
	var resp Response
	if err := json.Unmarshal(reply, &resp); err != nil {
		return fmt.Errorf("%s: bad reply: %w", cmd, err)
	}
	if !resp.OK {
		if resp.Error == "" {
			resp.Error = "failed"
		}
		return &RemoteError{Cmd: cmd, Msg: resp.Error}
	}
	if out != nil {
		if len(resp.Data) == 0 {
			return fmt.Errorf("%s: reply has no data", cmd)
		}
		if err := json.Unmarshal(resp.Data, out); err != nil {
			return fmt.Errorf("%s: decode reply: %w", cmd, err)
		}
	}
	return nil
}

// Close closes the connection.
func (c *Client) Close() error { return c.conn.Close() }
