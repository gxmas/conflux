// Package eventlog is a run's append-only event log: one JSON object per
// line in a file (events.jsonl), written by a single writer (the engine)
// and read without locks by anyone else.
//
// See docs/design/AUTOMATE-WORK-LOCAL-DESIGN.md, section "3. Saved state
// and the event log".
//
// A line is complete when it ends with a newline and parses as an event.
// Anything after the last newline is an unfinished or torn write and is
// ignored. A final newline-terminated line that does not parse is also
// treated as torn and dropped. An unparsable line anywhere else is
// corruption and is an error.
package eventlog

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"sync"
	"time"
)

// FormatVersion is the major format version this package writes and the
// newest one it reads.
const FormatVersion = 1

// Event is one line of the log.
type Event struct {
	Seq  int64           `json:"seq"`
	T    time.Time       `json:"t"`
	V    int             `json:"v"`
	Type string          `json:"type"`
	Repo string          `json:"repo,omitempty"`
	Item string          `json:"item,omitempty"`
	Data json.RawMessage `json:"data,omitempty"`
}

// ErrNewerVersion is returned (wrapped) when a log holds an event whose
// format version is newer than FormatVersion.
var ErrNewerVersion = errors.New("eventlog: log written by a newer format version")

// ErrCorrupt is returned (wrapped) when a line that is not the last one does
// not parse, or when sequence numbers are not consecutive.
var ErrCorrupt = errors.New("eventlog: corrupt log")

// pollInterval is how often Follow checks the file for new lines.
var pollInterval = 50 * time.Millisecond

// Log is the writer side of an event log. Only one Log should be open on a
// file at a time; the engine's lock guarantees that.
type Log struct {
	mu   sync.Mutex
	f    *os.File
	path string
	seq  int64 // last written Seq
	size int64 // bytes of complete lines in the file
}

// Open opens the log at path for appending, creating the file if it is
// missing. It loads the last Seq, refuses a log with a newer format version,
// and truncates a torn final line so the next append starts on a clean line.
func Open(path string) (*Log, error) {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_CREATE, 0o644)
	if err != nil {
		return nil, fmt.Errorf("eventlog: open: %w", err)
	}
	data, err := io.ReadAll(f)
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("eventlog: read %s: %w", path, err)
	}
	events, end, err := parse(data, 0)
	if err != nil {
		f.Close()
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	if end < int64(len(data)) {
		if err := f.Truncate(end); err != nil {
			f.Close()
			return nil, fmt.Errorf("eventlog: drop torn line: %w", err)
		}
		if err := f.Sync(); err != nil {
			f.Close()
			return nil, fmt.Errorf("eventlog: sync: %w", err)
		}
	}
	l := &Log{f: f, path: path, size: end}
	if n := len(events); n > 0 {
		l.seq = events[n-1].Seq
	}
	return l, nil
}

// Path returns the file the log writes to.
func (l *Log) Path() string { return l.path }

// LastSeq returns the Seq of the last event written, or 0 for an empty log.
func (l *Log) LastSeq() int64 {
	l.mu.Lock()
	defer l.mu.Unlock()
	return l.seq
}

// Append writes one event with the next Seq, the current time and
// FormatVersion, and syncs the file before returning. data is marshalled to
// JSON; nil means no data. A json.RawMessage is written as is.
func (l *Log) Append(typ, repo, item string, data any) (Event, error) {
	if typ == "" {
		return Event{}, errors.New("eventlog: empty event type")
	}
	var raw json.RawMessage
	if data != nil {
		b, err := json.Marshal(data)
		if err != nil {
			return Event{}, fmt.Errorf("eventlog: marshal data for %s: %w", typ, err)
		}
		if !bytes.Equal(b, []byte("null")) {
			raw = b
		}
	}

	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f == nil {
		return Event{}, errors.New("eventlog: log is closed")
	}
	e := Event{
		Seq:  l.seq + 1,
		T:    time.Now().UTC(),
		V:    FormatVersion,
		Type: typ,
		Repo: repo,
		Item: item,
		Data: raw,
	}
	line, err := json.Marshal(e)
	if err != nil {
		return Event{}, fmt.Errorf("eventlog: marshal event: %w", err)
	}
	line = append(line, '\n')
	if _, err := l.f.WriteAt(line, l.size); err != nil {
		// Drop whatever part of the line made it, so the file stays clean.
		_ = l.f.Truncate(l.size)
		return Event{}, fmt.Errorf("eventlog: write: %w", err)
	}
	if err := l.f.Sync(); err != nil {
		_ = l.f.Truncate(l.size)
		return Event{}, fmt.Errorf("eventlog: sync: %w", err)
	}
	l.size += int64(len(line))
	l.seq = e.Seq
	return e, nil
}

