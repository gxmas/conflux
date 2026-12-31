package prompt

import (
	"testing"

	"github.com/gxmas/conflux/internal/core"
)

func TestAnswerMessage(t *testing.T) {
	q := &core.Question{
		ID:      "Q-1",
		Text:    "Which table?\n\n# Context\n\nTwo exist.",
		Options: []string{"users", "accounts"},
		Answer:  "2",
	}
	want := `## Your question and its answer

Your work on this attempt stopped for a question. The worktree keeps everything done so far.

### You asked

Which table?

#### Context

Two exist.

Options:

1. users
2. accounts

### The answer

2 (option 2: accounts)

Go on with your item using this answer.
`
	if got := AnswerMessage(q); got != want {
		t.Errorf("AnswerMessage:\n%s\nwant:\n%s", got, want)
	}
}

func TestAnswerText(t *testing.T) {
	opts := []string{"a", "b"}
	tests := []struct {
		answer  string
		options []string
		want    string
	}{
		{"1", opts, "1 (option 1: a)"},
		{"3", opts, "3"},
		{"0", opts, "0"},
		{"use b", opts, "use b"},
		{"1", nil, "1"},
	}
	for _, tt := range tests {
		if got := answerText(&core.Question{Answer: tt.answer, Options: tt.options}); got != tt.want {
			t.Errorf("answerText(%q, %v) = %q, want %q", tt.answer, tt.options, got, tt.want)
		}
	}
}
