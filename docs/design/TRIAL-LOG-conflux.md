# Trial log: building Conflux the workflow 1 way

A record of running workflow 1 by hand on the Conflux first version
itself: one integrator session (Claude Code) scheduling item agents
(background subagents, each in its own git worktree) and merging them into
a local unit branch. Each entry notes what happened and, where it matters,
what a tool would need. Format follows `TRIAL-LOG.md`.

## The work unit

Conflux first version in gxmas/conflux, a Go module. One repo. 43 items,
the sub-issues of #1 (#2 to #44, PRs 1 to 43). "Chain" is the length of
the longest chain of items from this one to the end, including itself;
the scheduler takes the longest chain first.

| Item | What | Depends on | Chain |
|---|---|---|---|
| #2 | PR 1: Repo bootstrap | nothing | 13 |
| #3 | PR 2: Experiment E1: Claude Code headless contract | #2 | 7 |
| #4 | PR 3: Experiment E2: git mechanics | #2 | 10 |
| #5 | PR 4: Unit model and folder file parser | #2 | 12 |
| #6 | PR 5: Graph check | #5 | 10 |
| #7 | PR 6: Engine config, Source interface, folder source | #6, #5 | 9 |
| #8 | PR 7: Pantry 0.8 unit folder as test data (E3) | #7 | 2 |
| #9 | PR 8: Event log | #2 | 12 |
| #10 | PR 9: Core state and reducer | #9, #5 | 11 |
| #11 | PR 10: Scheduler decisions, A-to-E reference, property tests | #10 | 9 |
| #12 | PR 11: Snapshot and replay | #10 | 10 |
| #13 | PR 12: Git layer: branches, worktrees, refs | #4 | 9 |
| #14 | PR 13: Git layer: test merges and merge commits | #13 | 8 |
| #15 | PR 14: Repo profile parsing and test scoping | #2 | 9 |
| #16 | PR 15: conflux-agent command | #2 | 10 |
| #17 | PR 16: Agent adapter interface and fake agent | #16 | 9 |
| #18 | PR 17: Engine process, socket, CLI auto-start, status | #12, #9 | 9 |
| #19 | PR 18: Engine runs items (walking skeleton, part 1) | #18, #17, #15, #13, #11, #7 | 8 |
| #20 | PR 19: Merge loop, batches of one (walking skeleton, part 2) | #19, #14 | 7 |
| #21 | PR 20: conflux-run and heavy-step slots | #19 | 7 |
| #22 | PR 21: Check runner and the verifying state | #21, #20, #15 | 6 |
| #23 | PR 22: Owned-file stripping and handlers | #22 | 5 |
| #24 | PR 23: Crash recovery and fault injection | #20 | 2 |
| #25 | PR 24: Controls: pause, pause now, resume, cancel | #20 | 2 |
| #26 | PR 25: Claude Code adapter | #17, #3 | 6 |
| #27 | PR 26: Prompt builder (item handoff) | #16, #10 | 6 |
| #28 | PR 27: Wire Claude adapter, prompts, policy, environment | #27, #26, #19 | 5 |
| #29 | PR 28: Verifier agent | #28, #22 | 2 |
| #30 | PR 29: Integrator agent for text conflicts | #28, #23 | 4 |
| #31 | PR 30: Overlap review | #30 | 2 |
| #32 | PR 31: Batching with bisection | #22 | 3 |
| #33 | PR 32: Rerun rule | #32 | 2 |
| #34 | PR 33: End-of-run owned-file review and final check | #30 | 3 |
| #35 | PR 34: Several repos: snapshots, consumes, cross-repo final check | #34 | 2 |
| #36 | PR 35: Questions, conflux answer, desktop notifier | #17, #19 | 4 |
| #37 | PR 36: Budgets: attempts, time, cost | #36, #22 | 2 |
| #38 | PR 37: Proposed items | #36 | 3 |
| #39 | PR 38: Unit report | #38, #34 | 2 |
| #40 | PR 39: watch, status --follow, edit warning | #18, #7 | 2 |
| #41 | PR 40: conflux profile init | #15 | 2 |
| #42 | PR 41: Skill and conflux skill install | #36 | 2 |
| #43 | PR 42: Linux container test target | #2 | 2 |
| #44 | PR 43: Pantry 0.8 replay runbook and script | #43, #42, #41, #40, #39, #37, #35, #33, #31, #29, #25, #24, #8 | 1 |

