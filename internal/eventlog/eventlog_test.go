package eventlog

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func newPath(t *testing.T) string {
	t.Helper()
	return filepath.Join(t.TempDir(), "events.jsonl")
}

func mustOpen(t *testing.T, path string) *Log {
	t.Helper()
	l, err := Open(path)
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { l.Close() })
	return l
}

func mustAppend(t *testing.T, l *Log, typ, repo, item string, data any) Event {
	t.Helper()
	e, err := l.Append(typ, repo, item, data)
	if err != nil {
		t.Fatalf("Append(%s): %v", typ, err)
	}
	return e
}

func TestAppendAndReadBack(t *testing.T) {
	path := newPath(t)
	l := mustOpen(t, path)

	type finished struct {
		Commit  string `json:"commit"`
		Attempt int    `json:"attempt"`
	}
	e1 := mustAppend(t, l, "run.started", "", "", nil)
	e2 := mustAppend(t, l, "item.finished", "pantry", "catalog", finished{"9f3c", 1})
	e3 := mustAppend(t, l, "note", "", "x", json.RawMessage(`{"a":1}`))

	if e1.Seq != 1 || e2.Seq != 2 || e3.Seq != 3 {
		t.Fatalf("seqs = %d %d %d, want 1 2 3", e1.Seq, e2.Seq, e3.Seq)
	}
	if e1.V != FormatVersion || e1.T.IsZero() || e1.Data != nil {
		t.Fatalf("e1 = %+v", e1)
	}

	got, err := ReadAll(path)
	if err != nil {
		t.Fatalf("ReadAll: %v", err)
	}
	if len(got) != 3 {
		t.Fatalf("got %d events, want 3", len(got))
	}
	for i, want := range []Event{e1, e2, e3} {
		g := got[i]
		if g.Seq != want.Seq || g.Type != want.Type || g.Repo != want.Repo || g.Item != want.Item ||
			g.V != want.V || !g.T.Equal(want.T) || string(g.Data) != string(want.Data) {
			t.Errorf("event %d = %+v, want %+v", i, g, want)
		}
	}
	var f finished
	if err := json.Unmarshal(got[1].Data, &f); err != nil || f != (finished{"9f3c", 1}) {
		t.Errorf("data = %s (%v)", got[1].Data, err)
	}

	raw, _ := os.ReadFile(path)
	lines := strings.Split(strings.TrimSuffix(string(raw), "\n"), "\n")
	if len(lines) != 3 {
		t.Fatalf("file has %d lines, want 3:\n%s", len(lines), raw)
	}
	if strings.Contains(lines[0], `"data"`) || strings.Contains(lines[0], `"repo"`) {
		t.Errorf("empty fields not omitted: %s", lines[0])
	}
}

func TestAppendEmptyType(t *testing.T) {
	l := mustOpen(t, newPath(t))
	if _, err := l.Append("", "", "", nil); err == nil {
		t.Fatal("Append with empty type succeeded")
	}
}

func TestAppendAfterClose(t *testing.T) {
	l := mustOpen(t, newPath(t))
	l.Close()
	if _, err := l.Append("x", "", "", nil); err == nil {
		t.Fatal("Append after Close succeeded")
	}
}

func TestSeqContinuesAfterReopen(t *testing.T) {
	path := newPath(t)
	l, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	mustAppend(t, l, "a", "", "", nil)
	mustAppend(t, l, "b", "", "", nil)
	l.Close()

	l2 := mustOpen(t, path)
	if l2.LastSeq() != 2 {
		t.Fatalf("LastSeq after reopen = %d, want 2", l2.LastSeq())
	}
	if e := mustAppend(t, l2, "c", "", "", nil); e.Seq != 3 {
		t.Fatalf("seq after reopen = %d, want 3", e.Seq)
	}
	got, err := ReadAll(path)
	if err != nil || len(got) != 3 {
		t.Fatalf("ReadAll = %d events, %v", len(got), err)
	}
}

func TestTornLastLineDropped(t *testing.T) {
	for _, tc := range []struct {
		name string
		tail string
	}{
		{"no newline", `{"seq":3,"t":"2026-12-30T15:04:05Z","v":1,"ty`},
		{"complete json without newline", `{"seq":3,"t":"2026-12-30T15:04:05Z","v":1,"type":"c"}`},
		{"garbage with newline", "\x00\x00\x00\n"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := newPath(t)
			l, err := Open(path)
			if err != nil {
				t.Fatal(err)
			}
			mustAppend(t, l, "a", "", "", nil)
			mustAppend(t, l, "b", "", "", nil)
			l.Close()
			appendRaw(t, path, tc.tail)

			got, err := ReadAll(path)
			if err != nil {
				t.Fatalf("ReadAll: %v", err)
			}
			if len(got) != 2 {
				t.Fatalf("got %d events, want 2", len(got))
			}

			// The writer drops the torn line and continues on a clean line.
			l2 := mustOpen(t, path)
			if e := mustAppend(t, l2, "c", "", "", nil); e.Seq != 3 {
				t.Fatalf("seq = %d, want 3", e.Seq)
			}
			got, err = ReadAll(path)
			if err != nil || len(got) != 3 || got[2].Type != "c" {
				t.Fatalf("after reopen: %+v, %v", got, err)
			}
		})
	}
}

