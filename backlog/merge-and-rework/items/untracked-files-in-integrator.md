---
repo: conflux
title: "Handle untracked files in the integrator worktree"
touches: [internal/engine/conflict.go, internal/engine/overlap.go, internal/engine/finalcheck.go, internal/engine/owned.go]
---
Backlog item. Source: #23, #30, #31, #34 reports.

## Goal

Resolutions stage tracked changes only, so a new file the integrator creates (and the build needs) isn't committed. Reports and notes integrator sessions write stay in _integrator across resets. A regenerate handler that writes an untracked, non-owned file goes unnoticed.

Give each integrator session its output folder outside the worktree (as for items), clean untracked non-ignored files on reset, and either stage or refuse new files explicitly.

## Acceptance

- After a session, `git status --porcelain` in _integrator is empty or the new files are committed.
- `go build ./...`, `go vet ./...` and `go test ./...` pass.
