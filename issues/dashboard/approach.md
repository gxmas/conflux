# Approach: Conflux dashboard, phase 1 (Watch)

Status: accepted 2027-01-01 (written with `/plan-approach`)

See also: [brief.md](brief.md), items [d01](items/d01-dashboard-command.md)
to [d05](items/d05-browser-notifications.md).

This covers phase 1 only: the pages, read-only, updating live. Answering
and controls (phase 2) and the assistant (phase 3) come later, and this
approach leaves room for them without building them.

## Recommendation

Run three small experiments that could change the design. Then build the
data first and the page second: a pure Go function that turns a run's
files into everything the page shows, tested without a browser, then a
small local web server, then a thin page in plain JavaScript that only
draws. Put every decision the page makes (conditions, counts, what needs
the user) in Go, where `go test` can check it.

Three decisions the backlog left open are settled here. The human
confirmed them on 2027-01-01:

| Decision | Recommendation | Main alternative, and why not |
|---|---|---|
| How the page is built | Plain HTML, CSS and JavaScript, no framework and no build step, built into the binary with `embed` | A framework (React, Svelte): adds Node and a build to a Go repo with four dependencies, for five views |
| How the page gets its data | `conflux dashboard` is its own process with an HTTP server on 127.0.0.1. It reads the run files, as `status` does, and pings the engine's socket | Serving from the engine: the page must work, and say so, when the engine is down |
| How the page stays current | Server-sent events: the server pushes a new snapshot when a run's event log changes | WebSocket: two-way, which phase 1 doesn't need. Polling: simpler, but slower or wasteful |

## Methods

The field is a local, read-only web dashboard served by a Go command-line
tool over an event-sourced store.

- **One pure function from files to a "run story".** Events, `unit.json`
  and the report go in; a value with everything the pages draw comes out
  (d02). It follows the project's own pattern: `engine.RunStatusOf`
  replays the log and never writes (`internal/engine/status.go`). It is
  testable with fixture logs and no browser.
- **Derive the stages from the engine's state machine, not from the
  mock.** The mock's script (`build-real.py`) maps events to stages from
  two observed runs. Those runs never produced `check.failed`,
  `item.failed`, `item.dropped`, `bisect.step`, `budget.exceeded`,
  `unit.paused` or `final_check.failed`. The mapping must come from
  `internal/core/apply.go`, which is the truth, and a test must fail when
  an event type in `internal/core/events.go` is neither handled nor
  listed as ignored.
- **The JSON is a documented contract.** Add the story to
  `docs/cli-json.md` with an example that `internal/cli/json_test.go`
  checks, as every other `--json` output is (project convention).
- **Logic in Go, drawing in JavaScript.** The story carries each run's
  condition (working, waiting for you, stuck, stopped, paused, complete,
  finished with problems), its counts, and what needs the user. The
  page doesn't decide; it draws. The graph's layout stays in JavaScript
  because it measures text. This keeps most of the behavior under
  `go test`, which a verifier can run.
- **Standard library first.** `net/http`, `embed` (already used by the
  `skill` package), `net/http/httptest` for the server's tests. Few
  dependencies suit a public binary (first-version approach). No new
  module is expected.
- **Server-sent events for updates**, fed by `eventlog.Follow`, with the
  same settle delay `status --follow` uses so a burst of events gives one
  update. The browser's `EventSource` reconnects by itself (web platform
  behavior, from recall: assumption). `status --follow` doesn't pick up
  runs created after it starts; the dashboard must, by watching the runs
  folder with `fsnotify`, which is already a dependency.
- **Fixture runs made with the fake agent** (`internal/agent/fake`), one
  per situation the mock tested: working, a question open, stuck, engine
  down, paused, complete, final check failed, no runs. They serve three
  purposes: Go test fixtures, the page's demo data
  (`conflux dashboard` pointed at a fixture home), and the screenshots
  compared with the mock. Real logs hold local paths and private
  prompts, so they don't go in the repo.
- **A browser smoke check as an opt-in make target**, like `test-linux`:
  load each fixture situation in a headless browser, fail on a JavaScript
  error or sideways overflow at laptop and wide-monitor widths. The mock
  was checked this way. It needs a Chromium-family browser, so it stays
  out of `go test ./...`.
- **Local-only, and refuse other hosts.** Bind to 127.0.0.1, and reject a
  request whose `Host` header isn't localhost, which stops another site
  from reading the page through DNS rebinding (from recall: assumption).
  The story holds local paths and run details. Checks on requests that
  change something belong to phase 2 (d06).

What would change this: if the page's logic can't live in Go without
sending the page half-drawn HTML, move the view logic to JavaScript and
test it with Node's built-in runner (`node --test`), at the cost of a
second test toolchain.

