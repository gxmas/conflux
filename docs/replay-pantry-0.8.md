# Replaying Pantry 0.8

The end-to-end check of the first version (issues/conflux-first-version/verification.md,
"End to end: Pantry 0.8 replay"): run the 14 Pantry 0.8 issues, written as
`testdata/units/pantry-0.8`, with real Claude Code agents from Pantry's
`9bf18b7`, then compare the unit branch with the trial's result, `e4b6419`.

`scripts/replay-pantry.sh` does the setup, starts the run, waits for it and
prints the numbers recorded below. It never writes to the Pantry clone it
copies and never pushes.

## What the script sets up

Everything goes in one new temp dir, printed first and kept at the end:

- `pantry/`: a clone of `$PANTRY_SRC` (default `~/Perso/github/gxmas/pantry`)
  made with `--no-hardlinks`. Its only local branch is `main`, at
  `9bf18b7`. `e4b6419` is kept as `refs/replay/trial`. The `origin` remote
  is removed, so nothing can be pushed from it.
- `config/conflux/config.yaml` (`XDG_CONFIG_HOME=<dir>/config`): maps
  `github.com/gxmas/pantry` to the clone and sets `agent:` to
  `$CONFLUX_AGENT` (default `claude`).
- `config/conflux/repos/pantry.yaml`: the repo profile override. Pantry has
  no `.conflux.yaml` at `9bf18b7`, so this is the whole profile:
  - build `cabal build all`; full suite `cabal test all`; `merge_test: full`;
  - scoped tests `cabal test spec --test-options='{targets}'`, where each
    target is an hspec `--match` pattern. The scope maps each
    `src/Pantry/<Module>.hs` and its specs to the specs of that module
    (hspec-discover names a spec group after its module, without `Spec`).
    `docs/**` and `README.md` run the CLI specs. Any other changed file,
    such as a shared fixture, runs the full suite;
  - `CHANGELOG.md` owned, with the changelog handler under `Unreleased`;
  - `warm.copy: [dist-newstyle]`, cache `~/.cabal/store`, network
    `hackage.haskell.org`. The engine does not act on `warm` yet, so each
    worktree's first cabal build starts cold.
- `home/` (`CONFLUX_HOME`): the run state and the item worktrees.
- `pantry-0.8/`: a copy of the unit folder, so the run never touches the
  Conflux checkout.
- `bin/conflux`, built from this checkout, and `engine.log`.

The script runs `conflux serve` in the background, starts the unit and stops
the engine when it exits.

## Dry run

```sh
CONFLUX_AGENT=fake-noop scripts/replay-pantry.sh
```

`fake-noop` is an agent adapter in the shipped engine whose sessions do
nothing until stopped. The script waits for the first `item.started`,
prints `conflux status`, cancels the run and exits 0. This checks the
clone, the config, the profile, the unit and the worktrees without running
an agent or cabal. It takes a few seconds.

## Real run

Needs Claude Code logged in, and cabal and GHC 9.10.3 with the Pantry
dependencies in `~/.cabal/store`. Expect several hours.

```sh
scripts/replay-pantry.sh
```

The script prints the `export` line and the `conflux status --follow`
command to use from another shell. Questions arrive as desktop
notifications; answer them from that shell with
`conflux answer <run> <question-id> <answer>`. The script polls the run
every 30 seconds until `unit.complete` or `unit.cancelled`, then prints:

- items merged (`item.merged` events);
- the final full suite result (the report's "Final check");
- the number of full suite runs (`check.started` events running
  `cabal test all`, plus one per final check);
- questions asked (`question.asked` events);
- total time, from the start of the run to its end;
- total cost (the report's "Cost");
- `git diff --stat release-0.8 e4b6419` in the temp clone.

It exits 0 only when the unit completed and the final full suite passed.
The unit report is at `home/runs/<run>/report.md`.

## Human review

After the run, in the temp clone:

1. Read `report.md`, risks first.
2. For each item in `testdata/units/pantry-0.8/items/` other than #4 and #5
   (parents, `done: true`), check its `## Acceptance` against
   `release-0.8`. Use `git log release-0.8` and
   `git diff main release-0.8 -- <files>`, and the diff with
   `refs/replay/trial` where the replay and the trial differ.
3. Check that every question the run asked stands on its own.
4. Record the numbers and the verdict below.

## Results

Fill in after the real run.

| Field | Value |
|---|---|
| Date | |
| Conflux commit | |
| Run ID | |
| Items merged (of 12) | |
| Final full suite on `release-0.8` | |
| Full suite runs (trial: 8) | |
| Questions asked (trial: 0) | |
| Total time | |
| Total cost | |
| `git diff --stat release-0.8 e4b6419` | |
| Every issue's acceptance met | |

Notes:
