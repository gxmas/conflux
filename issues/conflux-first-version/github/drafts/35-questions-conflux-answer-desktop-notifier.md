---
pr: 35
title: "PR 35: Questions, conflux answer, desktop notifier"
blocked_by: [18, 16]
---
Part of the Conflux first version (parent issue: {PARENT}).

Blocked by: PR 18, PR 16. The GitHub "blocked by" links are the record; this line is for readers.

## Goal

Turn `conflux-agent ask` outcomes and engine-raised questions into question.asked events with IDs "Q-<n>" per run, put the item in waiting (ReturnTo set), and end the session; add rpc and CLI `conflux answer <run> <Q-id> <answer>` writing question.answered (later answers get "already answered"), resuming the session with the answer when the adapter supports resume, or starting a fresh attempt with the question and answer in the prompt. Add internal/notify with a Notifier interface and a desktop notifier (osascript on macOS, notify-send on Linux) sending the question text plus the exact `conflux answer` command; notify on questions, unit complete, stuck, and final check failed.

## Contract / Interface

- `type Message struct { RunID, Kind, Title, Body, QuestionID string }`
- `type Notifier interface { Name() string; Notify(m Message) error; Closed(runID, questionID string) error }`
- rpc "answer" {"run_id","question_id","answer","channel"} -> Data {"accepted": bool, "reason": string}

## Out of scope

Tuios, tracker and exec notifiers; reminders.

## Constraints

Other items keep running while one waits; notifier failures are logged, never fatal.

## Acceptance

- Fake-adapter tests: an ask puts the item in waiting while another item starts; answer resumes it; a second answer is refused; a notifier stub receives the message.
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
