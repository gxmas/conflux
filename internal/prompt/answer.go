package prompt

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/gxmas/conflux/internal/core"
)

// AnswerMessage returns the text that carries the human's answer to an
// item agent's question q back to the item: the question, its options and
// the answer. An answer that is an option's number also gives that
// option's text. The engine sends it as the message of a resumed session,
// or appends it to the prompt of a fresh session of the same attempt.
func AnswerMessage(q *core.Question) string {
	var b strings.Builder
	b.WriteString("## Your question and its answer\n\n")
	b.WriteString("Your work on this attempt stopped for a question. The worktree keeps everything done so far.\n\n")
	b.WriteString("### You asked\n\n")
	b.WriteString(demote(strings.TrimSpace(q.Text), subBody))
	b.WriteString("\n\n")
	if len(q.Options) > 0 {
		b.WriteString("Options:\n\n")
		for i, o := range q.Options {
			fmt.Fprintf(&b, "%d. %s\n", i+1, o)
		}
		b.WriteString("\n")
	}
	b.WriteString("### The answer\n\n")
	b.WriteString(answerText(q))
	b.WriteString("\n\nGo on with your item using this answer.\n")
	return b.String()
}

// answerText is q's answer, followed by the option it names when it is an
// option's number.
func answerText(q *core.Question) string {
	n, err := strconv.Atoi(strings.TrimSpace(q.Answer))
	if err != nil || n < 1 || n > len(q.Options) {
		return q.Answer
	}
	return fmt.Sprintf("%s (option %d: %s)", q.Answer, n, q.Options[n-1])
}
