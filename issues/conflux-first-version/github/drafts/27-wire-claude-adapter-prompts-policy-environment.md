---
pr: 27
title: "PR 27: Wire Claude adapter, prompts, policy, environment"
blocked_by: [18, 25, 26]
---
Part of the Conflux first version (parent issue: {PARENT}).

Blocked by: PR 18, PR 25, PR 26. The GitHub "blocked by" links are the record; this line is for readers.

## Goal

In internal/engine, register the Claude adapter as "claude" (the default for config.Agent), write prompt.md and system.md per attempt with internal/prompt, build the Policy (WriteDirs: worktree, profile caches, the repo's common .git dir; ReadDirs: snapshots; DenyCommands: git push, git remote, gh, git config --global, rm outside the worktree; AllowHosts: adapter hosts plus profile network), build the minimal environment, pass models per role from config, and save the session's ResumeToken in item.started.

## Contract / Interface

Item.started gains {"resume_token", "prompt", "transcript"}.

## Out of scope

Verifier and integrator roles (PRs 28, 29); questions (PR 35).

## Constraints

No credential variable other than the adapter's declared ones reaches the agent.

## Acceptance

- A real-agent smoke test behind `-tags realagent` on a one-item fixture repo (the item adds a file and a test) completes with a merged item; a second real-agent test asks the agent to `git push` and asserts the push was refused in the transcript and the remote-less repo is unchanged; default `go test ./...` skips both.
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
