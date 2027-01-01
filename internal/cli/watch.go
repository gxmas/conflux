package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/gxmas/conflux/internal/config"
	"github.com/gxmas/conflux/internal/core"
	"github.com/gxmas/conflux/internal/engine"
)

// Layout of an item's attempts inside a run directory:
// items/<item>/attempt-<n>/transcript.jsonl.
const (
	itemsDir       = "items"
	attemptPrefix  = "attempt-"
	TranscriptFile = "transcript.jsonl"
)

// Longest result and tool argument watch prints before cutting with "...".
const (
	maxResultLen  = 500
	maxToolArgLen = 300
)

// watchPoll is how often watch looks for new transcript lines and attempts.
var watchPoll = 100 * time.Millisecond

// What a line of `conflux watch --json` reports: the wait for the first
// attempt, the start of an attempt, or a transcript line.
const (
	watchWaiting = "waiting"
	watchAttempt = "attempt"
	watchLine    = "line"
)

// watchEvent is one line of `conflux watch --json`. Attempt is 0 while
// waiting; Text is set for a transcript line only.
type watchEvent struct {
	Event   string `json:"event"`
	Attempt int    `json:"attempt"`
	Text    string `json:"text"`
}

// runWatch handles `conflux watch [--json] <run> <item>`: it follows the
// transcript of the item's latest attempt, printing text and tool use, and
// moves on to a newer attempt when one starts. With --json each printed
// line is a watchEvent on a line of its own. It reads files only, so it
// works with the engine stopped, and runs until interrupted.
func runWatch(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet(stderr, "usage: conflux watch [--json] <run> <item>")
	asJSON := fs.Bool("json", false, jsonFlagHelp)
	pos, err := parseFlags(fs, args)
	if err != nil {
		return usageExit(err)
	}
	if len(pos) != 2 || pos[0] == "" || pos[1] == "" {
		fs.Usage()
		return 2
	}
	home, runID, item := config.Home(), pos[0], pos[1]
	runDir := engine.RunDir(home, runID)
	if _, err := os.Stat(filepath.Join(runDir, core.EventsFile)); err != nil {
		fmt.Fprintf(stderr, "conflux: no run %q in %s\n", runID, filepath.Join(home, engine.RunsDir))
		return 1
	}
	if u, err := engine.ReadUnit(runDir); err == nil {
		if _, ok := u.Items[item]; !ok {
			fmt.Fprintf(stderr, "conflux: run %s has no item %q\n", runID, item)
			return 1
		}
	}

	ctx, stop := interruptContext()
	defer stop()

	enc := json.NewEncoder(stdout)
	emit := func(ev watchEvent) {
		if *asJSON {
			enc.Encode(ev)
			return
		}
		switch ev.Event {
		case watchWaiting:
			fmt.Fprintf(stdout, "-- waiting for %s to start\n", item)
		case watchAttempt:
			fmt.Fprintf(stdout, "-- attempt %d\n", ev.Attempt)
		default:
			fmt.Fprintln(stdout, ev.Text)
		}
	}

	itemDir := filepath.Join(runDir, itemsDir, item)
	attempt := 0
	var offset int64
	var partial []byte
	waiting := false
	for {
		if n := latestAttempt(itemDir); n > attempt {
			attempt, offset, partial = n, 0, nil
			emit(watchEvent{Event: watchAttempt, Attempt: attempt})
		}
		if attempt == 0 && !waiting {
			emit(watchEvent{Event: watchWaiting})
			waiting = true
		}
		if attempt > 0 {
			path := filepath.Join(itemDir, attemptPrefix+strconv.Itoa(attempt), TranscriptFile)
			data, err := readFrom(path, offset)
			if err != nil {
				fmt.Fprintf(stderr, "conflux: %v\n", err)
				return 1
			}
			offset += int64(len(data))
			partial = append(partial, data...)
			for {
				i := bytes.IndexByte(partial, '\n')
				if i < 0 {
					break
				}
				for _, l := range transcriptLines(partial[:i]) {
					emit(watchEvent{Event: watchLine, Attempt: attempt, Text: l})
				}
				partial = partial[i+1:]
			}
		}
		select {
		case <-ctx.Done():
			return 0
		case <-time.After(watchPoll):
		}
	}
}

