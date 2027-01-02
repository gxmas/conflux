---
repo: conflux
title: "Kill child processes as a group, and stop agents when the engine dies"
touches: [internal/engine/checks.go, internal/engine/owned.go, internal/runcli, internal/agent/claude]
---
Backlog item. Source: #21, #23, #24 reports; final report risks.

## Goal

Check commands and handler commands run under `sh -c`, and only the shell is killed on stop. `conflux-run` killed with SIGKILL leaves its child running. Agent processes outlive an engine that crashes or is killed. In a cabal project these leftovers keep building and testing, holding CPU, locks and dist-newstyle.

Start every child in its own process group (Setpgid) and signal the group on stop and timeout. Have the claude adapter do the same for the agent and its tools. On engine start, reconcile can find and stop sessions recorded as running whose process is still alive, or the agent wrapper can exit when its parent engine goes away.

## Acceptance

- A test kills the engine mid-check and mid-session and finds no surviving child processes.
- `go build ./...`, `go vet ./...` and `go test ./...` pass.