Unit branch: `unit/first-version`, from `origin/main` at `16485e1`. At the
end it merges into `main` locally, with no pull request.

Settings for the run:

- At most 4 item agents at once.
- An item is done when merged into the unit branch; issues stay open
  until the end.
- Each item merges with `git merge --no-ff`, message `Merge #<n>: <title>`,
  body ending `Closes #<n>`. No rebase.
- The integrator owns shared files (`go.mod`, `go.sum`, README, Makefile,
  shared fixtures).
- Overlap informs, it doesn't hold: overlapping items still run in
  parallel, and each brief names what the others change.
- Check command: `go build ./... && go vet ./... && go test ./...`, run by
  the integrator in the background with full output saved under
  `.run/logs/`.
- Order hint: #26, #27, #28 right after #20.

## Events

Format: time (2026-12-31, local), event, notes.

- **11:13 Start.** Read the prompt, `HANDOFF.md`, brief, approach,
  verification, `TRIAL-LOG.md`. Fetched all 43 issues with `gh issue
  view` into `.run/issues/` and parsed the "blocked-by" lines into
  `.run/graph.json` with chain lengths. The graph matches the list in #1.
  - Tool needs: read the graph once from the source and freeze it in the
    run state, with chain lengths. Done here with a throwaway Python
    script.
- **Shape of the graph:** #2 blocks everything, so the first 10 minutes or
  so run one agent. After #2, seven items are ready (#3, #4, #5, #9,
  #15, #16, #43) for 4 slots, and #19 (the walking skeleton) waits on six items.
- **11:15 #2 started.** The brief was written by hand in the Agent tool
  call. **Integrator mistake:** the brief ended with a shell
  substitution, `$(cat rules)`, meant to paste the shared rules. The Agent
  tool takes the prompt literally, so the agent got the placeholder, not
  the rules. Noticed right after launch; the rules went to the agent with
  SendMessage before its first commit.
  - Tool needs: briefs are generated from a template (issue, base commit,
    dependency reports, overlap notes, shared rules), never assembled by
    hand in the call. Same lesson as the trial's "dependency summaries by
    hand took real effort".
- **11:17 #2 finished** (about 75 seconds of agent time, 6 tool calls).
  Report complete; it warned that every subcommand item edits the same
  `run` switch and `usage()` in `cmd/conflux/main.go`.
  - Tool needs: that warning is an overlap the scheduler can't see from
    `touches`. A shared dispatch point like this is better declared once
    in the repo profile as a known hot spot.
- **Integrator worktree.** The main checkout stays on `main` with an
  untracked folder the human is working in (`docs/tutorials/`), so the
  integrator got its own worktree, `.run/wt/integrator`, on
  `unit/first-version`. Same as the design's `_integrator` worktree.
- **#2 merged** as `740b8ae` (`--no-ff`, `Merge #2: ...`, `Closes #2`).
  Check passed. Pushed as a backup.
  - **Integrator slip:** passed `--no-ff` to `git commit` instead of only
    to `git merge`; the commit failed, and the push in the same command
    line pushed the old tip. Harmless, but the step should be one tool
    action ("merge item N") with the flags fixed.
  - The prompt's "body ends with `Closes #<n>`" and the session's
    `Co-Authored-By` trailer rule meet in the same paragraph; the merge
    message puts `Co-Authored-By` first and `Closes` last.
