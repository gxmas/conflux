# PR slices: Conflux dashboard, phase 1 (Watch)

Status: draft (written 2027-01-01 by following the `pr-slices` skill, from
[approach.md](approach.md)). Nothing is built.

**Settled with the human (2027-01-01):** runs of different unit folders
stay separate rows on Home, unlike in the mock, which joined two by hand;
`notifiers: [browser]` turns browser notifications on, since the desktop
notifier is the default; one timer drives live updates, in place of the
`eventlog.Follow` and folder watcher that [approach.md](approach.md) names.

See also: [brief.md](brief.md), [verification.md](verification.md),
[approach.md](approach.md), items [d01](items/d01-dashboard-command.md) to
[d05](items/d05-browser-notifications.md), the [mock](mock/README.md).

Each PR below is a self-contained prompt to paste into a fresh coding-agent
session, in dependency order. The "Shared context" paragraph applies to
every PR; paste it together with the PR prompt.

## Dependency map

```text
PR 1  Experiment E4: how quiet a healthy run is        (none)       parallel with 2, 3
PR 2  Experiment E5: notifications from localhost      (none)       parallel with everything before 20
PR 3  Fixture runs, one per situation                  (none)       parallel with 1, 2
PR 4  Run story: items, attempts, stages               (3)
PR 5  Run story agrees with the engine                 (4)          parallel with 6 to 20
PR 6  Run story: costs, questions, additions, result   (4)
PR 7  Run story read from a Conflux home               (6)          parallel with 8
PR 8  Dashboard snapshot: units and conditions         (6)          parallel with 7
PR 9  Snapshot: needs you, tab title, alerts           (8)          parallel with 10
PR 10 Signs of life and the settings                   (1, 7, 8)    parallel with 9
PR 11 conflux dashboard --json                         (9, 10)
PR 12 The local web server                             (11)
PR 13 Fixture homes on disk and the browser check      (3, 12)
PR 14 Page shell and Home                              (13)
PR 15 A run's page: items and one item's story         (14)         parallel with 18
PR 16 The pipeline graph                               (15)         parallel with 17, 18
PR 17 A finished run's summary, a question's page      (15)         parallel with 16, 18
PR 18 Server-sent updates                              (12)         parallel with 13 to 17
PR 19 The page updates itself                          (14, 18)     parallel with 15 to 17
PR 20 Browser notifications                            (2, 17, 19)  parallel with 16
PR 21 Side-by-side screenshots and user docs           (all)
```

PRs 1 and 2 have a step only the maintainer can do: PR 1 needs their
Conflux home, PR 2 needs their browser. Everything else runs without
them, except that PR 10 waits for PR 1 and PR 20 waits for PR 2.

## Shared context (paste with every PR)

Conflux is a Go tool (module github.com/gxmas/conflux, public repo) that
runs a work unit, a graph of items, by running coding agents in parallel
and merging finished items into one unit branch per repo. Each run has a
folder, `<home>/runs/<run>/`, with an append-only log `events.jsonl`, the
unit in `unit.json` and one folder per attempt. This work adds `conflux
dashboard`, a read-only local web page that shows the runs. The plan is in
issues/dashboard/: brief.md, approach.md, verification.md, and mock/, the
approved clickable mock, which is the reference for layout and wording.
Work from a base branch that contains issues/dashboard/. Logic lives in Go
and is tested with `go test`; the page's JavaScript only draws. Nothing in
this work writes to the Conflux home or starts the engine. Every PR keeps
`make build`, `make vet` and `make test` green, adds no module to go.mod,
adds no network access to tests, and puts no home path, person's name or
text from a real run in the repo. The page never uses the word "stuck":
the unit state `stuck` is worded "Blocked: nothing can move forward", and
silence is worded "Quiet for 25 min".

## PR 1: Experiment E4: how quiet a healthy run is

- **Goal:** Add `scripts/experiments/e4-quiet-run.sh` and
  `docs/experiments/e4-quiet-run.md`, and a row in
  `docs/experiments/README.md`. The script measures the longest silence
  between signs of life while an item was in fact working. The doc ends
  with the decision PR 10 builds on.
- **Contract / Interface:** `scripts/experiments/e4-quiet-run.sh <home>
  <run>...` prints one row per stage (writing, tests, review, merging,
  final check): number of stretches, longest and 95th-percentile silence
  in seconds. Signs of life are: event times in `events.jsonl`, timestamps
  on `transcript.jsonl` lines (including those in `verifier/` folders), and
  the modification times of the `checks/` and `merge-checks/` logs. The doc
  has a "## Findings" table and a "## Decision" section stating exactly:
  the files whose modification time counts as a sign of life, and the
  default `quiet_after` duration, at least twice the longest healthy
  silence. If that duration exceeds 30 minutes, the decision says "file
  times are not enough" and names what the engine must add.
- **Out of scope:**
  - Any change under `internal/`.
  - Starting a run or calling a model.
  - Measuring CPU use or process state.
- **Constraints:** The script only reads. Its output and the doc hold
  numbers and stage names only: no paths, prompts, item titles or
  transcript text. State that the sample is one unit on one machine, and
  that a modification time shows only the last write to a file.
- **Verify:** The maintainer runs the script on the runs in their Conflux
  home and the doc holds its output. A checksum of every file under the
  runs measured is the same before and after. `grep -n "/home/\|/Users/"
  docs/experiments/e4-quiet-run.md` finds nothing.

## PR 2: Experiment E5: notifications from localhost

