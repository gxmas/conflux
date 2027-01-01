package core

// Event types written to a run's event log. The payload of each type is the
// struct named in its comment.
const (
	EvRunStarted        = "run.started"         // RunStartedData
	EvItemStarted       = "item.started"        // ItemStartedData
	EvItemFinished      = "item.finished"       // ItemFinishedData
	EvItemFailed        = "item.failed"         // ItemFailedData
	EvItemAsked         = "item.asked"          // ItemAskedData
	EvCheckStarted      = "check.started"       // CheckStartedData
	EvCheckPassed       = "check.passed"        // CheckResultData
	EvCheckFailed       = "check.failed"        // CheckResultData
	EvVerifyStarted     = "verify.started"      // no payload
	EvVerifyPassed      = "verify.passed"       // no payload
	EvVerifyFailed      = "verify.failed"       // VerifyFailedData
	EvItemQueued        = "item.queued"         // no payload
	EvBatchStarted      = "batch.started"       // BatchStartedData
	EvBisectStep        = "bisect.step"         // BisectStepData
	EvOwnedStripped     = "owned.stripped"      // OwnedStrippedData
	EvOverlapIgnored    = "overlap.ignored"     // OverlapIgnoredData
	EvMergeCandidate    = "merge.candidate"     // MergeCandidateData
	EvItemMerged        = "item.merged"         // ItemMergedData
	EvItemRework        = "item.rework"         // ItemReworkData
	EvQuestionAsked     = "question.asked"      // QuestionAskedData
	EvQuestionAnswered  = "question.answered"   // QuestionAnsweredData
	EvItemDropped       = "item.dropped"        // no payload
	EvUnitPaused        = "unit.paused"         // UnitPausedData
	EvUnitResumed       = "unit.resumed"        // no payload
	EvUnitCancelled     = "unit.cancelled"      // no payload
	EvFinalCheckStarted = "final_check.started" // no payload
	EvFinalCheckPassed  = "final_check.passed"  // no payload
	EvFinalCheckFailed  = "final_check.failed"  // FinalCheckFailedData
	EvUnitComplete      = "unit.complete"       // no payload
	EvSourceChanged     = "source.changed"      // SourceChangedData
	EvItemProposed      = "item.proposed"       // ItemProposedData
	EvItemAdded         = "item.added"          // ItemAddedData
	EvCostSpent         = "cost.spent"          // CostSpentData
	EvBudgetExceeded    = "budget.exceeded"     // BudgetExceededData
)

// Answers with a fixed meaning in question.answered.
//
// For a question about an item that is waiting: AnswerRetry sends it back to
// ready for a new attempt, AnswerDrop drops it, and any other answer returns
// it to the state it remembered (an item that was running goes to ready, so
// it gets a slot again before its session resumes).
//
// For a question about the dependents of a dropped item: AnswerDrop drops
// them too, AnswerRunWithout lets them run without it.
//
// A question about a proposal takes only one of its options: AnswerAccept
// lets item.added add the proposal, AnswerReject leaves it out.
//
// A question about a budget overrun takes only one of its options:
// AnswerRetry, AnswerDrop or AnswerRaiseLimit. Retry and raise both send
// the item back to ready with one more attempt; raise also raises the
// limit by the unit's budget for it.
const (
	AnswerRetry      = "retry"
	AnswerDrop       = "drop"
	AnswerRunWithout = "run_without"
	AnswerAccept     = "accept"
	AnswerReject     = "reject"
	AnswerRaiseLimit = "raise_limit"
)

// RunStartedData is the payload of run.started.
type RunStartedData struct {
	Unit          string            `json:"unit"`
	SpecHashes    map[string]string `json:"spec_hashes,omitempty"`    // item ID -> spec hash
	ProfileHashes map[string]string `json:"profile_hashes,omitempty"` // repo -> profile hash
	BaseCommits   map[string]string `json:"base_commits,omitempty"`   // repo -> commit
}

// Snapshot is a read-only worktree of another repo, pinned at a commit.
type Snapshot struct {
	Repo   string `json:"repo"`
	Commit string `json:"commit"`
	Path   string `json:"path"`
}

