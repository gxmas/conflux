// Package agent defines the adapter interface between the engine and a
// coding agent (design section "6. The agent adapter").
//
// Adapters never decide outcomes. They start, stop and stream events,
// nothing else. The agent reports its results through the conflux-agent
// command, which writes into Task.OutDir; the engine reads that folder when
// the session ends. Retries and interpretation stay in the engine.
package agent

import (
	"context"
	"encoding/json"
	"time"
)

// Role is what an agent session is for.
type Role string

// The roles an agent session can have.
const (
	RoleItem       Role = "item"
	RoleIntegrator Role = "integrator"
	RoleVerifier   Role = "verifier"
)

// Policy is the agent-neutral permission policy (safety layer 1). Each
// adapter translates it into its agent's own permission format.
type Policy struct {
	WriteDirs    []string // the worktree, shared build caches, the repo's shared .git folder
	ReadDirs     []string // read-only snapshots
	DenyCommands []string // everything is allowed except these: command prefixes, or patterns where "*" matches any text
	AllowHosts   []string // network hosts the agent may reach
}

// Task is everything an adapter needs to start one agent session.
type Task struct {
	Role     Role
	RunID    string
	ItemID   string
	Worktree string // the session's working directory

	PromptFile     string // the prompt, given to the agent as its first message
	SystemFile     string // role instructions
	OutDir         string // the attempt's output folder ($CONFLUX_OUT)
	TranscriptPath string // where the adapter saves the session's events
	PathPrepend    string // folders put first on the agent's PATH (conflux-agent, conflux-run)
	Model          string // the model for this role; empty means the agent's default

	ResumeToken   string // non-empty: resume this session instead of starting fresh
	ResumeMessage string // the message delivered on resume (an answer, for example)

	ReadOnlyDirs []string // snapshot folders the agent may read
	Env          []string // the complete environment, "KEY=value"; adapters add only their declared credentials

	Policy       Policy
	TimeLimit    time.Duration // zero means none
	CostLimitUSD float64       // the unit's remaining budget; zero means none
}

// Capabilities describes what an adapter supports and needs.
type Capabilities struct {
	Resume        bool     // sessions can be resumed with a token
	CostReport    bool     // events and exits carry cost
	NativeSandbox bool     // the agent has a sandbox of its own (not used by Conflux, see the design)
	Hosts         []string // network hosts the agent itself needs
	CredentialEnv []string // environment variables the agent needs passed through
}

// Event is one progress record from a session, for the transcript and the
// live view.
type Event struct {
	Kind    string          // adapter-defined, such as "text", "tool", "result"
	Text    string          // human-readable summary
	CostUSD float64         // cost so far, when the adapter reports it
	Raw     json.RawMessage // the agent's original record, if any
}

// Exit is how a session ended.
type Exit struct {
	Code        int     // the agent process's exit code
	CostUSD     float64 // total cost, when the adapter reports it
	Interrupted bool    // the session was stopped (Stop or context cancellation)
}

// StopMode says how to stop a session.
type StopMode int

const (
	// StopGraceful lets the agent wind down (pause).
	StopGraceful StopMode = iota
	// StopNow ends the session at once (pause now, cancel).
	StopNow
)

func (m StopMode) String() string {
	switch m {
	case StopGraceful:
		return "graceful"
	case StopNow:
		return "now"
	default:
		return "unknown"
	}
}

// Adapter starts agent sessions.
type Adapter interface {
	Name() string
	Capabilities() Capabilities
	Start(ctx context.Context, t Task) (Session, error)
}

// Session is one running agent.
type Session interface {
	// Events streams progress. The channel is closed when the session ends,
	// before Wait returns.
	Events() <-chan Event
	// Wait blocks until the session ends. The error reports a failure to
	// run the agent, not the agent's own exit code, which is in Exit.
	Wait() (Exit, error)
	// Stop asks the session to end. It is safe to call more than once and
	// after the session has ended.
	Stop(m StopMode)
	// ResumeToken identifies the session for a later resume; empty when
	// the adapter cannot resume.
	ResumeToken() string
}
