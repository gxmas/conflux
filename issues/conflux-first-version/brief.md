---
title: Build a usable first version of Conflux (folder units, several repos, Claude Code)
status: planned
created: 2026-12-30
updated: 2026-12-30
component: conflux (new tool)
prs: []
---

# Brief: Conflux first version

Status: final

See also: [verification.md](verification.md), [approach.md](approach.md).

## Outcome and deliverable

A `conflux` binary, written in Go, for macOS and Linux. It runs a work unit
defined in a folder, spanning one or more git repos, from `conflux start`
to local unit branches that are ready and pass the final check across
repos. No human is in the loop unless work can't move forward.

Conflux implements "workflow 1": every ready item runs in parallel in its
own git worktree with its own coding agent, and finished items merge into
one unit branch per repo, through one integrator per repo. The full design
is in `docs/design/AUTOMATE-WORK-LOCAL-DESIGN.md` in the Conflux repo
(`~/Perso/github/gxmas/conflux/`). This first version implements that
design minus the parts listed under "Out of scope".

## Sources

All in `docs/design/` of the Conflux repo (`~/Perso/github/gxmas/conflux/`):

- `AUTOMATE-WORK-LOCAL-DESIGN.md`: every design decision (questions 1 to
  9), revised after the full trial. The main source.
- `AUTOMATE-WORK-LOCAL-USE-CASE.md`: how the tool is used. Its decisions are
  fixed unless the human reopens one.
- `TRIAL-LOG.md`: workflow 1 run by hand on 15 items of Pantry 0.8
  (gxmas/pantry), ending in pull request #17. Timings, conflicts, and
  what a tool needs.
- `AUTOMATE-WORK-LOCAL.md`: terms, the three workflows, and the worked
  example graph (A to E) used as a test reference.

## Settled decisions

| Decision | Choice | Reason when an option was ruled out |
|---|---|---|
| Units spanning repos | **Several repos in the first version**: a unit branch and integrator per repo, read-only snapshots of other repos, `consumes`, final check across repos | One repo only would likely force rework of the state model and scheduler when multi-repo arrives |
| Unit source | **Folders only** (`UNIT.md` plus `items/*.md`) | The GitHub adapter is sizeable and doesn't touch the engine; the first version should prove the engine |
| GitHub and GitHub Enterprise | **Intended as later sources.** The first version must not block them | Deferred, not dropped |
| Where the run ends | Local unit branches ready; no push, no pull request, no tracker updates | Outside actions are off by default in the use case |
| Agent | Claude Code adapter only | Other agents come through the `exec` adapter, later |
| Everything else | As settled in `AUTOMATE-WORK-LOCAL-DESIGN.md` | |
| Where this plan lives | `issues/` in the Conflux repo | |
| Code repository | `~/Perso/github/gxmas/conflux` itself, with the design in `docs/design/` | |

## What exists today (observed 2026-12-30)

- No code. The Conflux repo (`~/Perso/github/gxmas/conflux/`, branch
  `main`) holds only `docs/design/`, `issues/` and `HANDOFF.md`.
- Tools on the development machine: git 2.50.1, Go 1.27.3 (darwin/arm64),
  Claude Code 2.1.357, cabal and ghc (through ghcup), Docker.
- `~/Perso/github/gxmas/pantry`: the merge base of `main` and
  `release-0.8` is `9bf18b7` (the trial's starting point); `release-0.8`
  is at `e4b6419` (the trial's result).

## Scope

- **Engine and CLI:** `conflux serve` (one per user, started automatically by
  the CLI over a local socket). Commands: `start`, `status` (with `--json`
  and a follow mode), `answer`, `pause`, `pause --now`, `resume`, `cancel`,
  `clean`, `watch`, `profile init`, `export-proposed`. Every command can
  print JSON with `--json`.
- **The skill:** a `SKILL.md` installed with `conflux skill install`,
  calling the CLI with `--json`.
- **The file source:** `UNIT.md` and `items/`, the graph check when the unit
  is marked ready, `done: true`, `serial_with`.
- **Several repos:** a unit branch and an integrator per repo, read-only
  snapshots pinned at item start, `consumes`, the final check across repos.
- **Saved state:** the event log (`events.jsonl`), the snapshot, resuming
  after a crash or restart, pause, pause now, cancel.
- **The scheduler:** all item and unit states, machine-wide agent and
  heavy-step slots (defaults: half the cores, and one sixth of the cores),
  `conflux-run`, longest chain first, first come first served between
  units with optional priority, budgets (attempts and time per item,
  optional cost limit per unit).
- **The Claude Code adapter:** `conflux-agent`, the permission policy (all
  commands allowed except a deny list), the minimal environment, session
  resume.
- **The verifier agent,** on by default.
- **The integrator:** the merge loop with batching and bisection, the
  integrator agent for conflicts and overlap review, the owned-file
  handlers (`changelog`, `union`, `regenerate`, `command`), the end-of-run
  review of owned files, the rerun rule.
- **The repo profile:** `.conflux.yaml` in the repo, the override in
  `~/.config/conflux/repos/<name>.yaml`, refusal to start without one,
  `profile init`.
- **Questions:** the desktop notifier; answers through the CLI and the
  skill.
- **The unit report:** risks first, duplicate proposals merged.

## Out of scope (later, and intended)

- The GitHub and GitHub Enterprise source.
- Tracker updates, pushing, and opening pull requests (outside actions).
- The always-running service with scanning, and `conflux service install`.
- The OS sandbox (layer 2).
- tuios integration.
- The `exec` adapter, and agents other than Claude Code.
- Applying edits to a running unit. The first version detects edits to the
  unit folder during a run and warns in `status`.
- Early test merges of queued items.
- GitHub Projects.

## Constraints

- The source adapter interface must let GitHub and GitHub Enterprise plug
  in later without engine changes. No file-specific types cross it.
- No host is hard-coded to `github.com`: not in `remote:` values, not in
  any API base URL.
- Outside actions are a separate module, off and unused in this version.
- The engine never writes to the unit folder.
- The engine never commits with `--no-verify`; repo hooks run on every
  commit.
- The model and saved state handle several repos from the first commit.
- Settled design decisions are fixed unless the human reopens one. If one
  turns out not to work, stop and ask with the evidence.

## Completion summary

Done when the Pantry 0.8 unit, written as a unit folder and started from
`9bf18b7`, replays to a unit branch that passes the full suite and meets
every issue's acceptance in review; a two-repo test unit passes its final
check; crashes injected mid-run resume correctly; and questions, controls,
budgets and the integrator behave as designed. Details and checks:
[verification.md](verification.md).

## Open questions (not blocking)

- How GitHub Enterprise logins will work (assumed: a configurable host and
  token). Matters only for the later GitHub source.
- Whether the GitHub API allows sub-issues and "blocked by" links across
  repos. Matters only for the later GitHub source.
- The cost budget for real-agent runs. The trial recorded no costs.