- **Goal:** Add `scripts/experiments/e5-notify/` (a stub page and the
  small Go program that serves it) and `docs/experiments/e5-notify.md`,
  with a row in `docs/experiments/README.md`. It settles whether a page on
  `http://127.0.0.1` can show desktop notifications.
- **Contract / Interface:** `go run ./scripts/experiments/e5-notify`
  prints an address on 127.0.0.1. The page has two buttons, "Allow
  notifications" and "Send one in 5 seconds"; clicking the notification
  focuses the tab and changes its hash to `#clicked`. The doc ends with a
  "## Findings" table (permission prompt appears, notification shows with
  the tab in the background, click focuses the tab, the same `tag` twice
  shows once, permission survives a server restart on the same port) and a
  "## Decision" line: "works" or "blocked, because ...".
- **Out of scope:**
  - Service workers and push messages.
  - Any change under `internal/`.
  - Automating the browser.
- **Constraints:** Standard library only. Bind to 127.0.0.1. Name the
  browser and operating system tested, and list the others as untested.
- **Verify:** `go vet ./...` passes. The maintainer runs the five checks
  by hand and the table holds what they saw.

## PR 3: Fixture runs, one per situation

- **Goal:** Add package `internal/fixture`, which builds the files of an
  invented run for each situation the dashboard must show. Later PRs use it
  in Go tests and in the browser check.
- **Contract / Interface:**
  ```go
  package fixture

  // Run is the content of one run folder.
  type Run struct {
      ID     string
      Unit   *model.Unit
      Events []eventlog.Event  // Seq from 1, V set, times ending at now
      Files  map[string]string // path relative to the run folder -> content
  }

  // Situations returns every situation's name, sorted.
  func Situations() []string

  // Runs returns the runs of a situation, its times relative to now.
  func Runs(situation string, now time.Time) ([]Run, error)
  ```
  Situations: `none` (no runs), `working`, `question`, `blocked`, `quiet`,
  `paused`, `paused-now`, `complete`, `final-check-failed`, `cancelled`,
  `two-runs` (two runs with the same `model.Unit.Key`), `many` (eleven
  units), `sent-back` (one item each sent back by `verify.failed`,
  `check.failed` with `item.failed`, `item.rework` and a failed merge test;
  one dropped), `bisect` (a batch of three bisected), `budget`
  (`budget.exceeded` with its question), `proposal` (`item.proposed`,
  question, answer, `item.added`). Engine down is not a situation: it is
  any of these served without an engine. Together the runs hold every event
  constant of `internal/core/events.go` and at least one `cost.spent` with
  an item and one without. Paths in payloads start with the placeholder
  `{{RUN}}`, the run folder.
- **Out of scope:**
  - Writing to disk (PR 13).
  - Changing the fake agent or the engine.
  - Damaged runs; the tests that need them damage a copy.
- **Constraints:** Invented names and text only. `quiet` has its last
  event two hours before now, `working` ten seconds before now. The package
  is imported only by tests and by a tool under `internal/tools/`.
- **Verify:** `go test ./internal/fixture` checks that every run replays
  with `core.Replay` without error; that `UnitState()` is `stuck` for
  `blocked`, `waiting` for `question`, `paused` for the paused ones,
  `complete` and `cancelled` for theirs; that the union of event types
  equals the constants of `events.go`, read from its source with
  `go/parser`; and that two calls with the same `now` give equal results.

## PR 4: Run story: items, attempts, stages

- **Goal:** Add package `internal/story` with a pure function that turns a
  run's unit and events into the history of each item: its attempts, and
  the stages of each attempt with start and end times.
- **Contract / Interface:**
  ```go
  package story

  type Run struct {
      RunID     string     `json:"run_id"`
      Unit      string     `json:"unit"`
      UnitKey   string     `json:"unit_key"`
      State     string     `json:"state"`      // core.UnitState
      StartedAt *time.Time `json:"started_at"` // null before run.started
      EndedAt   *time.Time `json:"ended_at"`   // unit.complete or unit.cancelled
      Items     []Item     `json:"items"`      // sorted by ID
  }
  type Item struct {
      ID        string    `json:"id"`
      Title     string    `json:"title"`
      Repo      string    `json:"repo"`
      State     string    `json:"state"`       // core.ItemState
      DependsOn []string  `json:"depends_on"`
      Attempt   int       `json:"attempt"`
      Attempts  []Attempt `json:"attempts"`
  }
  type Attempt struct {
      N        int       `json:"n"`
      Stages   []Stage   `json:"stages"`
      SentBack *SentBack `json:"sent_back"`    // null unless it was sent back
  }
  type Stage struct {
      Kind  string     `json:"kind"` // writing, tests, review, merge_queue, merging
      Start time.Time  `json:"start"`
      End   *time.Time `json:"end"`  // null while it goes on
  }
  type SentBack struct {
      At     time.Time `json:"at"`
      By     string    `json:"by"`     // agent, tests, review, merge
      Reason string    `json:"reason"` // ItemFailedData.Reason, else ""
      File   string    `json:"file"`   // findings, notes or output path, else ""
  }

  // Build returns the story of run runID of unit u from its events. It
  // does no I/O and reads no clock. It fails when the events don't replay.
  func Build(runID string, u *model.Unit, events []eventlog.Event) (*Run, error)
  ```
  `Build` applies each event to one `core.RunState` (`core.NewRun`,
  `core.Apply`) and derives the open stage from the resulting item state:
  running is `writing`; verifying is `tests` until `verify.started`, then
  `review`; queued is `merge_queue`; merging is `merging`; any other state
  has no open stage. `item.failed`, `item.rework` and `verify.failed` end
  the attempt and its stage at that event, and nothing is open until the
  next `item.started`, although `core` keeps the item "running" in between.
  `item.started` with the same attempt continues that attempt.
  `unit.paused` with `now` closes every open stage except `merge_queue`;
  `unit.resumed` opens a stage of the kind it closed. `unit.cancelled`
  closes every open stage.
