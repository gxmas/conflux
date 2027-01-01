package cli

import (
	"fmt"
	"io"
	"strings"

	"github.com/gxmas/conflux/internal/engine"
	"github.com/gxmas/conflux/internal/rpc"
)

const answerUsage = "usage: conflux answer [--json] <run> <question-id> <answer>"

// answerResult is the --json output of answer.
type answerResult struct {
	RunID      string `json:"run_id"`
	QuestionID string `json:"question_id"`
	Accepted   bool   `json:"accepted"`
	Reason     string `json:"reason"`
}

// runAnswer handles `conflux answer [--json] <run> <question-id> <answer>`.
// The answer is every argument after the question ID, joined by spaces, so
// free text needs no quotes; flags go before the run, so the answer may
// start with a dash. An answer the engine refuses (the question is already
// answered or unknown) prints the reason, or with --json an answerResult
// with accepted false, and exits 1.
func runAnswer(args []string, stdout, stderr io.Writer) int {
	fs := newFlagSet(stderr, answerUsage)
	asJSON := fs.Bool("json", false, jsonFlagHelp)
	if err := fs.Parse(args); err != nil {
		return usageExit(err)
	}
	args = fs.Args()
	if len(args) < 3 || args[0] == "" || args[1] == "" || strings.TrimSpace(strings.Join(args[2:], "")) == "" {
		fmt.Fprintln(stderr, answerUsage)
		return 2
	}
	runID, qid, answer := args[0], args[1], strings.Join(args[2:], " ")
	client, err := Dial()
	if err != nil {
		fmt.Fprintf(stderr, "conflux answer: %v\n", err)
		return 1
	}
	defer client.Close()
	var out engine.AnswerData
	in := engine.AnswerArgs{RunID: runID, QuestionID: qid, Answer: answer, Channel: engine.ChannelCLI}
	if err := client.Call(rpc.CmdAnswer, in, &out); err != nil {
		printCallError(stderr, "answer", err)
		return 1
	}
	if *asJSON {
		code := printJSON(stdout, stderr, answerResult{RunID: runID, QuestionID: qid, Accepted: out.Accepted, Reason: out.Reason})
		if !out.Accepted {
			return 1
		}
		return code
	}
	if !out.Accepted {
		fmt.Fprintf(stderr, "conflux: %s\n", out.Reason)
		return 1
	}
	fmt.Fprintf(stdout, "answered %s\n", qid)
	return 0
}
