# Verification: Conflux dashboard, phase 1 (Watch)

Status: planned, not run (written 2027-01-01 with `/plan-done`)

See also: [brief.md](brief.md), [approach.md](approach.md), items
[d01](items/d01-dashboard-command.md) to
[d05](items/d05-browser-notifications.md).

Phase 1 is done when someone who started a run can answer the brief's six
questions from the page alone, on a laptop and on a wide monitor, and
the page never changes a run. Answering, controls and the assistant are
phases 2 and 3 and aren't checked here.

## Prerequisites

- Go 1.27 and the repo's own test setup (`make test`, `make vet`,
  `make test-linux`). Observed working for the existing code, not yet for
  this work.
- The **fake agent** (`internal/agent/fake`), to make fixture runs. Which
  situations it can reach is experiment E3 of the approach.
- **Fixture homes**, one per situation: no runs; working; a question
  open; blocked (the unit state `stuck`); quiet too long; engine down; paused; complete; final check
  failed; two runs of one unit; a run whose files can't be read. They
  don't exist yet.
- A Chromium-family browser for the browser checks, which run on request
  and not under `go test ./...` (settled in the approach).
- The results of experiments E1 (how quiet a healthy run is) and E2
  (notifications from localhost). Two rows below are provisional until
  then.
- On the maintainer's machine only: the Conflux home holding the two
  real runs of the unit `manifest`. Their files hold local paths and
  prompts, so they never go in the repo.

## Independent references

The run story is new code that reads the same event log as everything
else, so a check that only re-reads the log would repeat its mistakes.
These references were produced another way:

- **`conflux status --json`**, which replays the log through
  `core.Replay`. It is existing, tested code. For any log, and any prefix
  of it, the story's item states, attempts and questions must agree
  with it.
- **The engine's own report** of the real run
  `manifest-20270101-6e48` (`report.md`, written when the run ended):
  final check passed, cost $18.32, eight items merged, `pr06` merged on
  attempt 3, `pr08` on attempt 2, one item added from a proposal. And of
  the earlier run `manifest-pilot-20270101-f781`: three items, cost
  $2.78. Together: eleven items, $21.10.
- **What the human saw during that run**: one question, asked about 70
  minutes in and answered "accept" about 6 minutes later; the run took
  about 1 hour 35 minutes.
- **The mock the human tested and approved**
  ([mock/](mock/)), for layout and wording.

## Requirements and checks