- **Out of scope:**
  - Costs, questions, proposals and the final check (PR 6).
  - Reading files (PR 7).
  - Changing `internal/core`.
- **Constraints:** Lists are never nil, so they encode as `[]`. The items
  are those of `RunState.Items`, as in `status`. A package-level
  `handled` and an `ignored map[string]string` (event type to reason)
  together cover the event types.
- **Verify:** `go test ./internal/story`: a table test over the PR 3
  fixtures `sent-back`, `bisect`, `paused-now` and `working` with expected
  stages; for every fixture, stages of an item are in order and don't
  overlap; and a test that reads the constants of
  `internal/core/events.go` with `go/parser` fails when one is in neither
  `handled` nor `ignored`, or in both.

## PR 5: Run story agrees with the engine

- **Goal:** Add tests that compare the story of `internal/story` with
  existing, separately tested code, at every prefix of a log. Fix in
  `internal/story` whatever they find.
- **Contract / Interface:** Consumes `story.Build(runID, u, events)
  (*Run, error)`, `core.Replay(runID, u, events) (*RunState, error)`,
  `fixture.Situations` and `fixture.Runs`. Adds no exported name. Three
  tests: (1) for every fixture run and every prefix of its events,
  `Build` succeeds and its unit state, item set, item states and attempt
  numbers equal those of `Replay`; (2) a `pgregory.net/rapid` property
  test that generates legal logs by choosing among events `core.Apply`
  accepts on a copy of the state, and checks the same; (3) in
  `internal/engine/story_test.go`, package `engine_test`, a real engine
  run with `internal/agent/fake`, where the verifier sends one item back
  once, whose story has two attempts for that item and agrees with
  `engine.RunStatusOf`.
- **Out of scope:**
  - New story fields.
  - Changing `internal/core` or `internal/engine` outside the new test
    file.
  - Fuzzing damaged logs.
- **Constraints:** The generator produces runs with up to four items and
  sixty events, including pauses, questions, drops and failures in every
  active state. Test (3) reuses the helpers of the engine's tests and adds
  no sleep.
- **Verify:** `go test ./internal/story ./internal/engine` passes, and
  `go test ./internal/story -rapid.checks=5000` passes once locally.
  Removing the `verify.failed` case from `Build` makes at least one of the
  three fail; restore it.

## PR 6: Run story: costs, questions, additions, result

- **Goal:** Extend `internal/story` with what the pages show beyond
  stages: money, questions, items added during the run, the final check
  and the branch holding the result.
- **Contract / Interface:** Add to `story.Run`:
  ```go
  CostUSD           float64     `json:"cost_usd"`            // every cost.spent
  UnattachedCostUSD float64     `json:"unattached_cost_usd"` // those naming no item
  CostLimitUSD      float64     `json:"cost_limit_usd"`      // 0 means no limit
  Branch            string      `json:"branch"`              // model.Unit.UnitBranch
  Questions         []Question  `json:"questions"`           // in the order asked
  FinalCheck        *FinalCheck `json:"final_check"`         // null before it starts
  ```
  Add to `story.Item`: `CostUSD float64` (`cost_usd`), `DoneBefore bool`
  (`done_before`, from `model.Item.Done`), `ProposedBy []string`
  (`proposed_by`, empty unless proposed) and `AddedAt *time.Time`
  (`added_at`). New types:
  ```go
  type Question struct {
      ID             string     `json:"id"`
      Item           string     `json:"item"`     // "" for the whole unit
      Proposal       string     `json:"proposal"` // "" unless about one
      Text           string     `json:"text"`
      Options        []string   `json:"options"`
      Recommendation string     `json:"recommendation"`
      Tried          string     `json:"tried"`
      AskedAt        time.Time  `json:"asked_at"`
      AnsweredAt     *time.Time `json:"answered_at"` // null while open
      Answer         string     `json:"answer"`
  }
  type FinalCheck struct {
      State string     `json:"state"` // core.FinalCheckRunning, Passed, Failed
      Start time.Time  `json:"start"` // of the latest final check
      End   *time.Time `json:"end"`
      Repo  string     `json:"repo"`  // where it failed
      Log   string     `json:"log"`   // the failure's log
  }
  ```
- **Out of scope:**
  - Reading reports, findings or logs (PR 7).
  - Deciding a condition or what needs the user (PR 8).
  - Showing rejected proposals.
- **Constraints:** `Build` stays pure and keeps its signature. Move event
  types from `ignored` to `handled` as they become used. Lists are never
  nil.
- **Verify:** `go test ./internal/story`: for every fixture, the item
  costs plus the unattached cost equal the sum of its `cost.spent` events
  within half a cent; the `question` fixture has an open question with its
  options; `proposal` has one added item with who proposed it and when;
  `final-check-failed` has state `failed` with its repo and log.

## PR 7: Run story read from a Conflux home

- **Goal:** Add `internal/story/read.go`, which builds the story of one run
  or all runs from a Conflux home, and adds the two pieces of text that are
  in files and not in the log: the first lines of each findings file, and
  each item's notes from its report.
