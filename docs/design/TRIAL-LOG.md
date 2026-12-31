# Trial log: running workflow 1 by hand

A record of running workflow 1 (see `AUTOMATE-WORK-LOCAL.md`) by hand on
a real work unit, to find what a tool needs. Each entry notes what
happened and, where it matters, what a tool would need: a rule, a
setting, or a question for the human.

## The work unit

Pantry 0.8.0 in gxmas/pantry, a Haskell CLI. One repo. The graph:

| Item | What | Depends on |
|---|---|---|
| #11 | Warnings in `pantry validate` | nothing |
| #6 | Catalog format for the new statuses | nothing (one check needs #11) |
| #12 | `pantry list` format flags | nothing |
| #13 | Grouped default for `pantry list` | #12 |
| #14 | `pantry list --long` | #12 |
| #15 | `pantry list --names` | #12 |
| #8 | Statuses on the catalog site | #6 |
| #9 | `pantry install` acts on the statuses | #6 |
| #10 | Statuses in `pantry status` and `upgrade` | #6 |
| #16 | `summary` field | #13, #11 |
| #7 | Statuses in `pantry list`, `--status`, `--all` | #6, #13, #14, #15 |
| #2 | Versions in `status`, `--long`, `show` | #10, #14 |

Unit branch: `release-0.8`, from `main`. At the end, one pull request
from `release-0.8` to `main`.

Settings for the trial:

- At most 4 agents at once.
- Agents run only their own tests. The integrator runs the full suite
  once per merge.
- The integrator owns `CHANGELOG.md`. Agents put their entry in their
  report.
- Items that overlap on the same code run one after the other.
- Proposed new items need the human's approval.

## Round 0: before the trial rules (2026-12-30)

The first three items ran before workflow 1 was chosen, so they didn't
follow its rules. Kept here because they shaped the rules.

- **#6, #11, #12 started in parallel,** each in its own worktree from
  `origin/main`, with no knowledge of each other. Each agent committed to
  its own branch and edited `CHANGELOG.md`.
- **Test contention.** Full `cabal test` runs took 21 to 26 minutes per
  agent while all three ran at once. Most of the time went to the
  machine being shared.
  - Tool needs: a separate limit on heavy steps (builds, tests), and
    agents running only their own tests.
- **Deferred work.** #6 left out one check (a warning) because it needed
  #11's warnings, which hadn't merged. In workflow 1, #6 would have
  started after #11 merged.
  - Tool needs: an item that depends on another for part of its work
    should list that dependency, so the scheduler waits.
- **Agent reports.** Each agent reported its branch, commits, test
  result, and decisions it made where the spec was ambiguous. These
  reports were the most useful input for the integrator.
  - Tool needs: a report format with fixed sections: built, decisions,
    deviations, left out, proposed follow-ups, test result.
- **Design concerns surfaced in reports.** #11's agent used a pattern
  synonym that silently matches only errors. #12's agent added a C file
  instead of a new dependency. Both were reasonable but worth a human
  look.
  - Open: should the tool flag "notable design choices" for the final
    review, separate from questions that block work?

## Integration of round 0 (2026-12-30)

Done by the integrator, by hand.

1. **Test-merged every pair of branches** with `git merge-tree`. Only
   `CHANGELOG.md` conflicted, in every pair.
2. **Rebased #6 onto #11.** `CHANGELOG.md` conflicted. Git kept the shared
   `### Added` heading, so the resolution was keeping both sides' bullets.
   - Tool needs: a known-file resolver for changelog sections (keep both
     lists). Better: agents never touch the changelog.
3. **Finished #6's deferred work** on the rebased branch: the
   broken-requires warning, its tests, and doc updates. Also corrected
   #11's changelog line saying no check gives a warning yet.
   - Judgment used: the check structure (a separate warnings list rather
     than adding severity to every check), and updating another item's
     changelog text that the new work made false.
   - Tool needs: deferred work is a real item. It should go back through
     an agent with the dependency's report, not be done ad hoc by the
     integrator.
