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
  unit", with #6 depending on #11. The parent issues #4 and #5 depend on
  their slices (see the misfits below).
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
| #4 | #12, #13, #14, #15, #16 |
| #5 | #6, #7, #8, #9, #10 |

## Issues that did not fit

**#4 and #5 are parent issues, and the folder format has no parents.**
The trial ran only their 12 slices (TRIAL-LOG, "The work unit"). The
GitHub adapter would make a parent the unit itself, but a folder holds
one unit, and the 14-item count asks for both parents as items. They are
transcribed as items that depend on all their slices, so they run last
and check the whole feature against the parent's text. An agent given the
full parent spec could redo work the slices already did. Choices for the
human:

1. Keep them as items (as here), with the parent spec as a final check.
2. Drop them (12 items) and copy each parent's text into the unit goal.
3. Mark them `done: true`, so their text reaches their dependents as
   context. Nothing depends on them, so this only records them.

**#5 has no acceptance section.** Its last sections are "Order and
release" and "Slices". The graph check needs `## Acceptance`, so this is
the only spec with added text: an `## Acceptance` section saying that the
acceptance criteria of #6 to #10 all hold together. It goes with the
choice above; option 2 or 3 removes it.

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
| Does `## Acceptance` fit? | Yes for the 12 slices and #2: a heading rename. No for #5, which has no acceptance criteria. |
| Does `depends_on` fit? | Yes. The issues' "Depends on" sentences match the trial's table, except #6 (on #11, by the trial's rule). |
| Does `touches` fit? | Yes, as file paths. Some issues name functions but not files, so `touches` needs a little inference. |
| Do parent issues fit? | No. The folder format has no parent; #4 and #5 are items depending on their slices until the human chooses. |