- **Contract / Interface:**
  ```go
  // Read returns the story of run runID of home. When its files can't be
  // read, Error says why, State is "unknown" and lists are empty.
  func Read(home, runID string) *Run
  // ReadAll returns Read of every run in home (engine.ListRuns).
  func ReadAll(home string) ([]*Run, error)
  ```
  Add `Error string` (`error`) to `Run`, `Excerpt string` (`excerpt`) to
  `SentBack`: the first 12 lines of `File`, at most 2,000 bytes, cut at a
  rune boundary; and `Notes []string` (`notes`) to `Item`: one entry per
  top-level bullet of its report's Risks section. In `internal/engine`, add
  `func ItemRisks(runDir string, s *core.RunState) map[string]string`,
  built from the existing `readReports` and the rule of `itemSection`;
  items that report no risk are absent.
- **Out of scope:**
  - Caching (PR 18).
  - Any change to `engine.Report`'s output.
  - Merge records and the verifier's own transcript.
- **Constraints:** Read a findings file only when its path, with symbolic
  links resolved, is inside the run folder; otherwise leave `Excerpt`
  empty. A missing findings file or report is not an error. Reading writes
  nothing.
- **Verify:** `go test ./internal/story ./internal/engine`, with fixture
  runs written to a temporary home by a test helper: a log cut in the
  middle of its last line reads as if that line were absent; a run without
  `unit.json` comes back with `Error` while the others are complete; a
  findings path outside the run folder gives no excerpt; the golden report
  test is unchanged. The maintainer also runs a throwaway test on their two
  real runs and confirms in the PR: $18.32 and $2.78, eight and three items
  merged by the run, `pr06` with three attempts and `pr08` with two, one
  added item, result branch `conflux/manifest`. That test isn't committed.

## PR 8: Dashboard snapshot: units and conditions

- **Goal:** Add package `internal/dashboard` with a pure function from run
  stories to the value the page draws: runs grouped into units, one
  condition per run, counts and one sentence.
- **Contract / Interface:**
  ```go
  package dashboard

  // Facts is what the snapshot needs that the stories don't hold.
  type Facts struct {
      Now           time.Time
      EngineRunning bool
      LastActivity  map[string]time.Time // run ID -> newest sign of life
      QuietAfter    time.Duration
  }
  type Snapshot struct {
      GeneratedAt   time.Time `json:"generated_at"`
      EngineRunning bool      `json:"engine_running"`
      Units         []Unit    `json:"units"`
      Runs          []Run     `json:"runs"` // newest first
  }
  type Unit struct {
      Key       string   `json:"key"`
      Name      string   `json:"name"`
      RunIDs    []string `json:"run_ids"`   // oldest first
      Condition string   `json:"condition"` // of its newest run
      Sentence  string   `json:"sentence"`  // of its newest run
      Cells     []Cell   `json:"cells"`
      Done      int      `json:"done"`
      Total     int      `json:"total"`
      CostUSD   float64  `json:"cost_usd"`  // of all its runs
  }
  type Cell struct {
      Item  string `json:"item"`
      Title string `json:"title"`
      State string `json:"state"` // done, moving, waiting, todo, dropped
  }
  type Run struct {
      *story.Run
      Condition    string     `json:"condition"`
      Sentence     string     `json:"sentence"`
      LastActivity *time.Time `json:"last_activity"`
      Moving       []string   `json:"moving"`  // items with an open stage
      Blocked      []string   `json:"blocked"` // when the condition is blocked
  }

  func Build(runs []*story.Run, f Facts) *Snapshot
  ```
  Conditions, first match wins: `unreadable` (story error), `complete`,
  `cancelled`, `problems` (final check failed), `stopped` (engine down),
  `waiting` (an open question), `blocked` (unit state `stuck`), `paused`,
  `quiet` (something is moving or the final check runs, and the last
  activity is older than `QuietAfter`), `working`. Units are runs with the
  same `unit_key`. A unit's cells are the distinct item IDs of its runs; an
  item is done when any of them merged it or had it done before. Dropped
  items are in neither `Done` nor `Total`. Units are ordered by condition:
  `waiting`, `stopped`, `blocked`, `quiet`, `problems`, `paused`,
  `working`, then `unreadable`, `complete`, `cancelled`; then newest first.
- **Out of scope:**
  - The "Needs you" list, the tab title and alerts (PR 9).
  - Reading files, the socket or the clock (PR 10).
  - Plain-language reasons for a retry (phase 3).
- **Constraints:** Sentences follow the mock's wording, except "stuck".
  Lists are never nil. Two runs of different unit folders are two units,
  even when their names look alike.
- **Verify:** `go test ./internal/dashboard`: one case per condition from
  the PR 3 fixtures, plus question open and paused (`waiting`), engine down
  and question open (`stopped`), complete and engine down (`complete`),
  failed final check with its open question (`problems`), and last activity
  one second inside and outside `QuietAfter`. `two-runs` gives one unit
  with a combined count and cost. No sentence of any fixture contains
  "stuck".

## PR 9: Snapshot: needs you, tab title, alerts

- **Goal:** Extend `internal/dashboard` with the three answers to "does it
  need me?": the rows of the "Needs you" section, the browser tab's title,
  and the alerts a notification is sent for.