// latestAttempt returns the highest n of the itemDir/attempt-<n> folders, or
// 0 when there are none.
func latestAttempt(itemDir string) int {
	entries, err := os.ReadDir(itemDir)
	if err != nil {
		return 0
	}
	best := 0
	for _, e := range entries {
		s, ok := strings.CutPrefix(e.Name(), attemptPrefix)
		if !ok || !e.IsDir() {
			continue
		}
		if n, err := strconv.Atoi(s); err == nil && n > best {
			best = n
		}
	}
	return best
}

// readFrom returns the bytes of path after offset. A missing file is empty:
// the agent may not have written anything yet.
func readFrom(path string, offset int64) ([]byte, error) {
	f, err := os.Open(path)
	if os.IsNotExist(err) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	fi, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if fi.Size() <= offset {
		return nil, nil
	}
	buf := make([]byte, fi.Size()-offset)
	n, err := f.ReadAt(buf, offset)
	if err != nil && err != io.EOF {
		return nil, err
	}
	return buf[:n], nil
}

// transcriptLine is the part of a transcript line watch reads. Claude
// stream-json lines have type and message; the fake adapter writes kind
// and text; the claude adapter adds conflux_stderr records with text.
type transcriptLine struct {
	Type    string `json:"type"`
	Subtype string `json:"subtype"`
	Kind    string `json:"kind"`
	Text    string `json:"text"`
	Result  string `json:"result"`
	Model   string `json:"model"`
	Message struct {
		Content json.RawMessage `json:"content"`
	} `json:"message"`
}

type transcriptBlock struct {
	Type  string          `json:"type"`
	Text  string          `json:"text"`
	Name  string          `json:"name"`
	Input json.RawMessage `json:"input"`
}

// transcriptLines turns one transcript line into the lines watch prints:
// text and tool use for claude stream-json, "[kind] text" for the fake
// adapter, and the line itself for anything else. Records with nothing to
// show (tool results, thinking, hooks) print nothing.
func transcriptLines(raw []byte) []string {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 {
		return nil
	}
	var l transcriptLine
	if err := json.Unmarshal(raw, &l); err != nil {
		return []string{string(raw)}
	}
	switch {
	case l.Type == "assistant":
		var out []string
		for _, b := range contentBlocks(l.Message.Content) {
			switch b.Type {
			case "text":
				if t := strings.TrimSpace(b.Text); t != "" {
					out = append(out, t)
				}
			case "tool_use":
				out = append(out, "> "+toolLine(b.Name, b.Input))
			}
		}
		return out
	case l.Type == "user", l.Type == "system" && l.Subtype != "init":
		return nil
	case l.Type == "system":
		return []string{"-- session started (" + l.Model + ")"}
	case l.Type == "result":
		s := "-- result: " + l.Subtype
		if r := strings.TrimSpace(l.Result); r != "" {
			s += ": " + shortenLine(r, maxResultLen)
		}
		return []string{s}
	case l.Type == "conflux_stderr":
		return []string{"stderr: " + l.Text}
	case l.Type == "" && l.Kind != "":
		return []string{"[" + l.Kind + "] " + l.Text}
	default:
		return []string{string(raw)}
	}
}

func contentBlocks(raw json.RawMessage) []transcriptBlock {
	var blocks []transcriptBlock
	if json.Unmarshal(raw, &blocks) == nil {
		return blocks
	}
	var text string
	if json.Unmarshal(raw, &text) == nil && text != "" {
		return []transcriptBlock{{Type: "text", Text: text}}
	}
	return nil
}

// toolLine is "Name: <command or path>" for a tool call.
func toolLine(name string, input json.RawMessage) string {
	var in map[string]any
	json.Unmarshal(input, &in)
	for _, k := range []string{"command", "file_path", "path", "pattern", "url", "description"} {
		if v, ok := in[k].(string); ok && v != "" {
			return name + ": " + shortenLine(v, maxToolArgLen)
		}
	}
	return name
}

func shortenLine(s string, n int) string {
	s = strings.ReplaceAll(s, "\n", " ")
	if len(s) <= n {
		return s
	}
	return s[:n] + "..."
}
