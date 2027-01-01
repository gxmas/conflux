# Report

## Built

- Reader that falls back to the store on a miss

## Decisions

none

## Deviations

- Reads go through Get, not a new Peek: Peek would duplicate Get.

## Left out

- Display width of cached entries: proposed as display-width.

## Overlap

- a: both touch internal/cache/cache.go

## Risks

- A miss storm can load the store.
- Entries never expire.

## For review

None.

## Owned files

none

## Tests

none