- **11:16 #5, #9, #4, #16 started** from `740b8ae`, the four longest chains
  among the seven ready items (12, 12, 10, 10). #15 (9), #3 (7) and #43
  (2) wait for a slot. Overlap check: only shared files (`go.mod` from
  #5's YAML dependency; `cmd/conflux/main.go` from #16's dispatch). No
  overlap note needed.
  - Change of method: briefs are now generated by a script
    (`.run/brief.py`) into `.run/briefs/<n>.md`, and the agent's prompt
    only says "read your brief there". This keeps the brief exact and out
    of the integrator's context. Tool needs: briefs as files the engine
    writes (the design's `prompt.md` per attempt), which this matches.
- **11:20 #9 finished** (about 2 minutes). New package only; report
  flagged that `Follow` closes its channel silently on corruption, which
  matters for `status --follow` (#40). Merged at once; check passed.
- **#15 started** in #9's slot (chain 9, ahead of #3 and #43). Overlap
  note: #5 and #15 both add `yaml.v3` to `go.mod`; the integrator owns it.
- **#5 finished** (about 2.5 minutes) while #9's check ran, and **#4**
  (about 3 minutes) right after. Merged as a batch of two on top of #9,
  one check for both: passed.
  - **Integrator slip:** the two merge commits went straight onto
    `unit/first-version` before the batch check ran, instead of onto a
    detached candidate. Nothing was pushed until the check passed, so a
    failure would have needed a local `reset`, not a revert. The design's
    candidate-then-`update-ref` is the right shape; doing it by hand is
    easy to get wrong.
  - Tool needs: merges always build on a candidate, and the unit branch
    moves only after the check, in one step.
- **#4's finding changes #14.** `git merge --no-ff -m` does not run the
  `pre-commit` hook; `git merge --no-ff --no-commit` followed by
  `git commit` does. #14's text says merge commits use `git merge
  --no-ff` "so hooks run". The design's rule ("never `--no-verify`; repo
  hooks run on every commit") stands, and E2's finding says how to keep
  it, so this is an implementation detail, not a contradiction to ask
  about. It goes into #14's brief through #4's report.
  - The integrator's own merges in this run already use `--no-commit`
    plus `git commit`, so this repo's hooks (none yet) would run.
  - Tool needs: experiment findings flow into dependents' briefs
    automatically. Here they do, because #4's report is in #14's brief;
    but an issue's text that the finding makes wrong stays wrong.
- **#10 and #6 started** from `a9bcb35`. Overlap note: #6 owns
  `graph.LongestChain`; #10 must not write its own.
- **State helper.** A second throwaway script (`.run/state.py`) updates
  the state table. Writing state by hand with `sed` was fragile.
- **#16 finished** (about 4 minutes). Report named a shared hot spot:
  `cmd/conflux/main.go` now has `dispatch()` on argv[0], which #21
  (`conflux-run`) extends, and `dispatch_test.go` owns `TestMain` for the
  package. Merged; check started.
- **#13 started** in #16's slot (chain 9). #3 (chain 7) and #43 (chain 2)
  still wait.
- **#15 finished** (about 2.5 minutes). **First shared-file conflict:**
  `go.mod` and `go.sum` against #5 (both added `yaml.v3`; #15 also added
  `doublestar`). Resolved as one coherent version: took #15's `go.mod`,
  deleted `go.sum`, ran `go mod tidy`, built. Check passed.
  - Tool needs: a `regenerate` owned-file handler for `go.mod`/`go.sum`
    (`go mod tidy`), exactly the design's handler kind. This repo's
    profile should declare it.
- **A self-review hook fired on another agent's work.** The session's
  stop hook diffs "code changed this turn" and found #13's uncommitted
  `gitx.go` in its worktree, which the integrator didn't write. Editing a
  running agent's worktree would collide with it, so the integrator sent
  the three review points to #13 with SendMessage instead.
  - Tool needs: review gates run per item, in the item's own session, and
    on integrator commits; never on whatever happens to be uncommitted in
    some worktree. Matches the design's "same review gates for engine
    commits".
- **#6 finished** (about 2 minutes). New package only. Its report
  flagged a strictness risk: `## Acceptance criteria` counts as missing.
  Merged; check passed.
- **A scheduling judgment:** when #6 merged, #7 (chain 9) became ready.
  One slot had been free for the minute #6's check took, with #3 (chain
  7) ready. The integrator held the slot for #7 instead of starting #3.
  Strict "start every ready item right away" would have started #3 and
  left #7 waiting for the next slot.
  - Tool needs: a rule for this. The engine re-evaluates after every
    event, so in the engine this is "start #3 now"; holding a slot for an
    item about to become ready is lookahead the design doesn't have.
- **#7 started** from `22839b3`.
- **#13 finished** (about 3.5 minutes). It had applied the integrator's
  three review notes before committing. Merged; check passed.
- **#3 started** in #13's slot, by the strict rule this time (start the
  best item ready now), although #14 (chain 8) became ready 30 seconds
  later. #14 got the next slot, about 4 minutes later.
- **#14's brief carries a finding its issue text contradicts.** #14's only
  dependency is #13, so the generated brief didn't include #4's report.
  The integrator added #4's report and an explicit instruction (merge with
  `--no-commit`, then `git commit`) to #14's overlap note by hand.
  - Tool needs: a brief includes the reports of every item whose findings
    the item relies on, not only its direct "blocked by" links. Here the
    graph's transitive closure (#14 to #13 to #4) has it; a tool could
    include transitive experiment reports automatically.
