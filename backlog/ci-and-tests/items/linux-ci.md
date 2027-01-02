---
repo: conflux
title: "Run CI on Linux and on the oldest supported git"
touches: [Dockerfile.test, Makefile, .github/workflows]
---
Backlog item. Source: #2, #43 reports.

## Goal

No test has run on Linux or on git 2.38. The default golang:1.27 image is untested (Docker Hub was unreachable), and the CI workflow has never run. #43 already found one git-version difference (`--end-of-options`).

Run the workflow on GitHub, add a job with git 2.38, and fix what fails.

## Acceptance

- CI is green on Linux with the current and the oldest supported git.
- `go build ./...`, `go vet ./...` and `go test ./...` pass.