// Close closes the file. Append fails after Close.
func (l *Log) Close() error {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.f == nil {
		return nil
	}
	err := l.f.Close()
	l.f = nil
	return err
}

// ReadAll reads every complete event in the log at path. It drops a torn
// final line and returns an error for a torn line anywhere else, for
// non-consecutive Seq values and for a newer format version.
func ReadAll(path string) ([]Event, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("eventlog: %w", err)
	}
	events, _, err := parse(data, 0)
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return events, nil
}

// Follow sends every event with Seq >= fromSeq already in the log at path,
// then every event appended later, until ctx is done. The channel is closed
// when ctx is done or when the log turns out to be corrupt or of a newer
// format version. The file must exist when Follow is called.
func Follow(ctx context.Context, path string, fromSeq int64) (<-chan Event, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, fmt.Errorf("eventlog: %w", err)
	}
	ch := make(chan Event)
	go func() {
		defer close(ch)
		defer f.Close()
		var (
			offset  int64 // bytes of complete lines consumed
			lastSeq int64
		)
		buf := make([]byte, 0, 64*1024)
		for {
			fi, err := f.Stat()
			if err != nil {
				return
			}
			size := fi.Size()
			if size < offset {
				// The file shrank below lines we already sent: not a log
				// written by a single appending writer.
				return
			}
			if size > offset {
				n := size - offset
				if int64(cap(buf)) < n {
					buf = make([]byte, n)
				}
				buf = buf[:n]
				if _, err := f.ReadAt(buf, offset); err != nil && !errors.Is(err, io.EOF) {
					return
				}
				// A bad final line may be a torn write that the writer
				// will truncate on its next Open: wait instead of failing.
				events, end, err := parse(buf, lastSeq)
				if err != nil {
					return
				}
				for _, e := range events {
					lastSeq = e.Seq
					if e.Seq < fromSeq {
						continue
					}
					select {
					case ch <- e:
					case <-ctx.Done():
						return
					}
				}
				offset += end
			}
			select {
			case <-ctx.Done():
				return
			case <-time.After(pollInterval):
			}
		}
	}()
	return ch, nil
}

// parse decodes the complete lines in data. prevSeq is the Seq of the event
// just before data (0 at the start of the file). It returns the events and
// the number of bytes they span. Bytes after the last newline are ignored.
// A final newline-terminated line that does not parse is left out of the
// result and of the returned length, so Open truncates it and a follower
// looks at it again on its next poll. The first event of a file has Seq 1.
func parse(data []byte, prevSeq int64) ([]Event, int64, error) {
	var events []Event
	var pos int64
	line := 0
	for {
		i := bytes.IndexByte(data[pos:], '\n')
		if i < 0 {
			return events, pos, nil
		}
		line++
		raw := data[pos : pos+int64(i)]
		next := pos + int64(i) + 1
		isLast := bytes.IndexByte(data[next:], '\n') < 0
		var e Event
		if err := json.Unmarshal(raw, &e); err != nil || e.Seq == 0 || e.Type == "" {
			if isLast {
				return events, pos, nil
			}
			if err == nil {
				err = errors.New("missing seq or type")
			}
			return nil, 0, fmt.Errorf("%w: line %d at byte %d: %v", ErrCorrupt, line, pos, err)
		}
		if e.V > FormatVersion {
			return nil, 0, fmt.Errorf("%w: event seq %d has v %d, this build reads up to v %d",
				ErrNewerVersion, e.Seq, e.V, FormatVersion)
		}
		if e.Seq != prevSeq+1 {
			return nil, 0, fmt.Errorf("%w: line %d has seq %d after seq %d", ErrCorrupt, line, e.Seq, prevSeq)
		}
		prevSeq = e.Seq
		events = append(events, e)
		pos = next
	}
}