## Experiments first

None needs a new run or costs anything.

| Experiment | What to observe | How the finding changes the plan |
|---|---|---|
| **E1: how quiet is a healthy run?** Measure, in the two real runs under the Conflux home, the longest gap between signs of life: lines of each `transcript.jsonl` (99 of 250 lines in one sampled transcript carry a timestamp), events in `events.jsonl`, and writes to the `checks/` logs | The longest silent stretch of an item that was in fact working, per stage | Short gaps (a few minutes): "stuck" is a threshold on file times, computed by the dashboard, with no engine change. Long gaps (a build or test run with no output): file times aren't enough, and d03 needs a heartbeat from the engine or a check that the agent's process is alive |
| **E2: browser notifications from localhost.** Serve a stub page from 127.0.0.1 and, in the user's browser, ask for permission and send one notification | Does the permission prompt appear on plain `http://127.0.0.1`? Does clicking the notification focus the tab? (The mock ran from a file and could only imitate this) | Works: d05 as written. Blocked: d05 shrinks to the tab title, plus a link to the page in the message of the existing desktop notifier (`internal/notify`) |
| **E3: can the fake agent reach every situation?** Try to script each fixture situation listed above | Which event types and unit states the fake agent can't produce | A gap means a small addition to the fake agent first, or a hand-written log for that one fixture. It also gives the event-coverage test its list |

## Build order

Each step is testable on its own.

1. **The run story (d02).** The pure function, its fixtures from E3, the
   event-coverage test, the documented example. No server, no page.
2. **Signs of life (d03).** Last activity per run, and whether the engine
   runs (the `ping` command on the engine's socket exists). The threshold
   and its source come from E1. Added to the story.
3. **The server and a walking skeleton (d01, part 1).** `conflux
   dashboard`, the snapshot endpoint, the embedded page showing Home as
   the list: condition, cells, count, cost, one sentence. Runs grouped by
   unit.
4. **The run's page (d01, part 2).** The pipeline graph, the items, one
   item's story, the summary of a finished run. The mock's drawing code
   is the reference for the layout; it is rewritten to be readable, not
   copied, because it was written compactly for a throwaway.
5. **Live updates (d04).** Server-sent events, new runs picked up, the
   tab's title, a visible "connection lost" state.
6. **Notifications (d05).** As E2 allows, without doubling the desktop
   notifier.
7. **Last:** the smoke check target, and screenshots of each fixture
   beside the mock's, at 1280, 1920 and 3840 pixels wide, for the human
   to compare.

Parallel work: step 2 and steps 3 to 4 can run in parallel after step 1.
Step 5 needs step 3. Step 6 needs step 5.

## What phase 1 shows where later phases are missing

- **A question** shows Conflux's own text and options, with the
  `conflux answer` command to copy. The buttons come in phase 2, the
  plain summary in phase 3.
- **A retry** shows where the findings file is, and its first lines. The
  one-sentence reason comes in phase 3.
- **Pause, resume, stop** aren't on the page yet.

## What's needed

- **In place (observed 2027-01-01):** Go 1.27.5; `go.mod` at Go 1.27
  with `fsnotify`, `yaml.v3`, `doublestar` and `rapid`; `embed` in use;
  `eventlog.Follow` and the `ping` command; the fake agent; the JSON
  example check; Node 26.15.1 and a headless Chromium-family browser on
  the maintainer's machine; the event logs, transcripts and check logs of
  two real runs for E1.
- **The mock** is in [mock/](mock/), copied in on 2027-01-01 as the
  design reference. The one local path in `real-run.js` was removed, and
  its fonts (Alegreya Sans) come with their licence, the SIL Open Font
  License 1.1.
- **Missing:** a repo profile (`.conflux.yaml`) for the Conflux repo, and
  a unit folder, if Conflux is to build this itself. The acceptance
  checks (`/plan-done`) and the slices (`/pr-slices`) come after this
  document is accepted.

## Limits

- E1 measures two runs of one unit on one machine. A threshold that fits
  them may be wrong for a repo with a much longer build.
- The browser checks cover one Chromium-family browser on Linux. Firefox
  and Safari are unchecked.
- The approach doesn't establish that the page stays readable with many
  more items or runs than the mock's; the largest tested case is eleven
  units and eleven items.
- Nothing here is demonstrated yet: the decisions rest on reading the
  code and on the mock, not on a working server.

## Settled with the human (2027-01-01)

1. The three decisions in the table under "Recommendation" stand.
2. The mock, with its data from the `manifest` runs of Pantry, may go
   into this public repo as the design reference.
3. The browser check runs on request, as its own make target. It isn't
   part of `go test ./...`.