// ItemStartedData is the payload of item.started. Attempt is 1 for the first
// attempt. Starting a running item again with the same attempt is a restart
// of an interrupted attempt (after a crash or "pause now") and counts in
// Interrupted. Starting it with attempt+1 is the fresh agent after a failed
// check, verifier or rework, which kept the item's slot.
//
// ResumeToken identifies the agent session for a later resume (empty when
// the adapter can't resume or the agent did not start). Prompt and
// Transcript are the paths of the attempt's prompt.md and transcript.jsonl.
type ItemStartedData struct {
	Attempt     int        `json:"attempt"`
	Worktree    string     `json:"worktree"`
	Branch      string     `json:"branch"`
	BaseCommit  string     `json:"base_commit"`
	Snapshots   []Snapshot `json:"snapshots,omitempty"`
	ResumeToken string     `json:"resume_token,omitempty"`
	Prompt      string     `json:"prompt,omitempty"`
	Transcript  string     `json:"transcript,omitempty"`
}

// ItemFinishedData is the payload of item.finished.
type ItemFinishedData struct {
	Commit string `json:"commit"`
}

// ItemFailedData is the payload of item.failed. Output is a path to the saved
// output, not the output itself. Check is the kind of the failing check
// (CheckBuild...), empty when no check failed.
type ItemFailedData struct {
	Reason string `json:"reason"`
	Output string `json:"output,omitempty"`
	Check  string `json:"check,omitempty"`
}

// ItemAskedData is the payload of item.asked: the item's agent asked a question.
type ItemAskedData struct {
	QuestionID string `json:"question_id"`
}

// Kinds of check the engine runs, in CheckStartedData and CheckResultData.
const (
	CheckBuild     = "build"       // the repo profile's build
	CheckItem      = "check"       // one of the item's own checks
	CheckTest      = "test"        // the profile's scoped tests, or its full suite when they can't be scoped
	CheckMergeTest = "merge_test"  // the profile's merge test, on a merge candidate
	CheckFinal     = "final_check" // the unit's final_check command, in the final check
)

// CheckStartedData is the payload of check.started: the engine runs
// Command, a check of the given kind, for a verifying or merging item.
type CheckStartedData struct {
	Kind    string `json:"kind"`
	Command string `json:"command"`
	// Rerun, on a merge test whose candidate holds an item back after a
	// failed merge test, says which tests it runs: RerunFailedScoped or
	// RerunFull. Empty otherwise.
	Rerun string `json:"rerun,omitempty"`
}

// Values of CheckStartedData.Rerun.
const (
	// RerunFailedScoped: the tests that failed the item's last merge test,
	// plus the scoped tests of its test-only fix.
	RerunFailedScoped = "failed+scoped"
	// RerunFull: the profile's merge test.
	RerunFull = "full"
)

// CheckResultData is the payload of check.passed and check.failed. Log is
// the path of the file holding the check's full output.
type CheckResultData struct {
	Kind string `json:"kind"`
	Log  string `json:"log"`
}

// VerifyFailedData is the payload of verify.failed. Findings is the path of
// the file holding the verifier's findings.
type VerifyFailedData struct {
	Findings string `json:"findings"`
}

// BatchStartedData is the payload of batch.started.
type BatchStartedData struct {
	Repo  string   `json:"repo"`
	Items []string `json:"items"`
}

// BisectStepData is the payload of bisect.step: the checks of repo's
// batch failed, and the engine tests the candidate ending at the merge
// commit Testing to find the first failing item. Good is the last commit
// known to pass (the old unit branch tip when none has) and Bad the first
// merge commit known to fail.
type BisectStepData struct {
	Repo    string `json:"repo"`
	Good    string `json:"good"`
	Bad     string `json:"bad"`
	Testing string `json:"testing"`
}

// OwnedStrippedData is the payload of owned.stripped: the merge of a
// merging item dropped its changes to Files, integrator-owned files of
// Repo, before their handlers applied the item's report entries.
type OwnedStrippedData struct {
	Repo  string   `json:"repo"`
	Files []string `json:"files"`
}

