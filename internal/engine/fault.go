package engine

import "os"

// The fault hook, for crash-recovery tests: with FaultEnv set to one of the
// fault points, the engine exits with FaultExitCode when it reaches that
// point, as if it were killed there. With FaultEnv unset it does nothing.
const (
	FaultEnv      = "CONFLUX_FAULT"
	FaultExitCode = 137 // a SIGKILLed process's exit status
)

// Fault points.
const (
	// FaultItemRunning: item.started is recorded and the item's agent
	// session is running.
	FaultItemRunning = "item.running"
	// FaultMergeAfterCandidate: merge.candidate is recorded and the unit
	// branch has not moved yet.
	FaultMergeAfterCandidate = "merge.after_candidate"
	// FaultMergeAfterUpdateRef: the unit branch is at the candidate and
	// item.merged is not recorded yet.
	FaultMergeAfterUpdateRef = "merge.after_update_ref"
	// FaultWorktreeAfterAdd: a new item worktree is created and
	// item.started is not recorded yet.
	FaultWorktreeAfterAdd = "worktree.after_add"
)

// fault exits the process with FaultExitCode when FaultEnv names point.
func fault(point string) {
	if os.Getenv(FaultEnv) == point {
		os.Exit(FaultExitCode)
	}
}