- **Contract / Interface:** Add to `Snapshot`:
  ```go
  Needs  []Need  `json:"needs"`
  Title  string  `json:"title"`
  Alerts []Alert `json:"alerts"`
  ```
  ```go
  type Need struct {
      Kind     string `json:"kind"` // question, blocked, quiet
      RunID    string `json:"run_id"`
      Question string `json:"question"` // question ID, else ""
      Text     string `json:"text"`
      Link     string `json:"link"`
  }
  type Alert struct {
      ID    string `json:"id"`
      Title string `json:"title"`
      Body  string `json:"body"`
      Link  string `json:"link"`
  }
  ```
  Links are `#/`, `#/run/<run>` and `#/run/<run>/question/<id>`. Alert IDs
  are `question/<run>/<id>`, `blocked/<run>`, `quiet/<run>`,
  `engine-down`, `complete/<run>` and `final-check-failed/<run>`. An alert
  is present for as long as its cause holds, so the same ID means the same
  thing. `engine-down` is present only when a run is unfinished. `Title`
  names one thing: "Conflux isn't running", else "Answer needed: <unit>",
  else "Blocked: <unit>", else "Quiet: <unit>", else "Conflux"; with
  several of the same kind, "3 need you". A failed final check's question
  is a need like any other.
- **Out of scope:**
  - Sending notifications or remembering which were sent (PR 20).
  - Sending an answer, or a button for it (phase 2).
  - Changing the conditions of PR 8.
- **Constraints:** Needs exclude complete and cancelled runs. While the
  engine is down, open questions stay in `Needs`; blocked and quiet rows
  don't appear. Texts are at most 120 characters, cut at a word.
- **Verify:** `go test ./internal/dashboard`: expected needs, title and
  alert IDs for every fixture, with the engine up and down; building twice
  with `Now` a minute later gives the same alert IDs; no text contains
  "stuck".

## PR 10: Signs of life and the settings

- **Goal:** Add `internal/dashboard/collect.go`, which gathers the facts
  PR 8 needs from a Conflux home, and the two settings behind them in
  `internal/config`. Read `docs/experiments/e4-quiet-run.md`, section
  "Decision", first: it names the files that count and the default
  `quiet_after`.
- **Contract / Interface:**
  ```go
  // Collect reads every run of home and returns the snapshot at now. It
  // never writes, and never starts the engine.
  func Collect(home string, s Settings, now time.Time) (*Snapshot, error)
  // EngineRunning reports whether home's engine answers a ping.
  func EngineRunning(home string) bool
  // LastActivity returns the newest sign of life of the run in runDir.
  func LastActivity(runDir string, r *story.Run) time.Time

  type Settings struct {
      UpdateDelay time.Duration // default 5s
      QuietAfter  time.Duration // default from the experiment
  }
  // SettingsFrom applies the defaults to the config's values.
  func SettingsFrom(c *config.Config) Settings
  ```
  New optional config keys, as Go durations: `dashboard.update_delay` and
  `dashboard.quiet_after`, in `Config.Dashboard struct{ UpdateDelay,
  QuietAfter time.Duration }`. `EngineRunning` uses `rpc.Dial(home,
  false)` and `rpc.CmdPing`, and gives up after one second.
- **Out of scope:**
  - A heartbeat in the engine. When the decision says file times are not
    enough, stop and report that this PR needs an engine PR first.
  - Looking at processes.
  - Any other setting; the port is a flag (PR 12).
- **Constraints:** A delay under 1 second and a negative duration are
  config errors that name the key. Existing config files load unchanged.
  Document both keys in the package comment of `internal/config`. Look at
  file times only for items with an open stage and for a running final
  check.
- **Verify:** `go test ./internal/dashboard ./internal/config`: with file
  times set by `os.Chtimes`, a recent check log makes an otherwise silent
  run `working`, and an old one makes it `quiet`; `EngineRunning` is true
  with an engine serving the home, false without one, false with a socket
  file nobody listens on, and false within two seconds when the listener
  never replies; a checksum of the home is unchanged by `Collect`.

## PR 11: conflux dashboard --json

- **Goal:** Add the `dashboard` command in `internal/cli/dashboard.go`,
  with `--json` only, and document its output. It prints the snapshot once
  and exits, which makes the value the page draws a documented contract
  before there is a page.
- **Contract / Interface:** `conflux dashboard --json` prints
  `dashboard.Collect(config.Home(), dashboard.SettingsFrom(cfg),
  time.Now())` with `printJSON`, and exits 0. Without `--json` it prints
  "conflux dashboard: only --json is available in this version" on stderr
  and exits 2; PR 12 replaces that. A `dashboard` section in
  `docs/cli-json.md` holds a ```` ```json dashboard ```` example in which
  every list has an element and every nullable field has a value, and a
  table of the fields that can be null.
- **Out of scope:**
  - An HTTP server.
  - Changing `status` or its JSON.
  - A text rendering of the snapshot.
- **Constraints:** An unreadable run doesn't change the exit code; it is
  in the output with its error. The existing examples in
  `docs/cli-json.md` are untouched. The command sits in alphabetical order
  in the `commands` table. Extend `shapeDiffs` in `json_test.go` for
  nullable fields only if the `dashboard` check needs it, without
  loosening it for the other commands.
- **Verify:** `go test ./internal/cli`: the output for fixture homes has
  the shape of the example; an empty home gives `[]` for every list; a
  broken config exits 1. `git diff docs/cli-json.md` shows added lines
  only.

## PR 12: The local web server

- **Goal:** Make `conflux dashboard` serve a page on this machine. Add
  `internal/dashboard/server.go` and `internal/dashboard/web/` (embedded
  with `embed`), holding a minimal page that lists each unit's name,
  condition and count. This is the walking skeleton from the log to the
  browser.
- **Contract / Interface:** `conflux dashboard [--json] [--port N]`,
  default port 7420. It prints `Conflux dashboard: http://127.0.0.1:7420/`
  and serves until SIGINT or SIGTERM (`interruptContext`), then exits 0.
  Port 0 takes any free port and prints it.
  ```go
  // Handler serves the dashboard of home.
  func Handler(home string, s Settings) http.Handler
  ```
  Routes: `GET /` the page, `GET /static/...` its files, and
  `GET /api/snapshot` the value `--json` prints. Anything else is 404, and
  any method but GET and HEAD is 405.