// OverlapIgnoredData is the payload of overlap.ignored: the "## Overlap"
// section of the report of the event's item, which is merging, names
// Items, which are not items of the unit, so its overlap review leaves
// them out.
type OverlapIgnoredData struct {
	Items []string `json:"items"`
}

// MergeCandidateData is the payload of merge.candidate: the unit branch of
// Repo is about to move from Base to Commit, merging Items, each at its own
// merge commit in Commits (item ID -> commit; an item whose branch added
// nothing is at the commit before it).
type MergeCandidateData struct {
	Repo    string            `json:"repo"`
	Commit  string            `json:"commit"`
	Base    string            `json:"base,omitempty"`
	Items   []string          `json:"items"`
	Commits map[string]string `json:"commits,omitempty"`
}

// ItemMergedData is the payload of item.merged.
type ItemMergedData struct {
	Commit string `json:"commit"`
}

// ItemReworkData is the payload of item.rework. Notes is the path of the
// file holding the integrator's notes for the item.
type ItemReworkData struct {
	Notes string `json:"notes"`
}

// QuestionAskedData is the payload of question.asked. Item is empty for a
// question about the whole unit. Proposal is set, and Item empty, for a
// question about whether to add that proposal. Budget is set, with Item,
// for a question about the overrun of that budget kind by the item.
type QuestionAskedData struct {
	ID             string   `json:"id"`
	Item           string   `json:"item,omitempty"`
	Proposal       string   `json:"proposal,omitempty"`
	Budget         string   `json:"budget,omitempty"`
	Text           string   `json:"text"`
	Options        []string `json:"options,omitempty"`
	Recommendation string   `json:"recommendation,omitempty"`
	Tried          string   `json:"tried,omitempty"`
}

// QuestionAnsweredData is the payload of question.answered.
type QuestionAnsweredData struct {
	ID      string `json:"id"`
	Answer  string `json:"answer"`
	Channel string `json:"channel"`
}

// UnitPausedData is the payload of unit.paused.
type UnitPausedData struct {
	Now bool `json:"now"`
}

// FinalCheckFailedData is the payload of final_check.failed: the repo whose
// check failed and the path of the failure's log.
type FinalCheckFailedData struct {
	Repo string `json:"repo"`
	Log  string `json:"log"`
}

// SourceChangedData is the payload of source.changed: the unit's source no
// longer matches the spec hashes recorded in run.started. Items lists every
// item whose spec differs, was added or was removed, sorted; the latest
// event replaces earlier ones, and an empty list means the source matches
// again. Changes are not applied to a running unit in this version, so
// Apply ignores this event and status only shows a warning.
type SourceChangedData struct {
	Items []string `json:"items"`
}

// ItemProposedData is the payload of item.proposed: a new item proposed by
// the item agents of By, in the order they proposed it. Proposals with the
// same title are one proposal: a later event with the same ID and title
// replaces By.
type ItemProposedData struct {
	ID    string   `json:"id"`
	Title string   `json:"title"`
	By    []string `json:"by"`
}

// ItemAddedData is the payload of item.added: proposal ID joins the run's
// graph as an item. The unit must already hold the item, marked Proposed.
type ItemAddedData struct {
	ID string `json:"id"`
}

// CostSpentData is the payload of cost.spent: an agent session working for
// the event's item, or for the unit when it names none, ended having cost
// CostUSD. The run's cost is the sum of these.
type CostSpentData struct {
	CostUSD float64 `json:"cost_usd"`
}

// Kinds of budget, in BudgetExceededData and QuestionAskedData.
const (
	BudgetAttempts = "attempts" // attempts per item; Limit and Used count attempts
	BudgetTime     = "time"     // time per agent session; Limit and Used in seconds
	BudgetCost     = "cost"     // the unit's cost; Limit and Used in USD
)

// BudgetExceededData is the payload of budget.exceeded: the event's item
// went over its budget of the given kind. A question.asked about the item
// with the same Budget follows.
type BudgetExceededData struct {
	Kind  string  `json:"kind"`
	Limit float64 `json:"limit"`
	Used  float64 `json:"used"`
}
