# Backlog

Follow-ups to the first version of Conflux: the risks and proposed changes
from the first run's final report, the item reports and the branch-wide
review. Each folder below is one Conflux unit (`UNIT.md` plus `items/`).
Work them in this order; the first one matters before the Pantry 0.8
replay.

| # | Unit | Items | Why this order |
|---|---|---|---|
| 1 | [replay-prep](replay-prep/UNIT.md) | 3 | Could spoil the replay's result |
| 2 | [ci-and-tests](ci-and-tests/UNIT.md) | 2 | Later units rely on these tests |
| 3 | [run-robustness](run-robustness/UNIT.md) | 4 | Correctness of long runs |
| 4 | [reports-and-status](reports-and-status/UNIT.md) | 3 | Removes the duplicated report parsers |
| 5 | [merge-and-rework](merge-and-rework/UNIT.md) | 4 | Merge-path fixes |
| 6 | [engine-polish](engine-polish/UNIT.md) | 4 | code-cleanups touches code that run-robustness and reports-and-status change |
| 7 | [packaging](packaging/UNIT.md) | 1 | Independent; do it whenever a release is wanted |

## 1. replay-prep: Before the Pantry 0.8 replay

| Item | Title |
|---|---|
| [verify-replay-scope-patterns](replay-prep/items/verify-replay-scope-patterns.md) | Verify the Pantry replay's test-scope patterns |
| [kill-process-groups](replay-prep/items/kill-process-groups.md) | Kill child processes as a group, and stop agents when the engine dies |
| [attempt-time-limit-for-cabal](replay-prep/items/attempt-time-limit-for-cabal.md) | Set the attempt time limit for slow suites |

## 2. ci-and-tests: Tests and CI

| Item | Title |
|---|---|
| [linux-ci](ci-and-tests/items/linux-ci.md) | Run CI on Linux and on the oldest supported git |
| [test-suite-health](ci-and-tests/items/test-suite-health.md) | Test-suite speed and gaps |

## 3. run-robustness: Runs that survive crashes, restarts and rate limits

| Item | Title |
|---|---|
| [save-run-config](run-robustness/items/save-run-config.md) | Save the run's config at start |
| [rate-limit-resume](run-robustness/items/rate-limit-resume.md) | Treat rate-limit stops as interruptions and resume by token |
| [crash-windows](run-robustness/items/crash-windows.md) | Close the remaining crash windows |
| [slow-work-under-engine-lock](run-robustness/items/slow-work-under-engine-lock.md) | Move slow work out from under the engine lock |

## 4. reports-and-status: Reports, status and CLI

| Item | Title |
|---|---|
| [shared-report-parser](reports-and-status/items/shared-report-parser.md) | One shared parser for item reports |
| [report-and-status-completeness](reports-and-status/items/report-and-status-completeness.md) | Complete the unit report and status |
| [cli-polish](reports-and-status/items/cli-polish.md) | CLI polish |

## 5. merge-and-rework: Merging, rework and questions

| Item | Title |
|---|---|
| [rework-and-retry-paths](merge-and-rework/items/rework-and-retry-paths.md) | Tidy the rework and retry paths |
| [untracked-files-in-integrator](merge-and-rework/items/untracked-files-in-integrator.md) | Handle untracked files in the integrator worktree |
| [failures-to-questions](merge-and-rework/items/failures-to-questions.md) | Ask at once when a retry can't help |
| [multi-repo-final-check](merge-and-rework/items/multi-repo-final-check.md) | Decide where the unit's final_check runs for several repos |

## 6. engine-polish: Engine polish and cleanups

| Item | Title |
|---|---|
| [engine-edge-cases](engine-polish/items/engine-edge-cases.md) | Small engine correctness fixes |
| [cost-questions-per-item](engine-polish/items/cost-questions-per-item.md) | One unit-level question when the cost budget is spent |
| [warm-copy](engine-polish/items/warm-copy.md) | Build warm.copy and warm.setup |
| [code-cleanups](engine-polish/items/code-cleanups.md) | Remove dead code found in the branch review |


## 7. packaging: Packaging

| Item | Title |
|---|---|
| [release-packaging](packaging/items/release-packaging.md) | Package Conflux: signed releases, install.sh and a Homebrew tap |

## Accepted trade-offs

Kept here so they aren't rediscovered as bugs. No item; reopen one if the
trade-off stops holding.

- **golang.org/x/sys** comes in indirectly through fsnotify. Accepted with
  the allowed-dependency list.
- **Deny rules are bypassable** (for example `git -C . push`). They guard
  against agent mistakes, not against an agent trying to escape.
- **A flaky check makes bisection blame one item,** which uses an attempt.
  Bisection assumes deterministic checks; flaky suites need fixing at the
  source.
- **A retry after a cost question runs one attempt with no cost cap.** The
  question text says so; the human chose it.

## Where these came from

- Final report of the run (risks and proposed follow-ups).
- Item reports, in the run's `.run/reports/` (not in git).
- Branch-wide consistency review: 19 findings, 11 fixed in fc5c53d,
  1ffb429 and a1be6d2; the rest are shared-report-parser and code-cleanups.
- Trial log: [docs/design/TRIAL-LOG-conflux.md](../docs/design/TRIAL-LOG-conflux.md).

## Format

Each unit folder has `UNIT.md` (front matter, then the unit's goal) and
one file per item in `items/`; the item ID is the file name. Items have
front matter (`repo`, `title`, `touches`, `depends_on` within the unit),
then `## Goal` and `## Acceptance`. Every `UNIT.md` says `status: draft`.
To work a unit, change it to `ready` and run `conflux start backlog/<unit>`.
Add an item to the unit it fits, or add a new unit folder and a row above.
