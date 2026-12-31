// Package notify tells the human about questions and about the end of a
// run, per docs/design/AUTOMATE-WORK-LOCAL-DESIGN.md section "9. Notifier
// and tracker adapters". The engine sends every question, unit complete,
// stuck and final check failed to each notifier, and calls Closed when a
// question is answered. Notifiers only send; answers come back through
// `conflux answer`.
package notify

import (
	"context"
	"fmt"
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// Message kinds.
const (
	KindQuestion         = "question"
	KindUnitComplete     = "unit_complete"
	KindStuck            = "stuck"
	KindFinalCheckFailed = "final_check_failed"
)

// Message is one notification. QuestionID is set for KindQuestion only.
type Message struct {
	RunID, Kind, Title, Body, QuestionID string
}

// Notifier sends messages to the human.
type Notifier interface {
	// Name is the notifier's name in the engine config.
	Name() string
	// Notify sends m. The engine logs an error; it never stops a run.
	Notify(m Message) error
	// Closed says that question questionID of run runID was answered, so
	// a notifier that can withdraw or update its message may do so.
	Closed(runID, questionID string) error
}

// DesktopName is the desktop notifier's name, the default notifier.
const DesktopName = "desktop"

// AnswerCommand returns the command that answers question questionID of
// run runID, with a placeholder for the answer.
func AnswerCommand(runID, questionID string) string {
	return fmt.Sprintf("conflux answer %s %s <answer>", runID, questionID)
}

// ByName returns the notifiers named in names, in order; no names means the
// desktop notifier alone. Unknown names are skipped and listed in the
// error, so the caller can log them and go on with the others.
func ByName(names []string) ([]Notifier, error) {
	if len(names) == 0 {
		return []Notifier{NewDesktop()}, nil
	}
	var ns []Notifier
	var unknown []string
	for _, name := range names {
		if name == DesktopName {
			ns = append(ns, NewDesktop())
			continue
		}
		unknown = append(unknown, name)
	}
	if len(unknown) > 0 {
		return ns, fmt.Errorf("unknown notifiers skipped: %s", strings.Join(unknown, ", "))
	}
	return ns, nil
}

// desktopTimeout bounds one run of the desktop notification command.
const desktopTimeout = 10 * time.Second

// desktop shows messages as desktop notifications: osascript on macOS,
// notify-send on Linux.
type desktop struct {
	goos string
	run  func(name string, args ...string) error
}

// NewDesktop returns the desktop notifier for this system. Its Notify
// fails on systems other than macOS and Linux.
func NewDesktop() Notifier {
	return &desktop{goos: runtime.GOOS, run: runCommand}
}

func (d *desktop) Name() string { return DesktopName }

func (d *desktop) Notify(m Message) error {
	name, args, err := desktopCommand(d.goos, m)
	if err != nil {
		return err
	}
	return d.run(name, args...)
}

// Closed does nothing: a desktop notification can't be withdrawn.
func (d *desktop) Closed(runID, questionID string) error { return nil }

// desktopCommand returns the command that shows m on goos. The title and
// body are passed as arguments, never inside a script, so they need no
// quoting.
func desktopCommand(goos string, m Message) (string, []string, error) {
	switch goos {
	case "darwin":
		return "osascript", []string{
			"-e", "on run argv",
			"-e", "display notification (item 2 of argv) with title (item 1 of argv)",
			"-e", "end run",
			m.Title, m.Body,
		}, nil
	case "linux":
		return "notify-send", []string{"--app-name=conflux", "--", m.Title, m.Body}, nil
	}
	return "", nil, fmt.Errorf("desktop notifications are not supported on %s", goos)
}

// runCommand runs name with args and returns an error holding its output
// when it fails or takes longer than desktopTimeout.
func runCommand(name string, args ...string) error {
	ctx, cancel := context.WithTimeout(context.Background(), desktopTimeout)
	defer cancel()
	out, err := exec.CommandContext(ctx, name, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("%s: %w: %s", name, err, strings.TrimSpace(string(out)))
	}
	return nil
}