| Requirement | Check | Passing evidence | Leaves unverified |
|---|---|---|---|
| The run story agrees with the engine (d02) | For every fixture log, build the story at every prefix of the log and compare with `status` at the same prefix. Property test over generated logs with `rapid` | Item states, attempt counts, questions and the unit state agree at every prefix; no prefix fails to build | Event orders that neither the fixtures nor the generator produce |
| Every event type is accounted for (d02) | A test lists the constants in `internal/core/events.go` and requires each to be handled by the story or named in an "ignored" list with a reason | The test fails when a new event type is added and not classified | That each handled type is handled correctly; the row above covers that |
| Stages over time are right (d02) | Fixtures with a known script: an item sent back by the verifier, one failing a check, one dropped, one waiting to merge behind another, a batch bisected, a run paused and resumed | Each item's stages are in order, don't overlap, start when its dependencies merged, and end at its merge; a sent-back attempt ends at the failure and the next starts after it; nothing is "running" during a pause that stopped agents | How the stages look when drawn |
| Costs add up (d02) | Fixture with costs on items and on no item | Item costs plus the unattached cost equal the sum of every `cost.spent` event, to the cent | That the agent reported its cost correctly |
| The real run reads back right (d02), local only | Build the story for the two real runs on the maintainer's machine | $18.32 and $2.78; eight and three items, all merged; `pr06` three attempts, `pr08` two; one added item, proposed by `pr10`; one question answered "accept"; final check passed; result branch `conflux/manifest` | Other real runs |
| A broken run doesn't hide the others (d02) | Fixture home with one run whose log is cut mid-line and one whose `unit.json` is missing | The torn last line is dropped as `status` does; the unreadable run is listed with its error; every other run still shows | Damage elsewhere in a file |
| The JSON is a contract (d02) | The story's example in `docs/cli-json.md`, checked by `internal/cli/json_test.go` | Same fields and JSON types as the example; lists are `[]`, never `null` | |
| Existing output is unchanged | `make test` and `make vet` with no edit to existing examples in `docs/cli-json.md`; `git diff go.mod` | Both pass; existing `--json` examples untouched; no new module (one would be raised with the human first) | |
| Last activity and the engine's state (d03) | Fixture runs with a known last event time; a real engine started and then killed with `kill -9` | The story's last-activity time is the newest sign of life the approach settles on after E1; "engine running" is true while the engine answers `ping` and false after the kill, including when a stale socket file is left behind | An engine that is alive but hung |
| One condition per run, in a fixed order (d03) | A table test over fixtures, one per condition, plus combinations: question open and paused; engine down and question open; complete and engine down | Order: complete or finished with problems, then engine down, then waiting for you, then blocked, then paused, then quiet, then working. A complete run, and a run waiting for an answer, is never shown as blocked or quiet. The unit state `stuck` gives "Blocked: nothing can move forward" with the blocked items; the word "stuck" appears nowhere on the page | |
| **Provisional:** quiet too long (d03) | Fixture whose last sign of life is older than the threshold, and one just inside it; a fixture in a long check | Shown as quiet too long, and as working; the long check isn't flagged by mistake | The threshold, and whether file times are enough, come from E1. Until then this row has no number |
| The command (d01) | Run `conflux dashboard` from another folder with only the binary; with a chosen port; with a port already in use; with no runs | It serves the embedded page and prints its address; the chosen port is used; a taken port gives a clear error and exit 1; no runs gives the "nothing yet" page | |
| Local only (d01) | Inspect the listening address; send a request with a `Host` header that isn't localhost; load the page in the browser check with the network log on | Listens on 127.0.0.1 only; the foreign `Host` is refused; the page makes no request outside its own address, so fonts and scripts are embedded | Other ways a local page could leak |
| It never changes a run (d01) | Hash every file under the fixture home, serve it, load every page, follow updates for a while, hash again | Identical hashes; the Conflux home gains no file | |
| It works while the engine is down (d01) | Serve a fixture home with no engine | Every page loads; running runs show as stopped with the command to start the engine | |
| Home (d01) | Fixture home with two runs of one unit and runs in each condition; the browser check reads the page's text | One row per unit, with a combined count and cost; rows in the order of the conditions above; a "Needs you" row per open question, per blocked run and per quiet run; finished units listed apart | Whether the order feels right with many more units |
| A run's page (d01) | Browser check on the fixture runs | Every item appears in the graph and in the list; merged, running and not-started items are told apart; a not-started item names what it waits for; a sent-back item shows each attempt and where its findings are; an unknown run ID gives a "no such run" page | That the graph is easy to read; the review below covers that |
| A finished run's summary (d01) | Fixtures: complete; final check failed; cancelled | Complete lists items merged, final check passed, items needing more than one try, items added, total cost with earlier runs of the unit, and the branch with the result. A failed final check is named first and the run isn't called complete. A cancelled run says how many items merged | |
| Where later phases are missing | Browser check on the question fixture | A question shows Conflux's own text, its options, the recommendation and the `conflux answer` command to copy. No button answers, pauses or stops anything | |
| Live updates (d04) | Append events to a fixture log while a client listens; create a new run folder; append a burst of 20 events | An update arrives within the configured delay of each change, 5 seconds by default (settled 2027-01-01); with the delay set to another value, that value holds; the new run appears without a restart; the burst gives one update, not 20 | Behavior over hours |
| The connection recovers (d04) | Stop the server while a page is open, then start it again | The page says the connection is lost, then shows current data again without a reload | Sleep and wake of the machine |
| No leak of followers (d04) | Connect and disconnect 50 clients in a test | The number of goroutines returns to its starting level | |
| The tab's title (d04) | Browser check across the fixtures | The title names a unit that needs an answer, a quiet run, or the engine being down, and is plain "Conflux" otherwise; it changes back when the cause goes away | |
| **Provisional:** browser notifications (d05) | Manual, in the maintainer's browser, on a fixture run driven through: question asked, question answered, run complete | With `desktop` absent from the config's `notifiers`: permission is asked once; one notification per event; none repeats after a reload or a reconnect; clicking one opens the question or the run. With `desktop` present: the page asks for no permission and sends nothing, and the tab's title still changes | Depends on E2. If localhost can't notify, this row becomes: the desktop notifier's message holds the page's address |
| Both screen sizes | Browser check at 1280, 1920 and 3840 pixels wide on every fixture | No JavaScript error; no sideways overflow; no text cut off or overlapping | Firefox and Safari; widths in between |
| Usable without a mouse, and readable | Manual: reach every row, item and link with the keyboard and see where the focus is; measure text contrast in both themes | Everything reachable; contrast at least 4.5 to 1 for text | Screen readers |
| Nothing private in the repo | `grep -rn` for home paths and the maintainer's name under `testdata/`, the embedded page and `issues/dashboard/mock/` | No match | Private details that aren't paths |
| Platforms | `make test` on the development machine; `make test-linux` | Both pass | macOS wasn't observed for this work |
| **Matches the approved design** | Screenshots of each fixture beside the mock's matching situation, at the three widths, reviewed by the human | The human finds the same layout, order and wording, apart from the phase 2 and 3 parts listed in the approach | |
| **End to end: the human's test** | With the dashboard open on a fixture home, and once on a real run, the human answers without help: what needs me; is it alive; how far along; why was this retried; is it complete and what did it cost; what do I do when the engine is down | Each answered from the page in a few seconds, with no hesitation the human wants fixed. Where they hesitate is a finding, not a pass | That other users find it as clear. One person tested the mock |

## Recorded for comparison, not pass or fail

- Time to build the snapshot for the real Conflux home, and for a home
  with 50 runs.
- Size of the embedded page.
- During the next real run: the longest stretch the page showed "quiet"
  for a run that was in fact working.

No targets: there is no baseline for any of them.

## Settled with the human (2027-01-01)

1. **Update delay.** Settled 2027-01-01: 5 seconds by default, and the
   user can change it.
2. **Two kinds of stuck.** Settled 2027-01-01. The page never says
   "stuck". Conflux's unit state `stuck` is shown as "Blocked: nothing
   can move forward", as a fact, with the blocked items. A run that
   Conflux believes is working but shows no sign of life is shown as
   "Quiet for 25 min", as an observation, with the item that was
   running. Both appear under "Needs you".
3. **Two notifiers.** Settled 2027-01-01: the desktop notifier wins.
   When `desktop` is in the engine config's `notifiers`, the page sends
   no browser notification and only changes its tab title. When it
   isn't, the page notifies.