- **#17 finished** (about 3.5 minutes), then **#7** (about 3 minutes) while
  #17's check ran. Merged one after the other (separate checks, because
  #17's check had already started). Both passed.
- **Integrator slip:** two shell calls ran in parallel, and the first
  `cd` into the integrator worktree changed the directory the second
  ran in, so it wrote to relative paths that didn't exist there. Redone
  with absolute paths.
  - Tool needs: none for Conflux (the engine doesn't share a shell), but
    it shows why the engine should never assemble steps out of shell
    commands with a working directory.
- **#10 finished with a deviation from a settled decision.** The reducer
  sent an item whose check or verifier failed to `ready`, so the
  scheduler picks a slot again. The design (sections 4 and 5) says back
  to `running` with a fresh agent, and the item keeps its slot from
  `running` through `verifying`. The integrator sent it back as rework:
  - check or verifier failure: back to `running`, slot kept, next
    attempt starts from `running`;
  - **merge failure** (from `queued` or `merging`): to `ready`. The
    design says "back to `running`", but the item holds no slot while
    queued, so going straight to `running` could exceed the slot limit,
    which the verification's invariant ("slots never exceeded") forbids.
    The integrator chose `ready`, without asking: the two design
    statements can't both hold, and `ready` keeps the invariant. Listed
    for the human at the end.
  - Tool needs: the integrator checks each report's "deviations" against
    the design's settled decisions, not only against the issue. This
    deviation was declared honestly, but the agent judged it fine; only
    a reader with the design in mind caught it.
- **#41 started** (chain 2) in the slot #10 would have freed; #10's
  rework still holds one. #8 (chain 2) and #43 (chain 2) wait.
- **#10's rework came back** (about 1.5 minutes). The deviation was
  withdrawn, and the merge-failure interpretation is now documented in the
  code. Merged; check passed.
- **#12 and #11 started one after the other** (#12 first, chain 10), both
  adding files to `internal/core`. Overlap notes told each about the
  other, and told both to keep test helpers out of each other's way
  (prefixed names, or `core_test`). Two items adding files to one Go
  package is a hidden overlap: no file is shared, but a test helper with
  the same name in both breaks the build only when they merge.
  - Tool needs: overlap at the package level for languages where a
    package shares one namespace (Go, Haskell modules less so). `touches`
    globs on files can't see it.
- **The self-review hook fired again on another agent's work** (#41's
  uncommitted test file). Same handling: review notes to #41 with
  SendMessage, which it applied before committing.
- **#14 finished** (about 3.5 minutes). Its report states the deviation
  from its issue text that the brief told it to make (merge with
  `--no-commit`, then commit). Merged; check passed.
- **#3 finished** (E1, about 5 minutes, about US$0.055 of API cost). Its
  report was flagged by the harness as matching a "bypass permissions"
  pattern: the experiment tested that a deny rule still holds under
  `--permission-mode bypassPermissions`. Content, not an instruction.
  Key findings for the adapter: a command neither allowed nor denied is
  refused in `-p` mode (so the policy must allow all, then deny); after
  SIGINT the process exits 0 (detect interrupts from the result event);
  cost after `--resume` covers the whole session.
  - Tool needs: experiment findings that contradict an issue's wording
    (here none did, unlike E2) are carried to dependents by the report.
    The integrator wrote #26's overlap note from #3's report by hand.
