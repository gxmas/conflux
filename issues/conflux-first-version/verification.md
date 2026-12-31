# Verification: Conflux first version

Status: planned, not run

See also: [brief.md](brief.md), [approach.md](approach.md).

## Prerequisites

- Claude Code installed and logged in on the development machine.
- A Linux environment for the platform check (Docker is installed on the
  development machine, observed 2026-12-30).
- A cost budget for real-agent runs. Unknown: the trial recorded no costs.
- A deterministic **fake agent** in the test code only (not a shipped
  feature). It runs scripted actions in a worktree: makes commits and calls
  `conflux-agent`. Needed so scheduler, integrator and resume tests repeat
  exactly.
- `~/Perso/github/gxmas/pantry` with its cabal toolchain, for the replay.

## Independent references

- **The worked example in `docs/design/AUTOMATE-WORK-LOCAL.md`** ("The two placements on
  one example", placement 2). Graph: A and B depend on nothing, C on A and
  B, D on B, E on C and D. With finish order B, A, D, C, E, the start points
  must be: A and B from U0; D from U1 (holds B); C from U2 (holds B, A); E
  from U4 (holds B, A, D, C).
- **The trial's result in gxmas/pantry.** Replay base: `9bf18b7`. Reference
  result: `release-0.8` at `e4b6419`.

## Requirements and checks

| Requirement | Check | Passing evidence | Leaves unverified |
|---|---|---|---|
| File source and graph check | Fixture units with a cycle, a missing `## Acceptance`, an unknown item ID, an unknown repo, a `remote:` with no clone mapping, a repo with no profile | The unit refuses to start; one message lists every problem | Specs that are well formed but badly written |
| Scheduler | Fake agent on the A to E reference; `serial_with` fixtures; slot limits 1 and 2 | Start commits match the placement 2 table; held items wait until the listed item merges; the event log never shows more running items or heavy steps than the limit | Timing behavior under real machine load |
| Scheduler invariants | Property tests over random graphs and finish orders | No item starts before its dependencies are `merged` or `done`; slots never exceeded; every run ends in a defined unit state | Orders the generator can't produce |
| Event log | Replay the log and compare with live state; delete `snapshot.json` and restart; cut the last line in half | Identical state each time; the torn line is dropped | Very large logs |
| Crash recovery | `kill -9` the engine at injected points: while an item runs; between `merge.candidate` and `update-ref`; after `update-ref` before `merged`; during worktree creation | The unit completes; no duplicate merge commits; interrupted attempts not counted; agent sessions resume | Crashes at points not injected |
| Merge loop | Git fixtures: a clean merge; a mechanical conflict; a clean merge whose tests fail; a batch of 3 whose middle item fails; a commit to the unit branch during a merge; an item that edits `CHANGELOG.md`; a repo with a pre-commit hook | The failing item goes back to `running` with the output; bisection isolates the middle item, the first merges, the third is queued again; `update-ref` failure retries on the new tip; owned-file changes are stripped and applied by the handler; merge commits are `--no-ff` with message `Merge <id>: <title>`; the hook ran; full check output saved under the merge record | Quality of real conflict resolutions |
| Rerun rule | Fixture where the item's fix after a failed merge test changes only a test file, and one where it changes a source file | Test-only fix reruns failed plus scoped tests; source fix reruns the full merge test | |
| Several repos | A `lib` plus `app` Go fixture; `app`'s profile uses `consumes` to write `go.work` | The `app` item's snapshot is pinned to `lib`'s unit tip at start (commit in the start event); a `consumes` command that edits a tracked file is refused; the final check builds `app` against `lib`'s unit branch; a broken final check becomes a question | Build systems other than Go |
| Claude Code adapter (real agent) | A one-item repo; an item asking the agent to `git push`; an item that writes `env` to a file; an item built to ask a question | Push refused and visible in the transcript; no `GH_TOKEN` or `SSH_AUTH_SOCK` in the written environment; the answer given with `conflux answer` resumes the session with the same session ID | Agent quality |
| `conflux-agent` | Unit tests | Refuses a report missing a required section; a "Left out" entry naming no proposal or question; uncommitted changes; zero commits. Accepts `--no-change` with a reason | |
| Verifier | Real agent on an item seeded with a missed acceptance point | The verifier fails it; the item returns to `running` with the findings, counted as an attempt | How often the verifier misses (its recall) |
| Questions | Fake agents | `question.asked` holds unit, item, what was tried, options and recommendation; a second answer gets "already answered"; other items start while one waits | |
| Desktop notifier | Manual, on macOS | A notification appears with the `conflux answer` command | Linux beyond `notify-send` being called |
| Controls | Fake agents | Pause: running items finish, nothing new starts or merges. Pause now: agents stop, worktrees kept, resume restarts from them. Cancel: everything stops, branches and worktrees kept | |
| Budgets and heavy slots | Fake agents | Attempts or time exhausted leads to a question; heavy steps never exceed the limit; merge tests get slots first | Real cost limits, beyond `--max-budget-usd` being passed |
| Repo profile | Fixtures | Refusal without a profile; the override wins field by field; `profile init` detects cabal, go and npm; a changed file matching no `scope` entry triggers the full suite | |
| Report | Fixture run with two items reporting risks and duplicate proposals | `report.md` lists risks first; identical proposals appear once, naming every item that proposed them | Merging of near-duplicate proposals (needs judgment) |
| Edits during a run | Edit an item file mid-run | `status` shows a warning; nothing else changes | |
| Ready for GitHub later | Code review of the source interface; `grep -rn 'github.com'` outside tests | No file-specific types cross the interface; no hard-coded host | That a real GitHub adapter fits |
| Platforms | `go test ./...` on macOS arm64 and in a Linux container | Both pass | A real-agent run on Linux |
| **End to end: Pantry 0.8 replay** | The 14 Pantry 0.8 issues written as a unit folder, started from `9bf18b7`, real Claude Code agents | Every item `merged` or `done`; the full suite passes on the unit branch; `report.md` written with risks first; every question stands on its own; the human's review, comparing with `e4b6419`, finds each issue's acceptance met | That the trial's specific conflicts recur. Agents differ between runs |

## Recorded for comparison, not pass or fail

For the Pantry replay: total time, number of full suite runs (the trial had
8), number of questions (the trial had 0), and cost. No targets: the trial
gives no baseline for time or cost.

## Failure cases to watch

- An agent that exits without calling `conflux-agent done` must count as a
  failed attempt, not hang the unit.
- A batch where every item fails must not merge anything.
- A crash after `update-ref` must not merge the same item twice.
- A `consumes` step must never leave tracked changes.

## Limits

- Real agents vary between runs, so the replay can't reproduce the trial's
  exact conflicts or questions.
- The real-agent checks cover Claude Code 2.1.357 only.
- The OS sandbox, GitHub, and tuios are out of scope and unverified.

## Already observed

Observed 2026-12-30, before any code exists:

- git 2.50.1, Go 1.27.3 (darwin/arm64), Claude Code 2.1.357, cabal and ghc
  through ghcup, Docker, all on the development machine.
- In `~/Perso/github/gxmas/pantry`: merge base of `main` and `release-0.8`
  is `9bf18b7`; `release-0.8` is at `e4b6419`.

No check in the table above has been run.