func TestTornMiddleLineIsError(t *testing.T) {
	path := newPath(t)
	l, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	mustAppend(t, l, "a", "", "", nil)
	l.Close()
	appendRaw(t, path, `{"seq":2,"t":"2026-`+"\n")
	appendRaw(t, path, `{"seq":3,"t":"2026-12-30T15:04:05Z","v":1,"type":"c"}`+"\n")

	if _, err := ReadAll(path); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("ReadAll err = %v, want ErrCorrupt", err)
	}
	if _, err := Open(path); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("Open err = %v, want ErrCorrupt", err)
	}
}

func TestSeqGapIsError(t *testing.T) {
	path := newPath(t)
	appendRaw(t, path,
		`{"seq":1,"t":"2026-12-30T15:04:05Z","v":1,"type":"a"}`+"\n"+
			`{"seq":3,"t":"2026-12-30T15:04:05Z","v":1,"type":"b"}`+"\n")
	if _, err := ReadAll(path); !errors.Is(err, ErrCorrupt) {
		t.Fatalf("ReadAll err = %v, want ErrCorrupt", err)
	}
}

func TestNewerVersionRefused(t *testing.T) {
	path := newPath(t)
	l, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	mustAppend(t, l, "a", "", "", nil)
	l.Close()
	appendRaw(t, path, `{"seq":2,"t":"2026-12-30T15:04:05Z","v":2,"type":"b"}`+"\n")

	if _, err := Open(path); !errors.Is(err, ErrNewerVersion) {
		t.Fatalf("Open err = %v, want ErrNewerVersion", err)
	}
	if _, err := ReadAll(path); !errors.Is(err, ErrNewerVersion) {
		t.Fatalf("ReadAll err = %v, want ErrNewerVersion", err)
	}
}

func TestReadAllMissingFile(t *testing.T) {
	if _, err := ReadAll(newPath(t)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("err = %v, want not exist", err)
	}
}

func TestFollowReceivesAppendedEvents(t *testing.T) {
	path := newPath(t)
	l := mustOpen(t, path)
	mustAppend(t, l, "a", "", "", nil)
	mustAppend(t, l, "b", "", "", nil)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch, err := Follow(ctx, path, 2)
	if err != nil {
		t.Fatalf("Follow: %v", err)
	}

	if e := recv(t, ch); e.Seq != 2 || e.Type != "b" {
		t.Fatalf("first event = %+v, want seq 2", e)
	}
	mustAppend(t, l, "c", "r", "i", map[string]int{"n": 1})
	e := recv(t, ch)
	if e.Seq != 3 || e.Type != "c" || e.Repo != "r" || e.Item != "i" || string(e.Data) != `{"n":1}` {
		t.Fatalf("appended event = %+v", e)
	}

	// A torn write in progress is not delivered until it is complete.
	appendRaw(t, path, `{"seq":4,"t":"2026-12-30T15:04:05Z","v":1,`)
	select {
	case e := <-ch:
		t.Fatalf("got event from torn line: %+v", e)
	case <-time.After(4 * pollInterval):
	}
	appendRaw(t, path, `"type":"d"}`+"\n")
	if e := recv(t, ch); e.Seq != 4 || e.Type != "d" {
		t.Fatalf("completed event = %+v", e)
	}

	cancel()
	select {
	case _, ok := <-ch:
		if ok {
			t.Fatal("event after cancel")
		}
	case <-time.After(2 * time.Second):
		t.Fatal("channel not closed after cancel")
	}
}

func TestFollowAfterWriterDropsTornLine(t *testing.T) {
	path := newPath(t)
	l, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	mustAppend(t, l, "a", "", "", nil)
	l.Close()
	appendRaw(t, path, `{"seq":2,"t":"20`)

	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	ch, err := Follow(ctx, path, 0)
	if err != nil {
		t.Fatal(err)
	}
	if e := recv(t, ch); e.Seq != 1 {
		t.Fatalf("first = %+v", e)
	}
	time.Sleep(2 * pollInterval)

	l2 := mustOpen(t, path) // truncates the torn line
	mustAppend(t, l2, "b", "", "", nil)
	if e := recv(t, ch); e.Seq != 2 || e.Type != "b" {
		t.Fatalf("second = %+v", e)
	}
}

func TestFollowMissingFile(t *testing.T) {
	if _, err := Follow(context.Background(), newPath(t), 0); err == nil {
		t.Fatal("Follow on a missing file succeeded")
	}
}

func recv(t *testing.T, ch <-chan Event) Event {
	t.Helper()
	select {
	case e, ok := <-ch:
		if !ok {
			t.Fatal("channel closed")
		}
		return e
	case <-time.After(5 * time.Second):
		t.Fatal("timed out waiting for event")
	}
	return Event{}
}

func appendRaw(t *testing.T, path, s string) {
	t.Helper()
	f, err := os.OpenFile(path, os.O_WRONLY|os.O_APPEND|os.O_CREATE, 0o644)
	if err != nil {
		t.Fatal(err)
	}
	defer f.Close()
	if _, err := f.WriteString(s); err != nil {
		t.Fatal(err)
	}
}