- **#41 finished** (about 3.5 minutes). Deviation accepted: it writes the
  `CHANGELOG.md` owned-file entry live when the file exists, where the
  issue said "commented placeholder". **Deferred:** `profile init` has no
  `--json`, though the brief says every command has one. Recorded for
  the skill item (#42) or the end review.
- **#3 and #41 merged as a batch**, plus an integrator commit adding
  `docs/experiments/README.md` (the index #3 asked for). One check,
  passed.
- **#26 and #27 started** from `74bb567`, earlier than the order hint (the
  hint puts them right after #20, but their blockers were all merged).
  Overlap note to both: #27 writes the role instructions, #26 only passes
  the files to `claude`; #28 wires them.
- **#12 finished** (about 3.5 minutes). New files only, tests in
  `core_test`. Proposed JSON tags on `RunState` for a stable snapshot
  format; held for the end. Merged; check passed.
- **#18 started** from `c4d666b`. Overlap note: keep `version`,
  `profile init` and the argv[0] dispatch working if it moves subcommands
  into `internal/cli`, and make adding a subcommand a one-place change,
  because nine later items add one.
- **#11 finished, with a gap between two items.** `Decide` couldn't tell
  "resume the same attempt after an answer" from "start attempt+1",
  because #10's state had no field for it. #11 couldn't fix it in its own
  item: its overlap note forbade editing `apply.go` and `state.go` while
  #12 ran in the same package. Once #12 merged, the integrator sent #11
  back to add `ItemStatus.Resume`, after merging the unit branch into
  `item/11` (a merge, not a rebase). One rework round; merged.
  - The overlap note that kept #11 out of `apply.go` caused the gap to
    land as rework. That's the cost of "overlap informs" plus "stay in
    your files": a cross-cutting fix waits for the other item to merge.
  - Tool needs: when an item's report proposes a change to shared code
    that an overlap note forbade, the engine can schedule it as rework
    once the conflicting item merges. Here the integrator did it by hand.
- **#8 started** in #11's slot.
- **#27 finished** (about 7 minutes). Applied the self-review notes that
  went through the integrator. Its report found a real contradiction
  between two merged items: `conflux-agent done` (#16) refuses tracked
  changes and zero commits and wants 9 report sections, but the
  integrator role (#27's instructions, for #30) works mid-merge and
  doesn't commit. Recorded as deferred work for #30's brief. Also
  deferred: a resume-after-answer prompt (for #28 or #36).
- **#26 finished** (about 7.5 minutes). The harness flagged its report for
  mentioning `--dangerously-skip-permissions`; the report says the
  adapter never passes it, with a test. Built from E1's findings: allow
  all tools then deny the list, interrupts detected from the result
  event, per-run cost as a difference.
- **#43 started**, the last ready item. #27 and #26 merged one after the
  other, each with its own check. All passed.
- **The ready queue is empty** with only two agents running (#8, #43)
  plus #18. Everything else waits on #18 (engine), then #19 (walking
  skeleton). The graph narrows to one item here: #19 waits on six items,
  and nine items wait on #19.
- **#18 finished** (about 7 minutes). It needed something no issue
  planned: a `unit.json` in each run directory, because the event log
  holds no item graph and both `status` and restore need one. #19 must
  write it. Passed on through #18's report (in #19's brief) and an
  explicit line in #19's overlap note. It also moved subcommands into an
  `internal/cli` command table and wrote down the one-place pattern for
  adding one; that pattern goes to every later subcommand item.
  Merged; check passed.
- **#19 and #40 started** from `9ab4a58`. They overlap in
  `internal/engine` (run loop and unit-folder watcher) and `internal/cli`
  (start, and watch plus `status --follow`). Notes to both: own files,
  and #40 exposes a `watchUnit` method that #19's start path must call;
  the integrator wires it at merge if neither does.
- **#8 finished** (about 4.5 minutes) with a **misfit for the human**:
  Pantry 0.8's 14 issues include two parent issues (#4, #5) that only
  group the slices; the trial's table has 12 items. The agent made them
  items that depend on their slices and added an `## Acceptance` to #5,
  which had none. No format change, so it merged as is.
  - **Question to the human** (the first of the run): keep the parents as
    items, drop them (12 items), or mark them `done: true`. Only #44, the
    replay, depends on the answer, so nothing waits.
  - Tool needs: a "parent" concept in the unit model, or a documented rule
    for it. The GitHub source will meet the same thing (a parent issue
    with sub-issues that are themselves parents).
- **The human answered** (a few minutes later): mark #4 and #5
  `done: true`, the integrator's recommendation. Done as an integrator
  commit on the unit branch: `done: true`, dependencies removed, #5's
  invented Acceptance section removed, the E3 doc and the load test
  updated. Check passed. No item was waiting on it.
  - Tool needs: an answer that changes merged work becomes an engine
    commit (or a small item) with its own check. Here the change was
    mechanical, so the integrator made it.

### 2026-12-31 — #40 and #43 hand back
- #40 handed back with three hooks for the start path (watchUnit, unwatchUnit, AppendEvent). Held for merge until #19 lands, because the second writer on events.jsonl is only safe once AppendEvent is set. Tool need: a merge-order hint ("merge after X") that an item report can carry, so the engine holds it in queued without a human deciding.
- #43 handed back. Its Linux run, with a local stand-in image because Docker Hub is unreachable here, found that git 2.43 rejects `--end-of-options` in `git reset`. The agent fixed gitx outside its scope. Tool need: let an item record an out-of-scope fix as its own deviation, so the verifier checks it against the owning item's tests.
- The self-review hook fired on #19's and #40's uncommitted worktrees again. Forwarded to the agents. Tool need: agents run the repo's hooks themselves before hand-back; the integrator never sees another agent's dirty tree.

### 2026-12-31 — #40 and #19 merged, four items start
- #40 merged before #19, earlier than planned. It was safe because nothing in the unit branch held a run's log open yet. Tool need: decide merge order from what a hand-back leaves unwired, not from the report text alone.
- #19 conflicted with #40 in three shared spots (commands table, usage test, Engine struct and Close). Both sides were kept. A separate integrator commit (65cf84d) wired the hooks: Start calls watchUnit, the watcher writes through RecordEvent (the run's open log), and Close stops the watchers before the run loop. A new test fails without the wiring. Tool need: the "wire at merge" note from both reports should become an integrator task with its own check, not a memory item.
- #20, #21, #28 and #36 started together from 65cf84d. All four edit internal/engine/runloop.go. Overlap told up front, conflicts expected at merge. Tool need: serial_with would hold three of them back; here overlap informs and the integrator absorbs it, which is the trade this run tests.

### 2026-12-31 — #20, #21, #28, #36 merged; the first failed batch
- #21 and #20 merged cleanly, one at a time.
- #28 and #36 were checked as one batch. #28 conflicted with #21 (the agent environment) and #36 with #28 (session start); both resolved at merge. #28's conflux-run test shim was swapped for #21's real command in a separate integrator commit.
- The batch check failed: three tests from #28 and #36 waited for items to stop at "queued", but #20's merge loop now carries them on to "merged". All three items were started from the same base, before #20 existed. No bisection was needed: the failure named the cause. Integrator commit c6e88e3 updated the expectations. Tool need: when an item merges that changes how the run ends, tell the running items (or their verifiers) that tests waiting on intermediate states may break.
- Found while reading #20's code against #14's: `done --no-change` leads to an empty branch that the merge loop failed, sending the item back to ready forever. Integrator commit 43dae74 merges it at the tip, with a test that fails without it. Tool need: a cross-item contract check at merge time (here: every outcome agentcli can produce has a path through the integrator).
- My check script printed `exit 1` in the log but the background task reported exit 0 (the last command was `tail`). Caught by reading the log. Tool need: the engine owns the check exit code; no human reads a log to learn pass or fail.

### 2026-12-31 — quota pause and resume
- The human paused the run (quota nearly gone). All four running agents (#22, #24, #25, #38) then stopped on HTTP 429, each with uncommitted work and no commit. After the quota reset they were resumed from their transcripts with a one-line "pick up where you stopped" message. Tool need: treat a rate-limit stop as "interrupted", not "failed" (the E1 finding about detecting interrupts applies), keep the worktree, and resume with the session token automatically once capacity returns; a global pause should also stop new model calls in running sessions, not only new starts.

### 2026-12-31 — four-item batch after the quota pause
- #22, #25, #38 and #24 handed back within minutes of each other after the resume and were merged as one batch. Three had conflicts in runloop.go / integrator.go / cli.go, all "both sides" resolutions.
- Each pair also had a semantic gap that no textual conflict showed, all found by reading one item's code against another's contract:
  - #22 x #25: a failed attempt's retry started new work while paused (integrator cecb983, test).
  - #22 x #38: #22's check goroutines read r.unit.Items without the lock while #38 writes it (integrator 2c65c99; the race would only show under -race with a proposal accepted mid-check).
  - #24 x #22/#25: reconcile didn't know verifying, retries or pause --now (integrator 166065b, two tests, each failing without its fix). #25's restart now goes through #24's.
  - #38 x #25: #38 moved the "unserved command" test to `clean`, which #25 serves; every reserved rpc is now served, so the assertion was dropped.
- Tool need (ranked high): the integrator agent needs each item's report *and* the list of items merged since its base, to ask "what does this item assume that a newer merge changed?". Every gap above came from an item built on a base that lacked a sibling it later met.

### 19:40 — Batch #22 #25 #38 #24 pushed; #23 #32 #29 #42 started

- The four-item batch passed the full check on the first run after four integrator fixes (exit 0) and was pushed at 166065b.
- Started #23, #32, #29 and #42 from 166065b with shared overlap notes (mergeItem is touched by #23 and #32; checks.go verify by #29).
- Tool need: generate the overlap notes for a set of items started together from the files each issue names, instead of writing four notes by hand.

### 19:55 — #42 merged alone; #37 started in its slot

- #42 finished first and merged alone (no conflicts, check exit 0), pushed at c71c8c7. It renamed CLI helpers (parseRunFlag to parseOne, callEngine to callControl); any later CLI item must follow.
- #37 started from c71c8c7. Its overlap with #29 (retryLocked) was sent to #29 by message.
- Tool need: my ready-item query parsed state.md with a wrong regex and showed every item as blocked. A tool should own the state and answer "what is ready" itself, instead of relying on a hand-written Markdown table.

### 20:40 — Batch #32, #23, #37: wiring across a rewrite

- #32 (batching) rewrote mergeJob/mergeItem while #23 (owned files) was written against the old shape; #23's agent listed exact wiring steps, which I applied in the #23 merge (applyOwned takes batchJob plus batchItem; mergeItem became a runLoop method).
- A targeted test run showed four crash tests killed at 30s: #29's newUnit writes a settings: block and #32's turnBatchingOff added a second one (duplicate YAML key), so the unit never loaded. Not a conflict git could see; fixed in 422b461.
- #37 vs #29: endSession now returns a value (build break at merge), and the verifier's cost was dropped; fixed in the merge and in a69e0c4 with a test that fails without it.
- Tool need: when an item changes a shared test helper's output (newUnit's settings block), list the other items' helpers that edit the same text. A fixture-level overlap check would have caught the duplicate key before the test run.

### 20:55 — #30 and #33 started

- Batch #32/#23/#37 passed the full check and was pushed at a69e0c4. #30 (chain 4, critical path) and #33 started from it; only two items are ready, so two slots stay empty until #30 lands (#31, #34 wait on it).

### 21:30 — #33 and #30 merged; #31 and #34 started

- #33 merged alone (clean, check exit 0, 472ba38). #30 merged after it with two resolution edits where both touched batchItem and checkList (4445933, check exit 0).
- #31 (overlap review) and #34 (end-of-run review and final check) started from 4445933; both reuse #30's integrator session code, so their notes ask them to keep shared-code changes small.
- Tool need: the engine itself should detect that two ready items will edit the same new code (here #30's session machinery) and either serialise them or hand the second the first's interface; today this is a note in a brief.

### 22:10 — #31 and #34 merged; #35 and #39 started

- #31 merged clean (ec479ed). #34 conflicted with #31 in the shared integrator session code; #34's agent had written the exact reconciliation recipe, which resolved it in one edit (e92b187, check exit 0).
- #35 and #39, the last build items, started from e92b187.
- Tool need: when two items refactor the same shared function, have the second agent produce a reconciliation recipe against the first's branch (as #34 did unprompted). The integrator can then resolve mechanically.

### 22:25 — #35, #39 and #44 merged; branch review

- #39 merged clean (18b5c37). #35 conflicted with #39 only in a doc comment (2fee08a). #44 merged clean (7f3e5c8); its dry run reached the first agent start with a new fake-noop adapter, and the real Pantry replay is left to the human.
- A read-only review agent read the whole branch and found 19 cross-cutting inconsistencies: stale early comments (rpc "only ping is served", README "only command is version", an engine package doc listing half the files) and the item-report format known in four packages with different rules. One was a real behaviour gap: `conflux-agent done` accepted "Nothing." as an empty Left out, but the unit report listed it. Fixed in fc5c53d with a test; the docs in 1ffb429 and a1be6d2; the shared-parser refactor is left as a proposal.
- Tool need: a branch-wide consistency pass as a standard end-of-run step, run by an agent that didn't build any item, with "comments written by early items that later items made stale" as an explicit target.

## Summary of the trial

- **Items:** 43 (issues #2 to #44), all merged into `unit/first-version`, one `--no-ff` merge commit each. About 45 item agents (four resumed after the quota pause), at most four at a time, plus two review agents and one integrator session. Wall clock for this session: about 11 hours (11:16 to 22:25), including a pause for quota.
- **Questions to the human during the run:** one (the Pantry parent issues #4 and #5, answered "mark them done"). No item failed its checks twice; no issue contradicted a settled decision.
- **Integrator commits:** 14 on the first-parent line besides the merges. Eleven fixed problems that only appeared when two items met: wiring left for the integrator (#19 and #40), tests expecting states a sibling changed (#20 with #28 and #36), a `--no-change` path no item owned (#14 with #20), a retry starting work while paused (#22 with #25), a data race on the unit's items (#22 with #38), restart gaps (#24 with #22 and #25), duplicate YAML keys in shared test helpers (#29 with #32), a dropped verifier cost (#29 with #37), and the report's empty-section rule (#16 with #39). Each behaviour fix came with a test that fails without it.
- **Conflicts:** textual conflicts in about half the merges, almost all in the engine's run loop and integrator. Two needed real design work (wiring #23's owned-file step into #32's rewritten batch merge; reconciling #31's and #34's refactors of the same session function). Semantic conflicts outnumbered textual ones and none were caught by git: they were caught by the full check, by reading two reports side by side, or by the branch review.
- **Checks:** 38 full-check logs. One batch failed and was fixed without bisection (the failure named the cause); one targeted run caught the duplicate settings block before the full check. The engine package's tests take 3 to 5 minutes and dominate each check.
- **Integrator judgment was needed for:** what each item assumed about code a sibling merged after its base; merge order when a hand-back left wiring undone; whether an agent's deviation was acceptable (nine accepted, none refused); and turning two agents' parallel refactors into one.

### What Conflux most needs, in order

1. **Each merge knows what merged since the item's base.** Nearly every integrator fix came from an item built before a sibling it later met. The integrator agent's prompt needs the reports of the items merged since the base, and the question "what did this item assume that a newer merge changed?".
2. **Overlap at the level of shared functions and test helpers, not files.** The costly meetings were two items refactoring one function (#31 and #34, #23 and #32) or editing one test helper's output (#29 and #32). A per-file check would have flagged everything in the engine and helped with nothing.
3. **Agents hand back reconciliation recipes.** When an agent was told about a sibling's change, it wrote exact steps for the merge (#23, #34), and those merges took minutes. The brief should ask for this whenever a sibling touches the same function.
4. **The engine owns state, readiness and check results.** Hand-kept state drifted twice (a wrong regex showed every item blocked; a check reported success while its log said exit 1). The tool must answer "what is ready" and "did it pass" itself.
5. **Interrupted is not failed.** Rate-limit stops left four agents with uncommitted work. Keep the worktree, mark the session interrupted, and resume it by token when capacity returns.
6. **One source of truth for shared formats.** The item-report format was parsed four ways; stale early comments survived every item review. Shared formats belong in one package, and an end-of-run consistency review by a fresh agent should be standard.
7. **Proposals and risks collected and deduplicated for the end report,** as the first trial also found. Here they came from 43 reports and the branch review.
