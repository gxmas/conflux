# Report

## Built

- internal/cache with Open and Get

## Decisions

- Fixed the cache size at 128 entries: the spec gives no size.

## Deviations

none

## Left out

none

## Overlap

none

## Risks

- The cache is not safe for concurrent writers.

## For review

none

## Owned files

none

## Tests

go test ./internal/cache: pass
