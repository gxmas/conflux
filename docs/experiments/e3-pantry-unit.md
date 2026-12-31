# E3: the Pantry 0.8 unit folder

Question (approach.md, E3): does every Pantry 0.8 issue fit the item
format (`## Acceptance`, `touches`, `depends_on`)? A misfit goes to the
human before the format changes. This experiment changes nothing in the
format.

The unit is `testdata/units/pantry-0.8/`: `UNIT.md` and one
`items/<n>.md` per issue of gxmas/pantry, where `<n>` is the issue
number. `TestPantryUnitLoads` in `internal/source/folder/pantry_test.go`
loads it, with a config that maps `github.com/gxmas/pantry` to a temp dir,
and expects no graph problems, 14 items, and the dependencies below.

## How the issues were transcribed

- **Body:** the issue body, unchanged except for the acceptance heading.
  `## Verify` (#6 to #16) and `## Done when` (#2, #4) became
  `## Acceptance`. Trailing blank lines were dropped. Sections stay in the
  issue's order.
- **`title`:** the issue title.
- **`depends_on`:** the table in `docs/design/TRIAL-LOG.md`, "The work
  unit", with #6 depending on #11. The parent issues #4 and #5 are
  `done: true` with no dependencies (see the misfits below).
- **`touches`:** only files the issue names, or that hold a function it
  names (checked against the Pantry tree at `9bf18b7`). Spec names such as
  "`ValidateSpec`" became `test/Pantry/ValidateSpec.hs`. `CHANGELOG.md` is
  left out of every item: the trial made it integrator-owned, and the
  design never counts integrator-owned files as overlap.
- **`checks`:** none. No issue names a command other than `cabal test`,
  the full suite, which the repo profile covers.
- **`UNIT.md`:** repo `pantry` with remote `github.com/gxmas/pantry`,
  base `main`, `unit_branch: release-0.8`, `max_agents: 4` (the trial's
  cap). The goal is a short summary of the two features.

| Item | Depends on |
|---|---|
| #11 | nothing |
| #6 | #11 |
| #12 | nothing |
| #13, #14, #15 | #12 |
| #8, #9, #10 | #6 |
| #16 | #13, #11 |
| #7 | #6, #13, #14, #15 |
| #2 | #10, #14 |
| #4, #5 | `done: true`, no dependencies |

## Issues that did not fit

**#4 and #5 are parent issues, and the folder format has no parents.**
The trial ran only their 12 slices (TRIAL-LOG, "The work unit"); the
parents were closed by the final pull request. Three choices were put to
the human: keep them as items that run after their slices, drop them
(12 items), or mark them `done: true`. **Decided 2026-12-31: `done:
true`.** They stay in the folder as a record, never run, and nothing
depends on them. This matches the trial.

**#5 has no acceptance section.** Its last sections are "Order and
release" and "Slices". The graph check skips the Acceptance check for
done items, so #5's spec is the issue text unchanged, with no added
section.

## Fits, with notes

- **#6 says "Depends on nothing"** and leaves out one check "if #11 hasn't
  merged". With `depends_on: ["11"]` both sentences are stale but
  harmless: #11 always merges first. Specs were not reworded.
- **#5 says #7 depends on #4**, but #7 itself names #13, #14 and #15. The
  item follows #7's own text and the trial's table.
- **#13, #14 and #15 name no source file**; `touches` uses
  `src/Pantry/Entries.hs`, where #4 places the renderers. **#11** names
  only `src/Pantry/Diagnostic.hs`; its other callers (`pantry catalog
  add`, `pantry store`, `pantry site`, subscriptions) are left out because
  the issue doesn't name their files.
- **Issue references (`#10`) match item IDs (`10`),** so the specs read
  correctly without rewriting. A unit mixing issues from several repos
  would need IDs like `pantry-10`, and then the references would no
  longer match.

## Findings

| Question | Answer |
|---|---|
| Does `## Acceptance` fit? | Yes for the 12 slices and #2: a heading rename. #5 has none, which is fine because it is `done: true`. |
| Does `depends_on` fit? | Yes. The issues' "Depends on" sentences match the trial's table, except #6 (on #11, by the trial's rule). |
| Does `touches` fit? | Yes, as file paths. Some issues name functions but not files, so `touches` needs a little inference. |
| Do parent issues fit? | No. The folder format has no parent; #4 and #5 are `done: true` (decided by the human). |
