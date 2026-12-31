package rpc_test

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"net"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/gxmas/conflux/internal/rpc"
)

// shortHome returns a temp dir short enough for a Unix socket path (macOS
// allows about 104 bytes; t.TempDir can be longer).
func shortHome(t *testing.T) string {
	t.Helper()
	dir, err := os.MkdirTemp("", "cfx")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	return dir
}

func startServer(t *testing.T, home string, h rpc.Handler) {
	t.Helper()
	ln, err := net.Listen("unix", rpc.SocketPath(home))
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan error, 1)
	go func() { done <- rpc.Serve(ctx, ln, h) }()
	t.Cleanup(func() {
		cancel()
		if err := <-done; err != nil {
			t.Errorf("Serve: %v", err)
		}
	})
}

func TestCallRoundTrip(t *testing.T) {
	home := shortHome(t)
	startServer(t, home, func(ctx context.Context, req rpc.Request) rpc.Response {
		switch req.Cmd {
		case "echo":
			var v map[string]string
			if err := json.Unmarshal(req.Args, &v); err != nil {
				return rpc.Fail(err)
			}
			return rpc.OK(v)
		case "nodata":
			return rpc.OK(nil)
		case "boom":
			panic("kaboom")
		default:
			return rpc.Fail(errors.New("nope"))
		}
	})

	c, err := rpc.Dial(home, false)
	if err != nil {
		t.Fatal(err)
	}
	defer c.Close()

	// Several calls on one connection.
	for i := 0; i < 3; i++ {
		var out map[string]string
		if err := c.Call("echo", map[string]string{"a": "b"}, &out); err != nil {
			t.Fatal(err)
		}
		if out["a"] != "b" {
			t.Fatalf("out = %v", out)
		}
	}
	if err := c.Call("nodata", nil, nil); err != nil {
		t.Fatal(err)
	}
	err = c.Call("other", nil, nil)
	var re *rpc.RemoteError
	if !errors.As(err, &re) || re.Msg != "nope" {
		t.Fatalf("err = %v, want remote error nope", err)
	}
	if err := c.Call("boom", nil, nil); err == nil || !strings.Contains(err.Error(), "kaboom") {
		t.Fatalf("panic: err = %v", err)
	}
	// The connection still works after a handler panicked.
	if err := c.Call("nodata", nil, nil); err != nil {
		t.Fatal(err)
	}
}

func TestBadRequestLine(t *testing.T) {
	home := shortHome(t)
	startServer(t, home, func(ctx context.Context, req rpc.Request) rpc.Response { return rpc.OK(nil) })
	conn, err := net.Dial("unix", rpc.SocketPath(home))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	r := bufio.NewReader(conn)
	for _, line := range []string{"not json\n", `{"args":{}}` + "\n"} {
		conn.Write([]byte(line))
		reply, err := r.ReadBytes('\n')
		if err != nil {
			t.Fatal(err)
		}
		var resp rpc.Response
		if err := json.Unmarshal(reply, &resp); err != nil || resp.OK || !strings.Contains(resp.Error, "bad request") {
			t.Errorf("%q: reply %s", line, reply)
		}
	}
}

func TestDisconnectCancelsHandler(t *testing.T) {
	home := shortHome(t)
	cancelled := make(chan struct{})
	started := make(chan struct{})
	startServer(t, home, func(ctx context.Context, req rpc.Request) rpc.Response {
		close(started)
		<-ctx.Done()
		close(cancelled)
		return rpc.Fail(ctx.Err())
	})
	conn, err := net.Dial("unix", rpc.SocketPath(home))
	if err != nil {
		t.Fatal(err)
	}
	conn.Write([]byte(`{"cmd":"wait","args":null}` + "\n"))
	<-started
	conn.Close()
	select {
	case <-cancelled:
	case <-time.After(5 * time.Second):
		t.Fatal("handler not cancelled after the client went away")
	}
}

func TestDialWithoutEngine(t *testing.T) {
	if _, err := rpc.Dial(shortHome(t), false); err == nil || !strings.Contains(err.Error(), "engine not running") {
		t.Fatalf("err = %v", err)
	}
}
