package notify

import (
	"reflect"
	"strings"
	"testing"
)

func TestDesktopCommand(t *testing.T) {
	m := Message{Title: `Q-1 "quoted"`, Body: "line 1\nline 2 'single'"}
	tests := []struct {
		goos string
		name string
		args []string
	}{
		{"darwin", "osascript", []string{
			"-e", "on run argv",
			"-e", "display notification (item 2 of argv) with title (item 1 of argv)",
			"-e", "end run",
			m.Title, m.Body,
		}},
		{"linux", "notify-send", []string{"--app-name=conflux", "--", m.Title, m.Body}},
	}
	for _, tt := range tests {
		t.Run(tt.goos, func(t *testing.T) {
			var gotName string
			var gotArgs []string
			d := &desktop{goos: tt.goos, run: func(name string, args ...string) error {
				gotName, gotArgs = name, args
				return nil
			}}
			if err := d.Notify(m); err != nil {
				t.Fatal(err)
			}
			if gotName != tt.name || !reflect.DeepEqual(gotArgs, tt.args) {
				t.Errorf("ran %s %q, want %s %q", gotName, gotArgs, tt.name, tt.args)
			}
		})
	}
}

func TestDesktopUnsupported(t *testing.T) {
	d := &desktop{goos: "plan9", run: func(string, ...string) error {
		t.Fatal("command run on an unsupported system")
		return nil
	}}
	if err := d.Notify(Message{Title: "t"}); err == nil || !strings.Contains(err.Error(), "plan9") {
		t.Fatalf("Notify = %v", err)
	}
	if err := d.Closed("run", "Q-1"); err != nil {
		t.Fatalf("Closed = %v", err)
	}
}

func TestByName(t *testing.T) {
	ns, err := ByName(nil)
	if err != nil || len(ns) != 1 || ns[0].Name() != DesktopName {
		t.Fatalf("default: %v, %v", ns, err)
	}
	ns, err = ByName([]string{"desktop", "cli", "pager"})
	if len(ns) != 1 || ns[0].Name() != DesktopName {
		t.Errorf("notifiers %v", ns)
	}
	if err == nil || !strings.Contains(err.Error(), "cli, pager") {
		t.Errorf("error %v", err)
	}
}

func TestAnswerCommand(t *testing.T) {
	if got, want := AnswerCommand("demo-20261231-ab12", "Q-3"), "conflux answer demo-20261231-ab12 Q-3 <answer>"; got != want {
		t.Errorf("AnswerCommand = %q, want %q", got, want)
	}
}