- **Out of scope:**
  - The designed pages (PR 14 to 17) and updates (PR 18).
  - Opening a browser.
  - Any route that changes something, tokens and login (phase 2).
  - Listening on another address.
- **Constraints:** Listen on 127.0.0.1 only. Answer 403 when the `Host`
  header's name isn't `127.0.0.1` or `localhost`, which stops another site
  from reading the page through DNS rebinding. Send
  `Content-Security-Policy: default-src 'self'; frame-ancestors 'none'`
  and `X-Content-Type-Options: nosniff` on every answer. The page's
  JavaScript puts run text in the page with `textContent`, never
  `innerHTML`: agents write that text. The default port is fixed so that a
  bookmark and the browser's permission for notifications last.
- **Verify:** `go test ./internal/dashboard ./internal/cli` with
  `net/http/httptest`: each route, a foreign `Host` (403), a POST (405),
  an unknown path (404), a port in use (a clear message and exit 1), and a
  checksum of the fixture home unchanged after every route is fetched. By
  hand: the built binary, run from another folder, serves the page with no
  engine running and starts none.

## PR 13: Fixture homes on disk and the browser check

- **Goal:** Add the tool that writes a fixture home, and `make
  check-dashboard`, which serves each situation and checks the page in a
  headless browser. Later page PRs add their checks to it.
- **Contract / Interface:** `go run ./internal/tools/fixturehome
  -situation <name> -out <new dir> [-engine]` writes a Conflux home from
  `fixture.Runs` with `{{RUN}}` replaced, and refuses a folder that
  exists. With `-engine` it stays up and answers `rpc.CmdPing` on the
  home's socket, standing in for the engine, until interrupted. `make
  check-dashboard` builds the binary and runs `node
  scripts/dashboard-check/check.mjs`, which, for every situation with the
  engine up, and for `working` with it down, loads each page listed in
  `scripts/dashboard-check/pages.mjs` at 1280, 1920 and 3840 pixels wide.
  It fails on a JavaScript error, sideways overflow, a request outside the
  page's own address, or the word "stuck" in the page's text. It ends with
  one line of totals. `BROWSER` names the browser command; the default is
  the first of `chromium`, `google-chrome` and `brave` on the PATH.
- **Out of scope:**
  - Running it in CI or from `go test`.
  - npm packages; drive the browser over its DevTools protocol with Node
    22's own WebSocket, as `issues/dashboard/mock/check.mjs` does.
  - Comparing screenshots (PR 21).
- **Constraints:** Use temporary folders and free ports, and stop every
  process the check started, also when it fails. Homes have a short path,
  because a socket's path is limited to about 100 bytes. Never serve a real
  engine on a fixture home: it would act on the invented runs.
- **Verify:** `make check-dashboard` passes on the page of PR 12. Adding
  `throw new Error("x")` to the page makes it fail and name the page;
  remove it. `go test ./internal/tools/...` checks that every situation
  written to disk is read back by `story.ReadAll` without error, except
  that `none` has no runs.

## PR 14: Page shell and Home

- **Goal:** Replace the skeleton page with the approved design's shell
  and Home, in `internal/dashboard/web/`.
- **Contract / Interface:** `app.js` (an ES module) fetches
  `/api/snapshot`, keeps it, and draws the view the hash names through
  `const views = [{pattern, draw(root, snapshot, params)}]`. `dom.js`
  exports `el(tag, attributes, ...children)`; `words.js` exports the
  formatting of durations, money and conditions; `home.js` exports the Home
  view for `#/`. `style.css` holds both themes and `fonts/` the Alegreya
  Sans files with their licence. Home shows: the "Needs you" rows, one row
  per unfinished unit (condition, one cell per item, count, cost,
  sentence), finished units apart, unreadable runs with their error, and a
  "nothing yet" page for no runs. With the engine down, a banner says
  "Conflux isn't running" with `conflux serve` to copy. Working runs show
  "Last activity 20 s ago", counted on from `last_activity` in the page.
- **Out of scope:**
  - A run's page; its links lead to "This page comes later" until PR 15.
  - Updating without a reload (PR 19).
  - Pause, resume and stop buttons, and the mock's situation switcher.
  - A narrow layout for phones.
- **Constraints:** `issues/dashboard/mock/` is the reference for layout and
  wording; write readable code instead of copying it. No inline styles or
  scripts, which the security policy blocks. The page decides nothing: it
  draws conditions, order and sentences as they come. Every row is a link
  that the keyboard reaches, with a visible focus. Text contrast is at
  least 4.5 to 1 in both themes. A condition is never shown by color alone.
- **Verify:** `make check-dashboard`, extended for Home: the text holds
  each unit's name and count, a "Needs you" row for `question`, `blocked`
  and `quiet`, none for `working`, the banner with the engine down, and the
  empty page for `none`. `make test` passes.

## PR 15: A run's page: items and one item's story

- **Goal:** Add `run.js` and `item.js` to `internal/dashboard/web/`: the
  page of one run at `#/run/<run>`, with the list of items, and one item's
  story beside it at `#/run/<run>/item/<item>`.
