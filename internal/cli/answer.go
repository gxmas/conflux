package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/gxmas/conflux/internal/engine"
	"github.com/gxmas/conflux/internal/rpc"
)

// runAnswer handles `conflux answer <run> <question-id> <answer>`. The
// answer is every argument after the question ID, joined by spaces, so free
// text needs no quotes. An answer the engine refuses (the question is
// already answered or unknown) prints the reason and exits 1.
func runAnswer(args []string, stdout, stderr io.Writer) int {
	if len(args) < 3 || args[0] == "" || args[1] == "" || strings.TrimSpace(strings.Join(args[2:], "")) == "" {
		fmt.Fprintln(stderr, "usage: conflux answer <run> <question-id> <answer>")
		return 2
	}
	answer := strings.Join(args[2:], " ")
	client, err := Dial()
	if err != nil {
		fmt.Fprintf(stderr, "conflux answer: %v\n", err)
		return 1
	}
	defer client.Close()
	var out engine.AnswerData
	in := engine.AnswerArgs{RunID: args[0], QuestionID: args[1], Answer: answer, Channel: engine.ChannelCLI}
	if err := client.Call(rpc.CmdAnswer, in, &out); err != nil {
		printCallError(stderr, "answer", err)
		return 1
	}
	if !out.Accepted {
		fmt.Fprintf(stderr, "conflux: %s\n", out.Reason)
		return 1
	}
	fmt.Fprintf(stdout, "answered %s\n", args[1])
	return 0
}
