---
repo: conflux
title: "Package Conflux: signed releases, install.sh and a Homebrew tap"
touches: [.github/workflows, scripts, keys, docs/release.md, README.md, CHANGELOG.md, VERSION, Makefile]
---
Backlog item. Source: the packaging question after the first version.

## Goal

Conflux has no release: users build it from source with `make build`.
Pantry already has a release pipeline (gxmas/pantry:
`.github/workflows/release.yml`, `scripts/{prepare,tag,sign,check}-release.sh`,
`scripts/install.sh`, `docs/release.md`, `keys/minisign.pub`). Copy its
shape, simplified for Go:

- One binary. `conflux-agent` and `conflux-run` are symlinks the engine
  makes to `conflux` (cmd/conflux/main.go), so each tarball holds only
  `conflux` and `LICENSE`.
- Build all four targets (darwin and linux, arm64 and amd64) on one
  Linux runner with `CGO_ENABLED=0` and
  `-ldflags "-X main.version=$VERSION"`. No macOS runners, no manual
  arm64 fallback, no GMP notes.
- A version source the tag is checked against (a `VERSION` file or the
  top of `CHANGELOG.md`), and a `prepare-release.sh` that bumps it.
- Sign every tarball with minisign; publish `.sha256` and `.minisig`
  beside it, and the public key in `keys/minisign.pub`.
- `install.sh` served from `releases/latest/download/install.sh`, which
  picks the platform, checks the checksum (and the signature when
  minisign is present) and installs into `~/.local/bin`.
- A Homebrew formula pushed to a new tap, gxmas/homebrew-conflux, only
  after every tarball is uploaded and signed; its test runs
  `conflux version`.

Needs from the owner: a new minisign key, the `MINISIGN_SECRET_KEY` and
`HOMEBREW_TAP_TOKEN` secrets in gxmas/conflux, and the empty tap repo.
A `release.json` marker is optional, since Conflux has no self update.

Consider GoReleaser instead of hand-written scripts; choose one and say
why in docs/release.md.

## Acceptance

- Pushing a `v*` tag that matches the version source publishes a
  release with four signed tarballs, their checksums and `install.sh`;
  a mismatched tag fails before building.
- `curl ... install.sh | sh` installs a `conflux` whose `conflux version`
  prints the tag's version, on macOS arm64 and Linux amd64.
- `brew install gxmas/conflux/conflux` installs the same version.
- `scripts/check-release.sh <tag>` verifies every checksum and signature.
- docs/release.md gives the release steps; the README's install section
  shows the script, Homebrew and manual download.
- `go build ./...`, `go vet ./...` and `go test ./...` pass.
