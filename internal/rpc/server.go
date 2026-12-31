package rpc

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"sync"
)

// MaxLine is the longest request line the server accepts.
const MaxLine = 16 << 20

// Handler answers one request. ctx is cancelled when the client's
// connection closes or the server stops, so a handler that blocks (waiting
// for a slot, say) can give up.
type Handler func(ctx context.Context, req Request) Response

// Serve accepts connections on ln and answers each request with h, until
// ctx is cancelled or ln fails. It closes ln and every connection, waits for
// running handlers to return, and returns nil when ctx was cancelled.
func Serve(ctx context.Context, ln net.Listener, h Handler) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	var (
		mu    sync.Mutex
		conns = map[net.Conn]bool{}
		wg    sync.WaitGroup
	)
	stopped := make(chan struct{})
	go func() {
		<-ctx.Done()
		ln.Close()
		mu.Lock()
		for c := range conns {
			c.Close()
		}
		mu.Unlock()
		close(stopped)
	}()

	var err error
	for {
		c, aerr := ln.Accept()
		if aerr != nil {
			if ctx.Err() == nil {
				err = fmt.Errorf("rpc: accept: %w", aerr)
			}
			break
		}
		mu.Lock()
		if ctx.Err() != nil {
			mu.Unlock()
			c.Close()
			break
		}
		conns[c] = true
		mu.Unlock()
		wg.Add(1)
		go func() {
			defer wg.Done()
			serveConn(ctx, c, h)
			mu.Lock()
			delete(conns, c)
			mu.Unlock()
		}()
	}
	cancel()
	<-stopped
	wg.Wait()
	return err
}

// serveConn answers the requests on c one at a time. A reader goroutine
// cancels the connection's context as soon as the client goes away, even
// while a handler is running.
func serveConn(ctx context.Context, c net.Conn, h Handler) {
	defer c.Close()
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()

	lines := make(chan []byte)
	go func() {
		defer cancel()
		defer close(lines)
		sc := bufio.NewScanner(c)
		sc.Buffer(make([]byte, 0, 64<<10), MaxLine)
		for sc.Scan() {
			line := append([]byte(nil), sc.Bytes()...)
			select {
			case lines <- line:
			case <-ctx.Done():
				return
			}
		}
	}()

	enc := json.NewEncoder(c)
	for {
		select {
		case line, ok := <-lines:
			if !ok {
				return
			}
			if err := enc.Encode(handle(ctx, line, h)); err != nil {
				return
			}
		case <-ctx.Done():
			return
		}
	}
}

func handle(ctx context.Context, line []byte, h Handler) (resp Response) {
	var req Request
	if err := json.Unmarshal(line, &req); err != nil {
		return Fail(fmt.Errorf("bad request: %w", err))
	}
	if req.Cmd == "" {
		return Fail(errors.New("bad request: no cmd"))
	}
	defer func() {
		if r := recover(); r != nil {
			resp = Fail(fmt.Errorf("%s: internal error: %v", req.Cmd, r))
		}
	}()
	return h(ctx, req)
}

// OK returns a successful response carrying data marshalled as JSON (no
// Data when data is nil).
func OK(data any) Response {
	if data == nil {
		return Response{OK: true}
	}
	b, err := json.Marshal(data)
	if err != nil {
		return Fail(fmt.Errorf("marshal response: %w", err))
	}
	return Response{OK: true, Data: b}
}

// Fail returns an error response.
func Fail(err error) Response {
	return Response{Error: err.Error()}
}
