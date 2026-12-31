---
pr: 16
title: "PR 16: Agent adapter interface and fake agent"
blocked_by: [15]
---
Part of the Conflux first version (parent issue: {PARENT}).

Blocked by: PR 15. The GitHub "blocked by" links are the record; this line is for readers.

## Goal

Add internal/agent (the adapter interface) and internal/agent/fake (a deterministic test adapter that runs a script of actions in the worktree), per docs/design/AUTOMATE-WORK-LOCAL-DESIGN.md section "6. The agent adapter".

## Contract / Interface

- `type Role string` ("item","integrator","verifier")
- `type Policy struct { WriteDirs, ReadDirs, DenyCommands, AllowHosts []string }`
- `type Task struct { Role Role; RunID, ItemID, Worktree, PromptFile, SystemFile, OutDir, TranscriptPath, PathPrepend, Model, ResumeToken, ResumeMessage string; ReadOnlyDirs, Env []string; Policy Policy; TimeLimit time.Duration; CostLimitUSD float64 }`
- `type Capabilities struct { Resume, CostReport, NativeSandbox bool; Hosts, CredentialEnv []string }`
- `type Event struct { Kind, Text string; CostUSD float64; Raw json.RawMessage }`
- `type Exit struct { Code int; CostUSD float64; Interrupted bool }`
- `type StopMode int` (StopGraceful, StopNow)
- `type Adapter interface { Name() string; Capabilities() Capabilities; Start(ctx context.Context, t Task) (Session, error) }`
- `type Session interface { Events() <-chan Event; Wait() (Exit, error); Stop(m StopMode); ResumeToken() string }`
- `package fake`: `type Action struct { Write map[string]string; Commit string; Agent []string; Sleep time.Duration; Exit int }`; `func New(scripts map[string][]Action) agent.Adapter` (key "<item>/<attempt>" or "<role>/<item>"; Agent runs `conflux-agent` args with the Task's env).

## Out of scope

The Claude Code adapter (PR 25); the engine.

## Constraints

The fake adapter lives in internal/agent/fake and is never registered in the shipped binary.

## Acceptance

- Tests running a fake session that writes a file, commits, calls `conflux-agent done`, and ends with outcome.json present.
- `go build ./...`, `go vet ./...` and `go test ./...` pass on the branch.

## Context

Conflux is a Go tool that runs a work unit (a graph of items, possibly
spanning several git repos) by running ready items in parallel in their own
worktrees with coding agents and merging finished items into one unit
branch per repo. The design is docs/design/AUTOMATE-WORK-LOCAL-DESIGN.md
(sections "1." to "9."); the first-version plan is
issues/conflux-first-version/ (brief.md, verification.md, approach.md).
Repo: ~/Perso/github/gxmas/conflux (it already holds docs/design/,
issues/ and HANDOFF.md). Go module: github.com/gxmas/conflux (public repo
https://github.com/gxmas/conflux). Every PR keeps `go build ./...`,
`go vet ./...` and `go test ./...` green, adds no network access to tests,
and uses only the Go standard library plus gopkg.in/yaml.v3,
github.com/bmatcuk/doublestar/v4, github.com/fsnotify/fsnotify and
pgregory.net/rapid unless the PR says otherwise.

Plan: issues/conflux-first-version/ (brief.md, approach.md, verification.md, pr-slices.md).