- **Contract / Interface:** Consumes `runs[]` of the snapshot. The header
  has the unit's name, condition, sentence, count, cost against its limit,
  elapsed time and last activity. The item list shows each item's title,
  state in plain words, attempts when more than one, cost, and for an item
  that hasn't started the titles of the items it waits for. An item's story
  lists, with times from the run's start: each stage, each time it was sent
  back with `by`, `reason`, `excerpt` and the path of `file`, who proposed
  it, and its notes. `run.js` leaves an empty `<section id="graph">` above
  the list for the next PR.
- **Out of scope:**
  - The pipeline graph (PR 16) and the finished summary (PR 17).
  - Links that open local files; show the path as text to copy.
  - Plain one-sentence reasons for a retry (phase 3).
- **Constraints:** An unknown run ID shows "No such run" with a link to
  Home; an unknown item shows the run without a story. The list and the
  story sit side by side from 1280 pixels. Excerpts keep their line breaks
  and wrap.
- **Verify:** `make check-dashboard`, extended for the run's page of every
  situation: in `sent-back` the item sent back by the review shows two
  attempts and the first line of its findings; a not-started item names
  what it waits for; `#/run/nope` shows "No such run"; `proposal` shows who
  proposed the added item.

## PR 16: The pipeline graph

- **Goal:** Add `graph.js` to `internal/dashboard/web/` and draw it in the
  run page's `<section id="graph">`: each item as a ribbon over time, with
  what is done, what is moving now and what is still to come.
- **Contract / Interface:** `graph.js` exports
  `layout(run, now, width, measure)`, a pure function returning lanes,
  ribbons and labels as numbers, and `draw(root, run, now)`, which renders
  them as SVG. `measure(text)` returns a text's width. Ribbons follow
  `items[].attempts[].stages`; a link joins an item to each item in
  `depends_on`; a sent-back attempt ends in a visible break. Items that
  haven't started come after now, in dependency order, drawn as an outline
  without a time scale. Choosing a ribbon opens that item's story.
- **Out of scope:**
  - Zooming, dragging and replaying a run.
  - Predicting when a run will end.
  - A graph on Home.
- **Constraints:** `issues/dashboard/mock/river.js` is the reference for
  the look; write readable code instead of copying it. Stages differ by
  shape or label as well as color, and the legend names them. The SVG has
  a title and an accessible summary; the item list stays the text version.
  Long titles are shortened, never overlapped.
- **Verify:** `make check-dashboard`, extended: for every situation the
  number of ribbons equals the number of items, no two labels' boxes
  overlap, and nothing leaves the SVG, at the three widths. `node --test
  scripts/dashboard-check/graph.test.mjs`, run by the same make target,
  checks that `layout` keeps stages in time order, never overlaps two lanes
  and handles a run with no started item.

## PR 17: A finished run's summary, a question's page

- **Goal:** Add `summary.js` and `question.js` to
  `internal/dashboard/web/`: what a finished run's page opens with, and the
  page of one question at `#/run/<run>/question/<id>`.
- **Contract / Interface:** Consumes the snapshot's `runs[]`, `units[]`
  and `needs[]`. The summary sits above the graph for the conditions
  `complete`, `problems` and `cancelled`. Complete lists: items merged,
  final check passed, items that needed more than one try, items added,
  the cost with the unit's earlier runs, notes from the builders, and the
  branch that holds the result. Problems says first that the final check
  failed, in which repo, with its log's path, and doesn't call the run
  complete. Cancelled says how many items merged. The question page shows
  Conflux's own text, what was tried, each option, the recommendation, and
  `conflux answer <run> <id> <option>` to copy for each option. An answered
  question shows its answer and when.
- **Out of scope:**
  - Buttons that answer (phase 2).
  - An "In short" summary and the conversation box (phase 3).
  - Git commands for merging the branch.
- **Constraints:** Quote an option for the shell with single quotes when
  it holds anything but letters, digits, `-`, `_` and `.`, also escaping a
  single quote inside it. A question without options shows the command with
  `<answer>`. An unknown question ID shows "No such question" with a link
  to the run.
- **Verify:** `make check-dashboard`, extended: `complete` shows "final
  check passed", the branch and the total; `final-check-failed` doesn't
  contain "complete"; `cancelled` shows the merged count; `question` shows
  every option with its command. `node --test`, run by the same make
  target, covers the quoting with a space, a single quote and `$(x)`.

## PR 18: Server-sent updates

- **Goal:** Add `internal/dashboard/hub.go` and the route
  `GET /api/events`, which sends the page a new snapshot when something
  changed.
- **Contract / Interface:** `/api/events` is a `text/event-stream`. It
  sends `event: snapshot` with the JSON of `/api/snapshot` on one `data:`
  line, at once on connection and then after each change, and a comment
  line every 15 seconds to keep the connection open.
  ```go
  // hub collects a snapshot on each tick while a client is connected and
  // sends it when it differs from the last, GeneratedAt aside.
  type hub struct{ /* unexported */ }
  func newHub(collect func(now time.Time) (*Snapshot, error)) *hub
  func (h *hub) subscribe() (ch <-chan []byte, cancel func())
  func (h *hub) tick(now time.Time)
  ```
  One timer ticks at half of `Settings.UpdateDelay`. It replaces
  `eventlog.Follow` and a folder watcher: quiet and engine down happen
  without any file changing, so a timer is needed anyway, and reading the
  runs folder on each tick also finds new runs. A run's story is read again
  only when the size or modification time of its `events.jsonl` or
  `unit.json` changed.
- **Out of scope:**
  - The page's side (PR 19).
  - Sending only what changed.
  - WebSocket, and `status --follow`, which stays as it is.