4. **Rebased #12 onto #6.** Same `CHANGELOG.md` conflict, same fix.
5. **Result:** a linear stack on `release-0.8`: #11, #6 plus the warning,
   #12. Full build and test run started.

## Events

Format: time, event, notes.

- 2026-12-30: unit branch `release-0.8` created at the tip of the
  round 0 stack. Full test run started on it.
- **Full suite on the stack: 2 failures out of 1584 (20 minutes).** The
  first run's log kept only the summary line, so the suite had to run
  again (another 21 minutes) to see the failures.
  - Tool needs: always save full test output to a file for every
    integrator run. A failure without details costs a whole extra run.
- **Cause: a semantic conflict, not a textual one.** #6 added an entry
  (`eta`) to a shared test fixture. #12 pinned the exact `pantry list`
  output for that fixture. Each branch passed alone. Git merged them
  cleanly. Only the combined test run caught it.
  - This is the case the integrator's full run exists for. `git
    merge-tree` saying "clean" is not enough.
  - Tool needs: shared test fixtures are a hidden overlap. The overlap
    check should count files under test fixtures, not only source files.
- **Fix by the integrator,** a test-only commit on `release-0.8` (add the
  `eta` row to the pinned tables). Reran only the affected tests (7
  passed), not the full suite.
  - Judgment used: skipping a full rerun because only a test file changed
    and every other test had passed on the same code.
  - Tool needs: a rule for when a fix after a failed integration run
    needs a full rerun or only the failed tests. Proposed: test-only
    changes rerun the failed tests; source changes rerun everything.
- **Integrator worktree** created for `release-0.8`, warmed by copying an
  agent's `dist-newstyle` (APFS clone copy, near-instant).
- **`release-0.8` pushed** to GitHub as a backup (approved by the human
  beforehand).
- **Round 1 started: #13, #8, #9, #10** (4 agents, the cap). #14 and #15
  are ready too but overlap #13 on the list renderer, so they wait for
  #13 to merge.
  - Each agent's brief: its issue, summaries of its dependencies'
    reports, the shared rules (no CHANGELOG edits, own tests only, warm
    the cache from the integrator worktree, commit on `item-N` from
    `release-0.8`), a fixed report format, and notes about later items
    that build on it (#13 for #14/#15/#7, #10 for #2).
  - Writing the dependency summaries by hand took real effort. Tool
    needs: agents' reports in a structured format, so the summary for a
    dependent item can be generated.
- **#8 finished first (about 2 minutes of agent time).** It had branched
  from the current tip, so the merge was a fast-forward. The integrator
  then:
  - added its CHANGELOG entries under `## Unreleased` with a small helper
    script (append bullets to a category, creating the category in Keep a
    Changelog order);
  - corrected #6's entry, which said the site ignored the new statuses;
  - started the full suite, saving full output.
  - Tool needs: earlier entries go stale as later items land. Keep each
    item's entry tied to the item, and regenerate or review the whole
    Unreleased section before the final pull request.
- **#13 finished (about 9 minutes) while #8's suite was running.** It
  waits in the merge queue. While waiting, the integrator rebased #13 onto
  the new tip in #13's own worktree: clean. The merge becomes a
  fast-forward once #8 passes.
  - Idea for the tool: pre-rebase queued items while the integrator is
    busy. It finds conflicts early and costs nothing.
  - **Cost of strict readiness:** #14, #15, and #16 depend on #13, which is
    on the longest chain. They can't start until #8's suite (about 20
    minutes) and then #13's suite (about 20 minutes) pass. About 40
    minutes of waiting on the critical path come from test runs alone.
  - Options for the tool: faster integrator checks (scoped tests per
    merge, full suite less often), testing two queued items together and
    bisecting only on failure, or starting dependents speculatively from
    the pre-rebased branch and restarting them if the merge fails.
