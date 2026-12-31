---
pr: 4
title: "PR 4: Unit model and folder file parser"
blocked_by: [1]
---
Part of the Conflux first version (parent issue: {PARENT}).

Blocked by: PR 1. The GitHub "blocked by" links are the record; this line is for readers.

## Goal

Add internal/model (types) and internal/source/folder/parse.go (parsing only). A unit folder holds UNIT.md (YAML front matter plus a Markdown body that is the unit's goal) and items/<id>.md (YAML front matter plus a Markdown body that is the spec). Format: docs/design/AUTOMATE-WORK-LOCAL-DESIGN.md section "2. Work unit format", plus a `title:` field in item front matter.

## Contract / Interface

- `package model`
- `type RepoRef struct { Name, Path, Remote, Base string }`
- `type Budgets struct { Attempts int; AttemptTime time.Duration; CostUSD float64 }`
- `type Settings struct { OutsideActions, AutoAddProposed bool; MaxAgents, Priority int; Verifier, Batching *bool; FinalCheck string; Budgets Budgets }`
- `type Item struct { ID, Repo, Title, Spec, SpecHash string; DependsOn, Touches, Checks, SerialWith []string; Done bool }`
- `type Unit struct { Key, Name, Status, Goal, UnitBranch string; Repos map[string]RepoRef; Settings Settings; Items map[string]*Item }`
- `package folder`; `func ParseUnit(dir string) (*model.Unit, error)`: Key = absolute dir; Name = dir base name; UnitBranch defaults to "conflux/<Name>"; Item.ID = file name without .md; SpecHash = sha256 of the item file bytes.

## Out of scope

Graph validation (PR 5); clone resolution and the Source interface (PR 6); watching files.

## Constraints

ParseUnit never writes to dir. Unknown front matter keys are an error naming the file and key.

## Acceptance

- Table tests in internal/source/folder with fixture folders under testdata/: a valid two-repo unit, a missing UNIT.md, malformed YAML, an unknown key, defaults applied.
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