- **Constraints:** No collecting while nobody is connected. A slow client
  gets the newest snapshot and never blocks the others. A failed collection
  is logged to stderr once per distinct error and keeps the last snapshot.
  The stream ends when the server stops. The same `Host` check applies.
- **Verify:** `go test -race ./internal/dashboard`, driving `tick` by
  hand: one appended event gives one message; 20 events between two ticks
  give one; no change gives none; a new run folder appears; time passing
  `QuietAfter` with no file change gives a message; stopping the engine
  gives one. With the delay set to one second, a real server sends a change
  within that second. After 50 clients connect and leave, the number of
  goroutines returns to its starting level. Benchmark a tick over 50 runs
  and report the time in the PR.

## PR 19: The page updates itself

- **Goal:** Make `app.js` draw each snapshot from `/api/events` without a
  reload, set the tab's title, and say when the connection is lost.
- **Contract / Interface:** Add `live.js`, exporting `connect({onSnapshot,
  onLost, onBack})` over the browser's `EventSource`. `app.js` redraws the
  current view on each snapshot, sets `document.title` to the snapshot's
  `title`, and shows "Connection lost. Is `conflux dashboard` still
  running?" above the page while the connection is down, with the last data
  still visible and marked as old. When `EventSource` gives up instead of
  retrying, `live.js` opens a new one every 3 seconds.
- **Out of scope:**
  - Notifications (PR 20).
  - Animating changes.
  - Any change in Go.
- **Constraints:** A redraw keeps the scroll position, the keyboard focus,
  the text selection and what the user folded open. Elapsed times count on
  in the page between snapshots, and stop while the connection is lost. The
  title while disconnected is "Conflux: connection lost".
- **Verify:** `make check-dashboard`, extended with a scenario: open
  `working`, append a `question.asked` event to its log, and within 5
  seconds the "Needs you" row and the title appear without a reload; append
  the answer and the title goes back to "Conflux"; stop the server and the
  message appears; start it on the same port and the message goes away and
  the data is current; focus stays on the same row through a redraw.

## PR 20: Browser notifications

- **Goal:** Add `notify.js` to `internal/dashboard/web/`, which shows a
  desktop notification from the browser for each new alert, and the config
  value that turns it on. Read `docs/experiments/e5-notify.md`, section
  "Decision", first; when it says "blocked", stop and report it.
- **Contract / Interface:** Accept `browser` in the config's `notifiers`:
  `notify.ByName` takes it as a known name that adds no engine notifier.
  Add `BrowserNotifications bool` (`browser_notifications`) to `Snapshot`
  and its documented example: true when `notifiers` holds `browser` and
  doesn't hold `desktop`. Without a `notifiers` key the desktop notifier is
  on, as today, so the value is false. When it is true, Home offers one
  button, "Notify me when something needs me", until the user allows or
  refuses. `notify.js` keeps the IDs of the alerts already seen in
  `localStorage`, notifies for a new ID with the ID as the notification's
  `tag`, and forgets an ID once it leaves `alerts`, so a cause that comes
  back notifies again. Clicking a notification focuses the tab and opens
  the alert's `link`.
- **Out of scope:**
  - Service workers, sounds and per-kind settings.
  - New kinds of alert, and changes to the engine's messages.
  - Notifying while the page is closed.
- **Constraints:** With `desktop` configured the page asks for no
  permission and sends nothing; the tab's title still changes. The first
  load ever records the current alerts without notifying, so old completed
  runs are silent. A reload, a reconnect and a second tab don't repeat a
  notification. A lost connection clears nothing.
- **Verify:** `go test ./internal/notify ./internal/dashboard
  ./internal/cli` covers no `notifiers` key, `[desktop]`, `[browser]` and
  both. `make check-dashboard`, with `Notification` replaced by a recorder:
  a question gives one notification, a reload gives none, and with
  `desktop` no permission is asked. By hand in the maintainer's browser:
  question asked, answered, run complete, and a click that opens the
  question.

## PR 21: Side-by-side screenshots and user docs

- **Goal:** Add the last review aid and the docs: `make
  dashboard-screenshots`, a dashboard section in `README.md`, and the
  status of `issues/dashboard/`.
- **Contract / Interface:** `make dashboard-screenshots` writes, to
  `.run/dashboard-screenshots/`, one image per situation and page at 1280,
  1920 and 3840 pixels wide, the mock's matching view at the same widths,
  and an `index.html` showing the pairs side by side, with the situations
  the mock lacks listed as such. The README section covers: the command and
  `--port`; the settings `dashboard.update_delay`, `dashboard.quiet_after`
  and `notifiers: [browser]`; what "Blocked" and "Quiet" mean; that the
  page is read-only and local; and that answering still uses `conflux
  answer`.
- **Out of scope:**
  - Changes to the pages; each difference the review finds is a separate
    PR.
  - Committing screenshots.
  - Comparing images automatically.
  - Phases 2 and 3.
- **Constraints:** The screenshots come from fixtures only. Mark d01 to
  d05 done in `issues/dashboard/items/` only after the maintainer's test
  below.
- **Verify:** `make test`, `make vet`, `make test-linux` and `make
  check-dashboard` pass, and `git diff <base> -- go.mod` is empty for the
  whole phase. `grep -rn "/home/\|/Users/" internal/fixture
  internal/dashboard/web` finds nothing. The maintainer compares the pairs,
  then answers the brief's six questions from the page alone, once on a
  fixture home and once on a real run, and writes down where they
  hesitated.