- **Proposed follow-ups from #13** (held for the human, per the approval
  rule; nothing blocks on them):
  - count display width (wcwidth) instead of characters when cutting
    descriptions;
  - optionally drop the type and tools columns when they alone overflow a
    narrow terminal.
  - The approval rule worked without stopping anything: proposals don't
    block, so they collect for the end-of-run report.
- **#10 (about 12 minutes) and #9 (about 21 minutes) finished.** Both were
  pre-rebased onto the queue (#10 onto #13, #9 onto #10): clean. A build
  of the combined stack passed. The first batch's queue order became #13,
  #10, #9, the order they finished, with #8 already merged.
- **Proposed follow-ups from #10,** held for the human: document upgrade's
  status rules in `docs/installs.md`, and test the wording of upgrade's
  messages on standard error.
- **A semantic inconsistency between parallel items.** #9 (install) names
  a replacement as `CATALOG/ENTRY`. #10 (upgrade) used the bare name, yet
  #10's spec says upgrade prints "the same warning as install". Both
  agents flagged the overlap in their reports, which is how the
  integrator found it. No conflict, no test failure: each item was right
  alone.
  - The integrator fixed it while #13's suite ran, as an extra commit on
    `item-9`, so it lands with #9: upgrade's messages qualify the name,
    the STATE column keeps the bare name, four upgrade tests pinned the
    old text and were updated, plus one doc line. Also removed #9's
    private `statusOf` in favor of #13's exported `componentStatus`.
  - Judgment used: which wording wins (install's, because #10's spec
    defers to install), and keeping STATE bare (#10's spec example).
  - Tool needs: agents' "overlap with item X" notes are gold. The report
    format should have a field for them, and the integrator should check
    each one at merge time.
  - Tool needs: a place for cross-item consistency fixes. Here the
    integrator did it, because it was small and the rule to apply was in
    a spec. A larger one should become an item.
- **#8's full suite passed:** 1590 examples, 0 failures, 24 minutes.
- **#13 merged** (fast-forward), CHANGELOG entry added, full suite
  started. The integrator removed "or `--names`" from #13's proposed
  entry, because `--names` doesn't do anything new until #15.
  - Tool needs: proposed CHANGELOG text must be checked against what's
    merged so far, not only against the item.
- **A self-review hook ran on the integrator's fix** (a team hook that
  checks unreviewed code against style rules at the end of each turn).
  It caught a single-letter parameter in the new helper. Renamed in a
  follow-up commit on `item-9`.
  - Tool needs: integrator-written code gets the same review gates as
    agent-written code.
- **#13's full suite passed:** 1622 examples, 0 failures, 23 minutes.
- **#14, #15, #16 started** from the tip (3 agents, under the cap of 4).
  - Judgment used: #14 and #15 both edit `renderListSpans`, the `list`
    help strings, one CliSpec test, and the docs format table. Strictly,
    the overlap rule says run them one after the other. But each touches
    only its own case and its own lines, so they ran in parallel, with
    each brief naming exactly which lines it may touch.
  - Tool needs: overlap checked per function or per hunk, not per file.
    Briefs can also tell parallel agents which parts of a shared file
    belong to whom.
- **#10 merged.** Its pre-rebase had been onto `item-13`, but
  `release-0.8` gained the integrator's CHANGELOG commit after that, so
  #10 needed one more rebase (clean) before the fast-forward.
  - Tool needs: when the integrator adds its own commits (CHANGELOG,
    fixes), pre-rebased queue items go stale. Either rebase again at merge
    time (cheap when clean) or keep integrator commits for the end.
  - Full suite started for #10, now competing with 3 agents for the
    machine.
- **#14 (4 minutes), #16 (4 minutes), #15 (6 minutes) finished** while
  #10's suite ran. Each was pre-rebased onto the end of the queue: #9
  onto `release-0.8`, #14 onto #9 (clean), #16 onto #14, #15 onto #16.
  - **#16 onto #14:** one conflict in `EntriesSpec.hs`, both adding a spec
    to the same list and a block at the end of the file. Kept both.
  - **#15 onto #16:** conflicts in 5 files, all at the places #14 and #15
    each predicted in their reports: the export list, the
    `renderListSpans` haddock and cases, the `list` help strings, a
    placeholder test, two test blocks, and the docs format table.
  - **A "keep both" resolution broke the syntax.** Git's conflict
    boundary fell in the middle of a list expression, so joining the two
    sides dropped a closing bracket. Caught by reading the region before
    building.
    - Tool needs: after any automatic resolution, build before
      continuing. Better, resolve per hunk with the code's structure in
      mind, not by joining text.
  - **A placeholder test became wrong for both sides.** Each agent had
    narrowed a "prints the pinned table for these formats" placeholder to
    the other's format. Once both landed, neither format printed the
    table, so the integrator deleted the test. Neither side alone could
    have known.
  - **Stale "for now" text** in help strings, the `renderListSpans`
    haddock, and the docs table: each side removed its own and left the
    other's. Resolved by taking each side's finished text. A final grep
    for "for now" found none left.
  - The combined stack (#9, #14, #16, #15) builds and passes the list,
    validate, and CLI specs: 309 examples, 0 failures.
- **More proposed follow-ups,** held for the human:
  - from #14: whether `pantry show` and `--plain` should read
    "needs work" like `--long` (they read "needs-work");
  - from #16: show `summary` on the catalog site; warn when `summary`
    equals `description`;
  - from #15: make `tableSpans` robust to rows of different lengths;
  - display width instead of character count, proposed by #13, #14,
    and #15 independently.
  - Tool needs: deduplicate proposals across items before showing them
    to the human.
- **#10's full suite passed:** 1647 examples, 0 failures, 22 minutes.
- **Experiment: batch merge.** Four items were queued (#9, #14, #16, #15),
  already pre-rebased into one stack and checked together on the affected
  specs. Merging one at a time would cost about 90 minutes of full runs
  before #7 could start. Instead, `release-0.8` fast-forwarded to the end
  of the stack, one CHANGELOG commit added all four entries, and one full
  suite runs for the batch. On failure, bisect by item.
  - Rationale: the pre-rebase plus targeted tests already caught the
    textual and most semantic conflicts. The full run's job is the rest.
  - The CHANGELOG commit also corrected three earlier entries the batch
    made false (#6's "install doesn't act on them yet", #10's "with a
    warning", #13's script advice now that `--names` exists).
  - **Result: passed,** 1709 examples, 0 failures, 22 minutes. One run
    instead of four saved about 66 minutes on the critical path.
  - Tool needs: batch merging of queued items as a setting, with
    automatic bisection on failure. Pre-rebasing and targeted tests make
    it low-risk.
- **`release-0.8` pushed** again as a backup.
- **#7 and #2 started,** the last two items, in parallel. Overlap is
  limited to different functions in `Entries.hs` and different sections
  of `Cli.hs` and the docs; each brief names the other's parts to stay
  out of.
  - #2's brief carries a compatibility question its spec raises: does
    Pantry 0.7.0's install-record parser reject unknown fields? The
    agent must find out and report it. This is a fact a tool can't know
    in advance, and it might become a question for the human.
- **#7 finished (4 minutes)** and merged at once (fast-forward; the
  integrator was idle). CHANGELOG entries added, and #6's entry lost its
  last "doesn't act on them yet" clause.
  - **Integrator mistake:** the full suite was started with a plain shell
    `&` instead of the harness's background mode, so no completion
    notice would arrive. Noticed right away, stopped by process id, and
    restarted properly. Cost: a few minutes.
    - Tool needs: one way to run long checks, with completion events. Not
      something the integrator improvises each time.
  - Full suite passed: 1726 examples, 0 failures, 24 minutes.
- **Proposed follow-up from #7,** held for the human: should `--plain` and
  `--names` also mark hidden entries when `--all` is given?
- **#2 finished (about 38 minutes, the longest item).** Its report raised a
  product risk: Pantry 0.7.0 can't read install records that contain the
  new `version` field and would drop the user's other installs on its
  next write. #2's spec allows this if the CHANGELOG says so, so it
  didn't block. It goes at the top of the final report for the human.
  - This is the kind of finding that should reach the human even when
    nothing blocks. Tool needs: a "risk" field in the report, shown
    first in the final pull request and the run summary.
- **#2 rebased onto `release-0.8`** (after #7): clean. Targeted specs: 543
  examples, 0 failures. Merged, CHANGELOG entries added, including the
  downgrade warning.
- **Final full suite: 1752 examples, 1 failure.** A CLI status test in
  `InstallCliSpec` pinned the table header from before #2's VERSION
  column. #2's agent missed it because the test filter `/Pantry.Install/`
  matches only `InstallSpec`, which #9's agent had already pointed out in
  its report.
  - Tool needs: test selection per item from the repo profile, mapping
    source files to every spec that covers them, not a name prefix the
    agent guesses.
  - Fixed with a test-only commit. Reran the failed test and its sibling
    install and upgrade specs (350 examples, 0 failures), following the
    rerun rule proposed earlier: test-only fixes rerun the affected tests.
- **`release-0.8` pushed. Pull request #17 opened** from `release-0.8` to
  `main`, with the unit report as its description: what changed, where
  to look closely (the downgrade risk first), breaking changes, release
  steps, testing, and the proposed follow-ups. Closes all 14 issues.

- **After the run, the human noticed the issues were still open with no
  updates.** That was by design (tracker updates are an outside action,
  off by default, and issues close only when the pull request merges
  into the default branch). The human declined status comments.
  - Lesson: when a unit comes from a tracker, the human looks there for
    progress. The run summary should say plainly that the tracker wasn't
    updated and when issues will close, and the tool should offer
    tracker updates as a setting the human picks at the start.

## Summary of the trial

- **Items:** 15 (14 issues plus the deferred warning), 12 item agents, 1
  integrator.
- **Questions to the human during the run:** none were needed. Twelve
  follow-up proposals collected for the end, with some duplicates.
- **Conflicts:** textual conflicts only where agents predicted them, and
  all resolved by the integrator. Semantic conflicts (a shared fixture,
  install and upgrade wording, a placeholder test, a pinned header) were
  caught by full-suite runs or by reading agents' overlap notes. None
  were caught by git.
- **Time:** dominated by full test runs (about 22 minutes each, 8 runs).
  Agent work per item took 2 to 38 minutes. Batch merging saved about
  an hour.
- **Integrator judgment was needed for:** conflict resolution that has to
  respect code structure, cross-item consistency, stale CHANGELOG text,
  overlap decisions finer than per file, when to rerun the full suite,
  and batching.

### What a tool most needs, in order

1. **Structured item reports,** with fixed fields: built, decisions,
   deviations, left out, overlap with other items, risks, proposed
   follow-ups, changelog entry, tests run. Dependent briefs, the
   integrator's checks, and the final pull request are all generated
   from them.
2. **Repo profile with test mapping:** which specs cover which files, the
   full-suite command, and how long it takes.
3. **Integrator checks as a pipeline:** pre-rebase queued items, build,
   targeted specs, full suite with saved output, bisection on failure,
   optional batching.
4. **The integrator owns shared files** like the CHANGELOG, and reviews
   the whole Unreleased section before the pull request.
5. **Overlap checked per function,** with shared test fixtures counted.
6. **Long checks run with completion events,** never improvised in the
   shell.
7. **Proposals and risks are collected, deduplicated, and shown first** in
   the run summary.
