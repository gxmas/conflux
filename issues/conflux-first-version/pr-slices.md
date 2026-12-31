# PR slices: Conflux first version

Status: final (generated 2026-12-30 with `/pr-slices` from
[approach.md](approach.md))

See also: [brief.md](brief.md), [verification.md](verification.md),
[approach.md](approach.md).

**The GitHub issues are now the record.** Parent issue
[gxmas/conflux#1](https://github.com/gxmas/conflux/issues/1) has one
sub-issue per PR (PR N is issue #N+1), linked by "blocked by" links that
form the dependency graph. Edit the issues, not this file. This file is the
generated original; `github/generate.py` turns it into the issue drafts and
`github/create.sh` created them (issue numbers in `github/state.json`).

Each PR below is a self-contained prompt to paste into a fresh coding-agent
session, in dependency order. The "Shared context" paragraph applies to
every PR; paste it together with the PR prompt.

**Inferred, not settled in the design** (correct before starting): that
`conflux-run` talks to the engine socket, unlike
`conflux-agent` (the future sandbox must allow that socket); and the new
profile fields `test_paths` and `failed_tests_regex` (PR 32).

## Dependency map

```text
PR 1  Repo bootstrap                                    (none)
PR 2  Experiment E1: Claude Code headless contract       (1)        parallel with 3, 4, 8, 14, 15
PR 3  Experiment E2: git mechanics                       (1)        parallel with 2
PR 4  Unit model and folder file parser                  (1)
PR 5  Graph check                                        (4)
PR 6  Engine config, Source interface, folder source     (4, 5)
PR 7  Pantry 0.8 unit folder as test data (E3)           (6)
PR 8  Event log                                          (1)        parallel with 4
PR 9  Core state and reducer                             (4, 8)
PR 10 Scheduler decisions, A-to-E reference, properties  (9)
PR 11 Snapshot and replay                                (9)        parallel with 10
PR 12 Git layer: branches, worktrees, refs               (3)
PR 13 Git layer: test merges and merge commits           (12)
PR 14 Repo profile parsing and test scoping              (1)        parallel with 4-13
PR 15 conflux-agent command                              (1)        parallel with 4-14
PR 16 Agent adapter interface and fake agent             (15)
PR 17 Engine process, socket, CLI auto-start, status     (8, 11)
PR 18 Engine runs items (walking skeleton, part 1)       (6, 10, 12, 14, 16, 17)
PR 19 Merge loop, batches of one (walking skeleton, 2)   (13, 18)
PR 20 conflux-run and heavy-step slots                   (18)       parallel with 19
PR 21 Check runner and the verifying state               (14, 19, 20)
PR 22 Owned-file stripping and handlers                  (21)
PR 23 Crash recovery and fault injection                 (19)       parallel with 20-22, 24
PR 24 Controls: pause, pause now, resume, cancel         (19)       parallel with 23
PR 25 Claude Code adapter                                (2, 16)    parallel with 17-24
PR 26 Prompt builder (item handoff)                      (9, 15)    parallel with 17-25
PR 27 Wire Claude adapter, prompts, policy, environment  (18, 25, 26)
PR 28 Verifier agent                                     (21, 27)
PR 29 Integrator agent for text conflicts                (22, 27)
PR 30 Overlap review                                     (29)
PR 31 Batching with bisection                            (21)       parallel with 28-30
PR 32 Rerun rule                                         (31)
PR 33 End-of-run owned-file review and final check       (29)
PR 34 Several repos: snapshots, consumes, cross-repo check (33)
PR 35 Questions, conflux answer, desktop notifier        (18, 16)   parallel with 19-34
PR 36 Budgets: attempts, time, cost                      (21, 35)
PR 37 Proposed items                                     (35)
PR 38 Unit report                                        (33, 37)
PR 39 watch, status --follow, edit warning               (6, 17)    parallel with 18-38
PR 40 conflux profile init                               (14)       parallel with 15-39
PR 41 Skill and conflux skill install                    (35)
PR 42 Linux container test target                        (1)        parallel with everything after 1
PR 43 Pantry 0.8 replay runbook and script               (all)
```

## Shared context (paste with every PR)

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

## PR 1: Repo bootstrap

- **Goal:** Add the Go project skeleton to the existing repository ~/Perso/github/gxmas/conflux: go.mod for github.com/gxmas/conflux (Go 1.27), cmd/conflux/main.go printing `conflux <version>` for `conflux version`, a Makefile with `build`, `test`, `vet` targets, a README stating what Conflux is and that it is pre-release and links to docs/design/ and issues/, an MIT LICENSE, and .gitignore.
- **Contract / Interface:** `conflux version` prints one line and exits 0. Version string set through `-ldflags "-X main.version=..."`, default "dev".
- **Out of scope:** any engine, CLI framework, or subcommand other than `version`; CI configuration; release tooling.
- **Constraints:** docs/design/, issues/ and HANDOFF.md stay unchanged.
- **Verify:** `make build && ./bin/conflux version` prints `conflux dev`; `make test vet` passes.

## PR 2: Experiment E1: Claude Code headless contract

- **Goal:** Add scripts/experiments/e1-claude-headless.sh and docs/experiments/e1-claude-headless.md. The script creates a temporary git repo and runs Claude Code 2.1.x headless to answer: (a) is `--session-id <uuid>` honored in the stream-json init event; (b) does a deny rule for `Bash(git push:*)` in a `--settings` JSON file refuse the command in `claude -p` mode without hanging; (c) does `claude -p --resume <uuid>` with a new prompt work after a normal exit and after SIGINT; (d) does the final `result` event carry `total_cost_usd`; (e) what `--max-budget-usd 0.01` does when exceeded. The doc records the exact commands, observed output excerpts, the Claude Code version, the date, and for each finding the design consequence listed in issues/conflux-first-version/approach.md ("Experiments first", E1).
- **Contract / Interface:** none in Go. The doc ends with a "Findings" table: question, observed answer, consequence for the adapter (PR 25).
- **Out of scope:** Go code; changing the design doc; testing other agents.
- **Constraints:** the script never pushes anywhere (the temporary repo has no remote); it prints a warning that it spends a small amount on the Claude API.
- **Verify:** the doc's Findings table has an observed answer for all five questions, each with a pasted output excerpt.

## PR 3: Experiment E2: git mechanics

- **Goal:** Add scripts/experiments/e2-git.sh and docs/experiments/e2-git.md. The script builds temporary repos to answer: (a) output format and exit code of `git merge-tree --write-tree A B` for a clean merge and for a conflict (with `--name-only` and without); (b) whether `git commit-tree` runs pre-commit and commit-msg hooks; (c) whether `git merge --no-ff -m msg` in a linked worktree runs those hooks; (d) `git update-ref refs/heads/x NEW OLD` behavior and exit code when OLD is stale; (e) `git worktree add --detach` on a commit and `git worktree list --porcelain` format; (f) `cp -c` (macOS) / `cp --reflink=auto` (Linux) of a directory between worktrees.
- **Contract / Interface:** the doc ends with a "Findings" table: question, observed answer, consequence for the git layer (PRs 12 and 13). The consequence for (b) and (c) states which command makes merge commits.
- **Out of scope:** Go code; libgit2 or go-git evaluation.
- **Constraints:** git >= 2.38 required; the script checks and exits with a message otherwise.
- **Verify:** running the script prints each answer; the doc's table is filled with observed output.

## PR 4: Unit model and folder file parser

- **Goal:** Add internal/model (types) and internal/source/folder/parse.go (parsing only). A unit folder holds UNIT.md (YAML front matter plus a Markdown body that is the unit's goal) and items/<id>.md (YAML front matter plus a Markdown body that is the spec). Format: docs/design/AUTOMATE-WORK-LOCAL-DESIGN.md section "2. Work unit format", plus a `title:` field in item front matter.
- **Contract / Interface:**
  - `package model`
  - `type RepoRef struct { Name, Path, Remote, Base string }`
  - `type Budgets struct { Attempts int; AttemptTime time.Duration; CostUSD float64 }`
  - `type Settings struct { OutsideActions, AutoAddProposed bool; MaxAgents, Priority int; Verifier, Batching *bool; FinalCheck string; Budgets Budgets }`
  - `type Item struct { ID, Repo, Title, Spec, SpecHash string; DependsOn, Touches, Checks, SerialWith []string; Done bool }`
  - `type Unit struct { Key, Name, Status, Goal, UnitBranch string; Repos map[string]RepoRef; Settings Settings; Items map[string]*Item }`
  - `package folder`; `func ParseUnit(dir string) (*model.Unit, error)`: Key = absolute dir; Name = dir base name; UnitBranch defaults to "conflux/<Name>"; Item.ID = file name without .md; SpecHash = sha256 of the item file bytes.
- **Out of scope:** graph validation (PR 5); clone resolution and the Source interface (PR 6); watching files.
- **Constraints:** ParseUnit never writes to dir. Unknown front matter keys are an error naming the file and key.
- **Verify:** table tests in internal/source/folder with fixture folders under testdata/: a valid two-repo unit, a missing UNIT.md, malformed YAML, an unknown key, defaults applied.

## PR 5: Graph check

- **Goal:** Add internal/graph with a single validation entry point that returns every problem in a unit at once, per docs/design/AUTOMATE-WORK-LOCAL-DESIGN.md section 2 ("The graph is checked when the unit is marked ready").
- **Contract / Interface:**
  - `type Problem struct { Item, Field, Message string }`
  - `func Check(u *model.Unit) []Problem`. Checks: dependency cycles (message lists the cycle); depends_on or serial_with naming an unknown item; item.Repo not in u.Repos; spec without a "## Acceptance" heading (skipped when Done); duplicate IDs; a RepoRef with neither Path nor Remote; Status not "draft" or "ready".
  - `func LongestChain(u *model.Unit) map[string]int`: number of items on the longest path of dependents below each item, used by the scheduler.
- **Out of scope:** checking that paths exist or profiles exist (PR 6 and PR 18); any I/O.
- **Constraints:** pure functions; deterministic ordering of problems (by item ID, then field).
- **Verify:** table tests covering each problem type, a unit with three problems returning all three, and LongestChain on the A-to-E graph from docs/design/AUTOMATE-WORK-LOCAL.md (A:2, B:2, C:1, D:1, E:0).

## PR 6: Engine config, Source interface, folder source

- **Goal:** Add internal/config (engine config at $XDG_CONFIG_HOME/conflux/config.yaml, default ~/.config/conflux/config.yaml; CONFLUX_HOME env for state root, default $XDG_STATE_HOME/conflux or ~/.local/state/conflux) and internal/source (interface) with internal/source/folder implementing it using PR 4's parser and PR 5's check, resolving each RepoRef.Remote to a local clone through the config.
- **Contract / Interface:**
  - `package config`; `type Config struct { Clones map[string]string; Slots struct{ Agents, Heavy int }; Worktrees map[string]string; Models struct{ Item, Integrator, Verifier string }; Agent string; Notifiers []string }`; `func Load() (*Config, error)`; `func Home() string`
  - `package source`; `type Source interface { Kind() string; Load(ctx context.Context, key string) (*model.Unit, []graph.Problem, error); SpecHashes(ctx context.Context, key string) (map[string]string, error) }`. Load resolves repos to local dirs in RepoRef.Path; SpecHashes maps item ID to hash, for edit detection.
  - `folder.New(cfg *config.Config) source.Source`
- **Out of scope:** GitHub; watching with fsnotify (PR 39); profile loading.
- **Constraints:** no type from internal/source/folder appears in the source package API. Remotes are matched as host/owner/repo strings with no host hard-coded; github.com must not appear in non-test code. An unresolved remote is a graph.Problem, not a panic.
- **Verify:** tests with a temp config mapping a remote to a temp dir; a unit with an unmapped remote returns a Problem naming it; `grep -rn "github.com" --include=*.go . | grep -v _test.go` finds only import paths.

## PR 7: Pantry 0.8 unit folder as test data (E3)

- **Goal:** Add testdata/units/pantry-0.8/ (UNIT.md and one items/<n>.md per issue) transcribing the 14 Pantry 0.8 issues of gxmas/pantry with their dependencies from the table in docs/design/TRIAL-LOG.md "The work unit", #6 depending on #11. Read issue bodies with `gh issue view <n> --repo gxmas/pantry`. Repo `pantry` with remote `github.com/gxmas/pantry`, base `main`, unit_branch `release-0.8`. Add docs/experiments/e3-pantry-unit.md listing any issue that did not fit the item format and why.
- **Contract / Interface:** a test in internal/source/folder loads the folder with a config mapping the remote to a temp dir and expects zero graph problems and 14 items.
- **Out of scope:** changing the item format; running the unit.
- **Constraints:** specs keep the issues' acceptance criteria under "## Acceptance"; no other rewording beyond formatting.
- **Verify:** `go test ./internal/source/folder -run Pantry` passes; the E3 doc exists.

## PR 8: Event log

- **Goal:** Add internal/eventlog: an append-only JSON Lines file per run, per docs/design/AUTOMATE-WORK-LOCAL-DESIGN.md section "3. Saved state and the event log".
- **Contract / Interface:**
  - `type Event struct { Seq int64 'json:"seq"'; T time.Time 'json:"t"'; V int 'json:"v"'; Type string 'json:"type"'; Repo string 'json:"repo,omitempty"'; Item string 'json:"item,omitempty"'; Data json.RawMessage 'json:"data,omitempty"' }`
  - `const FormatVersion = 1`
  - `func Open(path string) (*Log, error)`: creates if missing; loads last Seq; refuses a file whose V major is newer.
  - `func (l *Log) Append(typ, repo, item string, data any) (Event, error)`: writes one line, fsyncs before returning.
  - `func ReadAll(path string) ([]Event, error)`: drops a torn final line; errors on a torn line elsewhere.
  - `func Follow(ctx context.Context, path string, fromSeq int64) (<-chan Event, error)`: tails the file.
- **Out of scope:** event type definitions (PR 9); snapshots (PR 11).
- **Constraints:** single writer per file (the engine); readers never lock.
- **Verify:** tests for append and read-back, Seq continuity after reopen, a torn last line dropped, a newer V refused, Follow receiving appended events.

## PR 9: Core state and reducer

- **Goal:** Add internal/core with the event type constants, the run state, and a pure reducer, per docs/design/AUTOMATE-WORK-LOCAL-DESIGN.md section "4. The scheduler" (item states, transitions, unit states). No I/O.
- **Contract / Interface:**
  - `type ItemState string`: "blocked","ready","running","verifying","queued","merging","merged","done","waiting","dropped"
  - `type UnitState string`: "in_progress","waiting","stuck","final_check","complete","paused","cancelled"
  - Event types (constants): run.started{unit, spec_hashes, profile_hashes, base_commits}, item.started{attempt, worktree, branch, base_commit, snapshots}, item.finished{commit}, item.failed{reason, output}, item.asked{question_id}, verify.started, verify.passed, verify.failed{findings}, item.queued, batch.started{repo, items}, merge.candidate{repo, commit, items}, item.merged{commit}, item.rework{notes}, question.asked{id, item, text, options, recommendation, tried}, question.answered{id, answer, channel}, item.dropped, unit.paused{now}, unit.resumed, unit.cancelled, final_check.started, final_check.passed, final_check.failed{output}, unit.complete
  - `type ItemStatus struct { State, ReturnTo ItemState; Attempt, Interrupted int; Branch, Worktree, BaseCommit, Commit, QuestionID string }`
  - `type RunState struct { RunID string; Unit *model.Unit; Items map[string]*ItemStatus; Queue map[string][]string; Questions map[string]*Question; Paused, PausedNow, Cancelled bool; Merging map[string][]string }`
  - `func NewRun(runID string, u *model.Unit) *RunState`: items with Done start "done", others "blocked", then readiness applied.
  - `func Apply(s *RunState, e eventlog.Event) error`: mutates; returns error on an impossible transition.
  - `func (s *RunState) Unit() UnitState`
- **Out of scope:** choosing what to start (PR 10); persistence (PR 11).
- **Constraints:** Apply is deterministic and does no I/O; blocked-to-ready is recomputed inside Apply after merged, done or dropped events.
- **Verify:** table tests for every transition in section 4, each unit state including "stuck", and an error on an impossible transition (for example item.merged on a running item).

## PR 10: Scheduler decisions, A-to-E reference, property tests

- **Goal:** Add internal/core/decide.go: a pure function that returns the commands to issue next across all active runs, per section 4 of the design ("choosing among ready items", "slots", serial_with, priority, first come first served). Add the A-to-E reference test and property tests with pgregory.net/rapid.
- **Contract / Interface:**
  - `type Limits struct { Agents, Heavy int }`; `type Usage struct { Agents, Heavy int }`
  - `type Command interface{ isCommand() }`
  - `type StartItem struct { RunID, Item string; Attempt int }`
  - `type StartMerge struct { RunID, Repo string; Items []string }`: batch = whole queue for that repo, or the first item when batching is off.
  - `type StartFinalCheck struct { RunID string }`; `type CompleteRun struct { RunID string }`
  - `func Decide(runs []*RunState, lim Limits, use Usage) []Command`
  - Order: run Priority (higher first), then run start order; within a run, graph.LongestChain descending, then item ID. No StartItem for paused runs. An item is held while any item in its SerialWith is running, verifying, queued or merging. One StartMerge per repo at a time. A unit's MaxAgents caps its running items.
- **Out of scope:** heavy-slot accounting for checks (PR 20); executing commands.
- **Constraints:** pure; deterministic.
- **Verify:** the A-to-E test drives Decide and Apply with simulated events for finish order B, A, D, C, E and asserts each item starts after exactly the merges in the placement 2 table of docs/design/AUTOMATE-WORK-LOCAL.md (D after B; C after B and A; E after B, A, D, C). Property tests over random acyclic graphs and finish orders assert: no item starts before its dependencies are merged or done; running items never exceed Limits.Agents or MaxAgents; every simulation ends in complete, waiting or stuck.

## PR 11: Snapshot and replay

- **Goal:** Add internal/core/replay.go and snapshot.go: rebuild a RunState from an event log, and save/load snapshot.json as a cache, per section 3 of the design.
- **Contract / Interface:**
  - `func Replay(runID string, u *model.Unit, events []eventlog.Event) (*RunState, error)`
  - `func SaveSnapshot(path string, s *RunState, lastSeq int64) error`: atomic write (temp file plus rename).
  - `func LoadSnapshot(path string) (*RunState, int64, error)`
  - `func Restore(runDir string, u *model.Unit) (*RunState, error)`: snapshot plus events after its Seq; falls back to full replay if the snapshot is missing or unreadable.
- **Out of scope:** reconciling with git (PR 23); the engine.
- **Constraints:** Restore with or without the snapshot yields identical state.
- **Verify:** tests that replay a recorded event sequence, compare against live Apply, delete the snapshot and get the same state, corrupt the snapshot and get the same state.

## PR 12: Git layer: branches, worktrees, refs

- **Goal:** Add internal/gitx wrapping the git command (os/exec), using the findings in docs/experiments/e2-git.md, for branch, ref and worktree operations.
- **Contract / Interface:**
  - `type Repo struct { Dir string }`; `var ErrRefMoved = errors.New("ref moved")`
  - `func CheckVersion() error` (git >= 2.38)
  - `func (r Repo) RevParse(ref string) (string, error)`
  - `func (r Repo) CreateBranch(name, from string) error` (fails if it exists)
  - `func (r Repo) BranchExists(name string) (bool, error)`
  - `func (r Repo) AddWorktree(path, branch, from string) error` (creates branch at from)
  - `func (r Repo) AddDetachedWorktree(path, commit string) error`
  - `func (r Repo) RemoveWorktree(path string) error`
  - `type Worktree struct { Path, Head, Branch string; Detached bool }`; `func (r Repo) Worktrees() ([]Worktree, error)`
  - `func (r Repo) UpdateRefCAS(ref, newSHA, oldSHA string) error` (ErrRefMoved when oldSHA is stale)
  - `func (r Repo) ChangedFiles(from, to string) ([]string, error)`
  - `func (r Repo) StatusClean(worktree string) (bool, error)` (no tracked changes)
- **Out of scope:** merging (PR 13); pushing or any remote operation.
- **Constraints:** no command touches a remote; every call sets GIT_TERMINAL_PROMPT=0.
- **Verify:** tests on temporary repos for each function, including ErrRefMoved and a detached worktree appearing in Worktrees().

## PR 13: Git layer: test merges and merge commits

- **Goal:** Extend internal/gitx with a test merge using `git merge-tree --write-tree` and merge commits made in a worktree with `git merge --no-ff` so hooks run (per docs/experiments/e2-git.md), plus aborting and reading conflicts.
- **Contract / Interface:**
  - `type MergeTreeResult struct { Clean bool; Tree string; Conflicts []string }`; `func (r Repo) MergeTree(base, other string) (MergeTreeResult, error)`
  - `type MergeResult struct { Commit string; Conflicts []string }`; `func MergeNoFF(worktree, branch, message string) (MergeResult, error)` (leaves the merge in progress when Conflicts is non-empty)
  - `func CommitMerge(worktree, message string) (string, error)` (after conflicts are resolved and staged)
  - `func AbortMerge(worktree string) error`; `func ResetHard(worktree, commit string) error`
- **Out of scope:** deciding what to merge; conflict resolution.
- **Constraints:** never pass --no-verify; never use commit-tree to create commits.
- **Verify:** tests on temporary repos: clean merge produces a two-parent commit with the given message; a conflict returns the file list and leaves MERGE_HEAD; a pre-commit hook writing a marker file runs on MergeNoFF and CommitMerge.

## PR 14: Repo profile parsing and test scoping

- **Goal:** Add internal/profile: load .conflux.yaml from a repo's base branch (via `git show <base>:.conflux.yaml`), merge the override at ~/.config/conflux/repos/<name>.yaml field by field, validate it, and compute scoped test targets, per docs/design/AUTOMATE-WORK-LOCAL-DESIGN.md section "8. Repo profile".
- **Contract / Interface:**
  - `type OwnedFile struct { Path, Handler, Heading, Command string }` (Handler: changelog | union | regenerate | command)
  - `type Scope struct { Paths, Targets []string }`
  - `type Profile struct { Version int; Build string; Test struct{ Full, Scoped string; Scope []Scope }; MergeTest string; OwnedFiles []OwnedFile; Caches []string; Warm struct{ Copy []string; Setup string }; Network []string; Consumes map[string]string; Conventions, Hash string }`
  - `var ErrNoProfile = errors.New("no repo profile")`
  - `func Load(repoDir, baseRef, repoName, overrideDir string) (*Profile, error)`
  - `func (p *Profile) ScopedTargets(changed []string) (targets []string, full bool)`: full when any changed file matches no Scope entry; owned files ignored.
  - `func (p *Profile) IsOwned(path string) bool`
- **Out of scope:** running commands (PR 21); handlers (PR 22); `profile init` (PR 40).
- **Constraints:** globs with doublestar; ErrNoProfile when neither file exists.
- **Verify:** tests: repo profile only; override only; both with field-wise override; ErrNoProfile; ScopedTargets for mapped files, an unmapped file (full), and owned files ignored.

## PR 15: conflux-agent command

- **Goal:** Add internal/agentcli implementing the `conflux-agent` command that agents call to report results, dispatched from cmd/conflux/main.go when os.Args[0] has base name `conflux-agent`, per docs/design/AUTOMATE-WORK-LOCAL-DESIGN.md sections 6 ("results through conflux-agent") and 7 ("what an item agent returns"). It writes only into the directory in $CONFLUX_OUT.
- **Contract / Interface:**
  - `conflux-agent done --report <file> [--no-change --reason <text>]`
  - `conflux-agent ask --question <text> --option <text>... --recommend <n> --tried <text>`
  - `conflux-agent propose --title <text> --spec <file> [--depends-on <id>...] [--repo <name>]`
  - `conflux-agent resolve --file <path> --kind mechanical|compatible|intent --note <text>`
  - `conflux-agent verdict pass|fail --findings <file>`
  - Output files in $CONFLUX_OUT: outcome.json {"kind":"done|ask|verdict|rework", ...}, report.md, proposals/<n>.md (front matter title, repo, depends_on; body spec), resolutions.jsonl.
  - Report sections required: Built, Decisions, Deviations, Left out, Overlap, Risks, For review, Owned files, Tests. Every "Left out" bullet must reference a proposal title or the word "question". Reports over 150 lines print a warning and are accepted.
  - done refuses when `git status --porcelain` in $CONFLUX_WORKTREE shows tracked changes, or when there are zero commits since $CONFLUX_BASE, unless --no-change.
  - ask prints "Question recorded. End your session now." and exits 0.
- **Out of scope:** talking to the engine socket; the engine reading these files (PR 18).
- **Constraints:** every refusal exits 2 with a message saying exactly what to fix.
- **Verify:** unit tests for each subcommand, each refusal, the warning, and argv[0] dispatch through a symlink in a temp dir.

## PR 16: Agent adapter interface and fake agent

- **Goal:** Add internal/agent (the adapter interface) and internal/agent/fake (a deterministic test adapter that runs a script of actions in the worktree), per docs/design/AUTOMATE-WORK-LOCAL-DESIGN.md section "6. The agent adapter".
- **Contract / Interface:**
  - `type Role string` ("item","integrator","verifier")
  - `type Policy struct { WriteDirs, ReadDirs, DenyCommands, AllowHosts []string }`
  - `type Task struct { Role Role; RunID, ItemID, Worktree, PromptFile, SystemFile, OutDir, TranscriptPath, PathPrepend, Model, ResumeToken, ResumeMessage string; ReadOnlyDirs, Env []string; Policy Policy; TimeLimit time.Duration; CostLimitUSD float64 }`
  - `type Capabilities struct { Resume, CostReport, NativeSandbox bool; Hosts, CredentialEnv []string }`
  - `type Event struct { Kind, Text string; CostUSD float64; Raw json.RawMessage }`
  - `type Exit struct { Code int; CostUSD float64; Interrupted bool }`
  - `type StopMode int` (StopGraceful, StopNow)
  - `type Adapter interface { Name() string; Capabilities() Capabilities; Start(ctx context.Context, t Task) (Session, error) }`
  - `type Session interface { Events() <-chan Event; Wait() (Exit, error); Stop(m StopMode); ResumeToken() string }`
  - `package fake`: `type Action struct { Write map[string]string; Commit string; Agent []string; Sleep time.Duration; Exit int }`; `func New(scripts map[string][]Action) agent.Adapter` (key "<item>/<attempt>" or "<role>/<item>"; Agent runs `conflux-agent` args with the Task's env).
- **Out of scope:** the Claude Code adapter (PR 25); the engine.
- **Constraints:** the fake adapter lives in internal/agent/fake and is never registered in the shipped binary.
- **Verify:** tests running a fake session that writes a file, commits, calls `conflux-agent done`, and ends with outcome.json present.

## PR 17: Engine process, socket, CLI auto-start, status

- **Goal:** Add internal/rpc (JSON lines over a Unix socket at $CONFLUX_HOME/engine.sock), internal/engine/server.go (`conflux serve`: takes an flock on $CONFLUX_HOME/engine.lock, serves requests, restores runs from $CONFLUX_HOME/runs/*/ with core.Restore), and internal/cli with `conflux serve` and `conflux status [--json] [<run>]`. Other CLI commands start the engine in the background when the socket is absent. `status` reads event logs directly and works without the engine.
- **Contract / Interface:**
  - `type Request struct { Cmd string 'json:"cmd"'; Args json.RawMessage 'json:"args"' }`
  - `type Response struct { OK bool 'json:"ok"'; Error string 'json:"error,omitempty"'; Data json.RawMessage 'json:"data,omitempty"' }`
  - Commands now: "ping". Reserved for later PRs: "start","answer","pause","resume","cancel","clean","export-proposed".
  - `func Dial(home string, autostart bool) (*Client, error)`
  - status --json: {"runs":[{"run_id","unit","state","items":[{"id","repo","state","attempt","worktree"}],"questions":[...]}]}
- **Out of scope:** starting units (PR 18); service install; scanning.
- **Constraints:** a second `conflux serve` exits with "engine already running (pid N)"; `status` never needs the socket.
- **Verify:** test starting serve in a temp CONFLUX_HOME, ping over the socket, second serve refused, status on a run dir with a hand-written events.jsonl prints the expected JSON with the engine stopped.

## PR 18: Engine runs items (walking skeleton, part 1)

- **Goal:** Add `conflux start <unit-folder>` and the engine run loop up to queued: load the unit through the folder source, refuse on graph problems or a missing repo profile (one message listing all), create unit branches with gitx, write run.started, then loop on core.Decide: for each StartItem create the worktree at $CONFLUX_HOME/worktrees/<run>/<repo>/<item> on branch conflux/<unit>/<item> from the unit branch tip, prepare OutDir runs/<run>/items/<item>/attempt-<n>/, put a bin dir with `conflux-agent` and `conflux-run` symlinks on PathPrepend, set CONFLUX_OUT, CONFLUX_WORKTREE, CONFLUX_BASE, start the configured adapter, and on exit read outcome.json: done gives item.finished then item.queued (no checks yet); no outcome gives item.failed. Adapter selection from config.Agent; tests inject the fake adapter.
- **Contract / Interface:** rpc "start" Args {"folder": string} -> Data {"run_id": string}. Run ID format "<unit-name>-<YYYYMMDD>-<4 hex>". `func (e *Engine) RegisterAdapter(name string, a agent.Adapter)`.
- **Out of scope:** merging (PR 19); checks and verifier (PRs 21, 28); questions (PR 35); prompts (PR 26).
- **Constraints:** the engine never writes inside the unit folder; agent slots come from config.Slots.Agents (default max(2, NumCPU/2)).
- **Verify:** end-to-end test with the fake adapter on a fixture repo and a two-item unit: both items reach "queued", branches and worktrees exist, events.jsonl has the expected sequence; a unit with a missing profile is refused with the repo named.

## PR 19: Merge loop, batches of one (walking skeleton, part 2)

- **Goal:** Add internal/engine/integrator.go handling StartMerge with batches of one and no checks: in $CONFLUX_HOME/worktrees/<run>/<repo>/_integrator (created at run start on the unit branch, detached), test with MergeTree, merge with MergeNoFF using message "Merge <item-id>: <title>", write merge.candidate, move the unit branch with UpdateRefCAS, write item.merged, remove the item's worktree. ErrRefMoved: log it, reset the integrator worktree to the new tip, retry. A conflict: write item.failed with reason "conflict" for now. When every item is merged or done, write unit.complete and a minimal runs/<run>/report.md listing merged items.
- **Contract / Interface:** uses gitx and core only; no new public API.
- **Out of scope:** checks, batching, conflict agent, owned files, final check.
- **Constraints:** worktrees of items that failed are kept.
- **Verify:** end-to-end test with the fake adapter: the A-to-E unit completes; `git log --first-parent <unit-branch>` shows five "Merge" commits; a commit added to the unit branch mid-run triggers one retry and still completes.

## PR 20: conflux-run and heavy-step slots

- **Goal:** Add heavy-step slots in the engine (default max(1, NumCPU/6), config.Slots.Heavy) and the `conflux-run -- <command>` command (argv[0] dispatch) that asks the engine for a slot over the socket, runs the command, streams its output, and releases the slot. Priority when slots are scarce: merge tests, then engine checks, then agent runs; within a class, run priority then request order.
- **Contract / Interface:** rpc "slot.acquire" Args {"class":"merge|check|agent","run_id","item"} -> Data {"token"} (blocks until granted); rpc "slot.release" Args {"token"}; `func (e *Engine) AcquireHeavy(ctx, class, runID, item string) (release func(), err error)`.
- **Out of scope:** running profile commands (PR 21); sandbox socket access.
- **Constraints:** a crashed conflux-run releases its slot when its socket connection closes.
- **Verify:** tests: with Heavy=1, two conflux-run calls run one after the other; a merge-class request queued behind an agent-class request is granted first; killing a conflux-run frees the slot.

## PR 21: Check runner and the verifying state

- **Goal:** Add internal/engine/checks.go: after item.finished, move the item to verifying, run the item's `checks` and the profile's scoped tests (profile.ScopedTargets over gitx.ChangedFiles from the item's base) in its worktree under a check-class heavy slot, save full output to runs/<run>/items/<item>/attempt-<n>/checks/<k>.log, then item.queued on pass or item.failed with the log path on failure (a new attempt starts with a fresh agent while attempts remain, default 3). In the integrator, run each merged item's checks and the profile's merge test (full by default) in the _integrator worktree under a merge-class slot before UpdateRefCAS; on failure reset the candidate and send the item back with the log. Also run the profile's `build` before tests.
- **Contract / Interface:** events check.started{kind, command}, check.passed{kind, log}, check.failed{kind, log}.
- **Out of scope:** verifier agent (PR 28); rerun rule (PR 32); batching (PR 31).
- **Constraints:** output is always saved in full; commands run through `sh -c` with the worktree as working directory.
- **Verify:** end-to-end tests with the fake adapter: a failing scoped test sends the item back with the log path in the next attempt's events; a failing merge test sends the item back and leaves the unit branch unmoved; logs exist on disk.

## PR 22: Owned-file stripping and handlers

- **Goal:** Add internal/engine/owned.go: before merging, drop the item's changes to profile-owned files (restore them from the candidate in the integrator worktree after the merge and log owned.stripped), then apply each owned file's handler using the item report's "Owned files" section: `changelog` (add bullets under the given heading, creating Keep a Changelog categories in order), `union` (append lines not present), `regenerate` (run the command), `command` (run the command with the file path and the entries file as arguments). The result is part of the item's merge commit. A failing handler writes item.failed with reason "handler".
- **Contract / Interface:** report "Owned files" format: one "### <path>" subsection per file; under it, for changelog, "#### <Category>" headings with bullet lines.
- **Out of scope:** end-of-run review (PR 33); conflict agent.
- **Constraints:** handlers never edit files that are not owned.
- **Verify:** tests: an item that edits CHANGELOG.md has its edit dropped and its report entries added under "## Unreleased" / "### Added"; two items adding to the same category merge without conflict; a failing regenerate command fails the item.

## PR 23: Crash recovery and fault injection

- **Goal:** Add internal/engine/reconcile.go run at engine start for each restored run, per docs/design/AUTOMATE-WORK-LOCAL-DESIGN.md section 3 ("resuming after a crash"): running items restart in their kept worktree (attempt not counted, Interrupted incremented, ResumeToken passed when the adapter supports resume); merge.candidate without item.merged is resolved by comparing the unit branch with the candidate (equal: write item.merged; at the old commit: requeue at the front; otherwise: write a question.asked); worktrees are compared with gitx.Worktrees (exists without event: reuse; logged but missing: restart from the unit branch). Add a test-only fault hook: env CONFLUX_FAULT=<point> makes the engine exit with code 137 at that point.
- **Contract / Interface:** fault points "item.running", "merge.after_candidate", "merge.after_update_ref", "worktree.after_add".
- **Out of scope:** pause and cancel (PR 24).
- **Constraints:** the fault hook compiles in all builds but is inert unless the env var is set.
- **Verify:** for each fault point, an end-to-end test kills the engine there, restarts it, and asserts the unit completes with no duplicate merge commits and correct attempt counts.

## PR 24: Controls: pause, pause now, resume, cancel

- **Goal:** Add rpc and CLI commands `conflux pause <run>`, `conflux pause --now <run>`, `conflux resume <run>`, `conflux cancel <run>`, and `conflux clean <run>`, per the use case: pause (running items finish; nothing new starts or merges), pause now (sessions stopped with StopNow; worktrees kept; resume restarts from them the same way as crash recovery), cancel (everything stops; branches and worktrees kept), clean (removes a finished or cancelled run's worktrees and run dir after confirmation; `--yes` skips it).
- **Contract / Interface:** rpc "pause" {"run_id","now":bool}, "resume" {"run_id"}, "cancel" {"run_id"}, "clean" {"run_id"}.
- **Out of scope:** deleting branches; any automatic deletion.
- **Constraints:** clean refuses an active run.
- **Verify:** end-to-end tests with fake agents that sleep: pause lets the running item finish and starts nothing; pause --now stops it and resume completes the unit; cancel leaves all branches and worktrees; clean removes only that run's files.

## PR 25: Claude Code adapter

- **Goal:** Add internal/agent/claude implementing agent.Adapter with the findings of docs/experiments/e1-claude-headless.md: start `claude -p --output-format stream-json --verbose --session-id <uuid> --append-system-prompt-file <SystemFile> --settings <generated settings.json> --add-dir <ReadOnlyDirs...> --model <Model> [--max-budget-usd <CostLimitUSD>]` in the worktree with the prompt file on stdin; resume with `claude -p --resume <token>` and ResumeMessage; parse stream-json lines into agent.Event and the transcript file; Stop sends SIGINT, then SIGTERM after 10 seconds; settings.json translates Policy.DenyCommands into permission deny rules (plus PATH shims if E1 found deny rules not enforced headless); Env is exactly Task.Env plus HOME, PATH, and the credential variables in Capabilities.CredentialEnv.
- **Contract / Interface:** `claude.New(binary string) agent.Adapter`; Capabilities{Resume: true, CostReport: true, Hosts: ["api.anthropic.com"]}.
- **Out of scope:** prompt content (PR 26); engine wiring (PR 27); sandbox.
- **Constraints:** never pass --dangerously-skip-permissions.
- **Verify:** tests with a fake `claude` script on PATH that records its arguments and stdin and emits canned stream-json: argument list, settings deny rules, environment without GH_TOKEN or SSH_AUTH_SOCK, cost parsed from the result event, resume arguments, SIGINT on Stop.

## PR 26: Prompt builder (item handoff)

- **Goal:** Add internal/prompt building the role instructions and prompt.md for item, verifier and integrator roles, per docs/design/AUTOMATE-WORK-LOCAL-DESIGN.md section "7. Item handoff" (sections: Unit, Your item, The rest of the unit, Dependencies, Already on the unit branch, Other repos, How to work in this repo, Limits, Previous attempt).
- **Contract / Interface:**
  - `type ItemInput struct { Run *core.RunState; Item string; Reports map[string]string; Profile *profile.Profile; Snapshots map[string]Snapshot; Attempt, MaxAttempts int; TimeLimit time.Duration; BudgetLeftUSD float64; PreviousFailure, PreviousReport string }`
  - `type Snapshot struct { Repo, Path, Commit, Consumes string }`
  - `func ItemPrompt(in ItemInput) (system, prompt string)`
  - `func VerifierPrompt(spec, diff, report, checkResults string) (system, prompt string)`
  - `func IntegratorPrompt(kind string, hunks string, sides []Side, unitGoal string) (system, prompt string)` (kind "conflict" | "overlap" | "owned-review")
- **Out of scope:** engine wiring; agent calls.
- **Constraints:** direct dependencies get full reports; indirect ones only the "## Built" section; the verifier prompt contains no transcript.
- **Verify:** golden-file tests under internal/prompt/testdata for an item with direct and indirect dependencies, a retry, a cross-repo snapshot, and each integrator kind; `go test ./internal/prompt -update` regenerates goldens.

## PR 27: Wire Claude adapter, prompts, policy, environment

- **Goal:** In internal/engine, register the Claude adapter as "claude" (the default for config.Agent), write prompt.md and system.md per attempt with internal/prompt, build the Policy (WriteDirs: worktree, profile caches, the repo's common .git dir; ReadDirs: snapshots; DenyCommands: git push, git remote, gh, git config --global, rm outside the worktree; AllowHosts: adapter hosts plus profile network), build the minimal environment, pass models per role from config, and save the session's ResumeToken in item.started.
- **Contract / Interface:** item.started gains {"resume_token", "prompt", "transcript"}.
- **Out of scope:** verifier and integrator roles (PRs 28, 29); questions (PR 35).
- **Constraints:** no credential variable other than the adapter's declared ones reaches the agent.
- **Verify:** a real-agent smoke test behind `-tags realagent` on a one-item fixture repo (the item adds a file and a test) completes with a merged item; a second real-agent test asks the agent to `git push` and asserts the push was refused in the transcript and the remote-less repo is unchanged; default `go test ./...` skips both.

## PR 28: Verifier agent

- **Goal:** After an item's engine checks pass, start a verifier session (role "verifier", prompt from internal/prompt.VerifierPrompt with the spec, the diff from the item's base, the report and check results) in a read-only copy of the item worktree (a detached worktree at the item commit). `verdict pass` gives verify.passed then item.queued; `verdict fail` gives verify.failed and a new attempt with the findings; no verdict counts as fail. Unit setting `verifier: false` skips it. The item keeps its agent slot through verifying.
- **Contract / Interface:** uses events verify.started, verify.passed, verify.failed{findings}.
- **Out of scope:** verifying merges; integrator.
- **Constraints:** the verifier's Policy has no write dirs except its OutDir.
- **Verify:** fake-adapter tests for pass, fail (attempt incremented, findings in the next prompt), missing verdict, and verifier disabled; a `-tags realagent` test with an item seeded to miss one acceptance point expects verify.failed.

## PR 29: Integrator agent for text conflicts

- **Goal:** When MergeNoFF reports conflicts, start an integrator session (role "integrator", kind "conflict") in the _integrator worktree with the hunks, the specs and reports of the item and of every item merged since its base, and the unit goal. It records each conflict with `conflux-agent resolve`, then `done`; the engine builds (profile `build`), stages and calls CommitMerge. An "intent" resolution or a `rework` outcome stops: intent becomes question.asked; rework becomes item.rework (the item returns to running in its worktree with the unit tip merged in and the notes). Two failed integrator sessions on the same conflict become a question. Every resolution is stored in runs/<run>/merges/<n>.json.
- **Contract / Interface:** conflux-agent gains `conflux-agent rework --notes <file>` writing outcome {"kind":"rework"}. Merge record {"repo","items","conflicts":[{"file","kind","note"}]}.
- **Out of scope:** overlap review (PR 30); batching.
- **Constraints:** the integrator agent takes no agent slot; it stops after its task.
- **Verify:** fake-adapter tests: a mechanical conflict resolved and merged with a build step run; an intent resolution produces a question; rework sends the item back; merge record written.

## PR 30: Overlap review

- **Goal:** When a merged item's report has a non-empty "## Overlap" section naming items already merged (or earlier in the same batch), start an integrator session of kind "overlap" after the clean merge and before checks, with both items' specs and reports and the diff. `done` continues; `rework` sends the item back with notes; the review result is added to the merge record.
- **Contract / Interface:** Overlap section lines must start with "- <item-id>:"; items not in the unit are ignored with a warning event.
- **Out of scope:** comparing items that don't name each other.
- **Constraints:** no review when the Overlap section is empty or names only unmerged items.
- **Verify:** fake-adapter tests: overlap naming a merged item triggers the review; rework sends it back with notes in the next prompt; an empty section triggers nothing.

## PR 31: Batching with bisection

- **Goal:** Change StartMerge handling so the batch is the whole queue for the repo (unit setting `batching: false` restores batches of one): merge items one by one in queue order on the candidate (each with its own merge commit, owned files and conflict handling), run checks once for the batch, move the unit branch once. On failure, bisect over the batch's merge commits (reset the integrator worktree to a prefix, rerun the merge test) to find the first failing item; move the branch to the last good merge commit (items before it merged), send the failing item back with its log, return the items after it to the queue front.
- **Contract / Interface:** batch.started{repo, items}, bisect.step{good, bad, testing}, merge.candidate{items}.
- **Out of scope:** early test merges; speculative starts.
- **Constraints:** a batch where the first item fails merges nothing.
- **Verify:** fake-adapter tests: a batch of 3 that passes moves the branch once with three merge commits; a batch of 3 whose middle item breaks the merge test merges the first, sends back the second, requeues the third; batching false gives three separate test runs.

## PR 32: Rerun rule

- **Goal:** When an item returns after a failed merge test and its new commits change only test files (files matched by a profile field `test_paths` you add, default ["test/**", "tests/**", "**/*_test.*", "**/*Spec.hs"]), the next merge test reruns only the previously failed tests plus the scoped tests; any other changed file reruns the full merge test.
- **Contract / Interface:** profile gains `test_paths []string`. check.started gains {"rerun": "failed+scoped" | "full"}. Failed test names are taken from a profile field `failed_tests_regex` applied to the saved log; without it, the rule falls back to full.
- **Out of scope:** test-impact analysis.
- **Constraints:** missing data always falls back to full.
- **Verify:** tests: test-only fix gives "failed+scoped"; source fix gives "full"; no regex gives "full".

## PR 33: End-of-run owned-file review and final check

- **Goal:** When every item is merged, done or dropped, run per repo an integrator session of kind "owned-review" over the owned files and a search for "for now" and "not yet" text in the unit diff; commit its changes on the unit branch after build and merge test pass. Then run the final check: the full test suite in each repo's integrator worktree plus the unit's `final_check` command; pass writes unit.complete, failure writes a question.
- **Contract / Interface:** final_check.started, final_check.passed, final_check.failed{repo, log}.
- **Out of scope:** cross-repo builds (PR 34).
- **Constraints:** the review session may edit only owned files and lines containing the searched phrases.
- **Verify:** fake-adapter tests: review changes committed then unit.complete; failing final check produces a question and no unit.complete.

## PR 34: Several repos: snapshots, consumes, cross-repo final check

- **Goal:** For an item with dependencies in other repos, create a read-only detached snapshot worktree per (repo, commit) at $CONFLUX_HOME/worktrees/<run>/<repo>/_snap-<short-commit> pinned to that repo's unit branch tip at item start (shared by items with the same commit), record it in item.started, pass it to the prompt and ReadOnlyDirs, and run the item repo's profile `consumes[<repo>]` command with {snapshot} replaced, before the agent starts; refuse with item.failed reason "consumes" if it leaves tracked changes. In the final check, apply consumes with the final unit branch tips in each integrator worktree before the full suite. Add testdata fixture repos `lib` and `app` (Go modules; app's consumes writes go.work).
- **Contract / Interface:** item.started data gains "snapshots": [{"repo","commit","path"}].
- **Out of scope:** build systems other than what the fixture needs.
- **Constraints:** snapshots are never written to; consumes may write only ignored files.
- **Verify:** end-to-end fake-adapter test with lib and app: app's item builds against lib's merged change; the start event records lib's commit; a consumes that edits go.mod is refused; the final check builds app against lib's unit branch.

## PR 35: Questions, conflux answer, desktop notifier

- **Goal:** Turn `conflux-agent ask` outcomes and engine-raised questions into question.asked events with IDs "Q-<n>" per run, put the item in waiting (ReturnTo set), and end the session; add rpc and CLI `conflux answer <run> <Q-id> <answer>` writing question.answered (later answers get "already answered"), resuming the session with the answer when the adapter supports resume, or starting a fresh attempt with the question and answer in the prompt. Add internal/notify with a Notifier interface and a desktop notifier (osascript on macOS, notify-send on Linux) sending the question text plus the exact `conflux answer` command; notify on questions, unit complete, stuck, and final check failed.
- **Contract / Interface:**
  - `type Message struct { RunID, Kind, Title, Body, QuestionID string }`
  - `type Notifier interface { Name() string; Notify(m Message) error; Closed(runID, questionID string) error }`
  - rpc "answer" {"run_id","question_id","answer","channel"} -> Data {"accepted": bool, "reason": string}
- **Out of scope:** tuios, tracker and exec notifiers; reminders.
- **Constraints:** other items keep running while one waits; notifier failures are logged, never fatal.
- **Verify:** fake-adapter tests: an ask puts the item in waiting while another item starts; answer resumes it; a second answer is refused; a notifier stub receives the message.

## PR 36: Budgets: attempts, time, cost

- **Goal:** Enforce per-item attempts (default 3) and time per attempt (default 60 minutes, Stop with StopGraceful then StopNow), and the optional unit cost limit (sum of Exit.CostUSD; remaining budget passed as Task.CostLimitUSD). Exceeding any limit becomes a question with options retry, drop, or raise the limit. When the adapter has no CostReport capability and a cost limit is set, warn at start.
- **Contract / Interface:** budget.exceeded{kind, limit, used}.
- **Out of scope:** cost estimation.
- **Constraints:** interrupted attempts do not count against attempts.
- **Verify:** fake-adapter tests for each limit producing a question; answering "retry" grants one more attempt.

## PR 37: Proposed items

- **Goal:** Read proposals/<n>.md from an attempt's OutDir. By default each becomes a question (accept or reject); with unit setting `auto_add_proposed: true` it is added directly. Accepted proposals are stored in runs/<run>/proposed/<id>.md, added to the run's graph (cycle check; a cycle makes it a question), and marked "proposed" in status. Exact duplicate titles across items are merged into one proposal listing every proposer. Add rpc and CLI `conflux export-proposed <run> [--to <dir>]` copying accepted proposals into items/ of a folder the user names.
- **Contract / Interface:** item.proposed{id, title, by[]}, item.added{id}.
- **Out of scope:** near-duplicate detection; writing into the unit folder automatically.
- **Constraints:** the engine never writes into the source unit folder; export-proposed writes only where --to points.
- **Verify:** fake-adapter tests: proposal becomes a question; accepted proposal runs and merges; auto-add skips the question; duplicates merged; export writes files only to --to.

## PR 38: Unit report

- **Goal:** Write runs/<run>/report.md at unit.complete (and on demand with `conflux status --report <run>`) per the use case's "unit report": Risks first (from every report's "## Risks"), then per repo what was built, decisions agents made, conflicts resolved and how (merge records), work left out, proposed follow-ups (deduplicated), questions asked and answers, items done outside the unit, and a line stating that no tracker was updated and no branch was pushed.
- **Contract / Interface:** report sections in this order: Risks, Summary per repo, Decisions, Conflicts resolved, Left out, Proposed follow-ups, Questions, Done outside the unit, Outside actions.
- **Out of scope:** pull request creation.
- **Constraints:** generated only from the event log and saved reports.
- **Verify:** golden test from a recorded run directory under testdata.

## PR 39: watch, status --follow, edit warning

- **Goal:** Add `conflux watch <run> <item>` (follows the current attempt's transcript.jsonl and prints tool use and text), `conflux status --follow` (follows events.jsonl with eventlog.Follow and reprints a compact table on change), and the edit warning: the engine watches the unit folder with fsnotify, compares source.SpecHashes with the hashes in run.started, and writes source.changed{items}; status shows "unit folder changed after start: <items>; changes are not applied in this version".
- **Contract / Interface:** source.changed{items []string}.
- **Out of scope:** applying changes to a running unit.
- **Constraints:** watch and status work with the engine stopped.
- **Verify:** tests: editing an item file mid-run produces source.changed and the status warning; status --follow prints a new line after an appended event.

## PR 40: conflux profile init

- **Goal:** Add `conflux profile init <repo-dir> [--name <name>]` that detects the build tool (cabal.project or *.cabal, go.mod, package.json, Cargo.toml, Makefile) and prints a draft .conflux.yaml to stdout (or writes it with --write to <repo-dir>/.conflux.yaml only when the file doesn't exist), with build and full test commands filled and commented placeholders for scope, owned_files (CHANGELOG.md with the changelog handler when the file exists), warm, network and consumes.
- **Contract / Interface:** output parses with profile.Load.
- **Out of scope:** running commands to validate the profile; agent-assisted drafting.
- **Constraints:** never overwrites an existing file.
- **Verify:** tests on fixture dirs for cabal, go and npm; output loads with profile.Load; --write refuses when the file exists.

## PR 41: Skill and conflux skill install

- **Goal:** Add skill/SKILL.md (embedded with go:embed) describing how an agent session starts a unit, checks status, reads questions and answers them using `conflux ... --json`, and `conflux skill install [--dir <path>]` copying it to ~/.claude/skills/conflux/SKILL.md by default. Make every CLI command accept --json with stable output documented in docs/cli-json.md.
- **Contract / Interface:** SKILL.md front matter name "conflux"; documented JSON shapes for start, status, answer, pause, resume, cancel.
- **Out of scope:** an MCP server; tuios.
- **Constraints:** install refuses to overwrite a different existing file without --force.
- **Verify:** test that install writes the embedded file; tests asserting each command's --json output matches docs/cli-json.md examples.

## PR 42: Linux container test target

- **Goal:** Add a Dockerfile.test (golang image plus git >= 2.38) and a `make test-linux` target that runs `go test ./...` inside it, and a GitHub Actions workflow running `make test` on macos-latest and `make test-linux` on ubuntu-latest.
- **Contract / Interface:** `make test-linux` exits non-zero on any test failure.
- **Out of scope:** release builds; real-agent tests in CI.
- **Constraints:** tests needing osascript or a real agent are skipped on Linux CI by build tags or runtime checks.
- **Verify:** `make test-linux` passes locally with Docker.

## PR 43: Pantry 0.8 replay runbook and script

- **Goal:** Add docs/replay-pantry-0.8.md and scripts/replay-pantry.sh: clone ~/Perso/github/gxmas/pantry into a temp dir at commit 9bf18b7 with a local branch main there and no remote push access, write the repo override profile (cabal build and test commands, scope mapping, CHANGELOG.md owned with the changelog handler, warm copy dist-newstyle), map github.com/gxmas/pantry to the temp clone in a temp config, start testdata/units/pantry-0.8 with a temp CONFLUX_HOME, and after completion print: items merged, full suite result on the unit branch, number of full suite runs, questions asked, total time, total cost, and `git diff --stat <unit-branch> e4b6419` against the trial's result. The runbook lists the human review step: compare each issue's acceptance with the unit branch.
- **Contract / Interface:** script exit 0 only when the unit completes and the final full suite passes.
- **Out of scope:** pushing, opening pull requests, modifying the real Pantry clone.
- **Constraints:** the real ~/Perso/github/gxmas/pantry clone is read only.
- **Verify:** dry run with CONFLUX_AGENT=fake-noop completes the plumbing up to the first agent start; the real run is executed by the human and its numbers recorded in docs/replay-pantry-0.8.md.
