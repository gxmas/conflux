# Conflux

Conflux is a Go tool that runs a work unit the workflow 1 way. A work unit
is a graph of items that may span several repositories. Conflux runs the
ready items in parallel, each in its own git worktree with a coding agent,
and merges finished items into a unit branch per repository. A person is
brought in only when work can't move forward.

**Status: pre-release.** Nothing here is stable yet. The only command so
far is `conflux version`.

## Build

```sh
make build          # writes bin/conflux
./bin/conflux version
make test vet
```

Set the version string with `make build VERSION=v0.1.0`. It defaults to
`dev`.

## Design and plan

- [docs/design/](docs/design/): the design documents and the trial log.
- [issues/](issues/): the first-version plan. The work is tracked as
  sub-issues of [issue #1](https://github.com/gxmas/conflux/issues/1).

## License

MIT. See [LICENSE](LICENSE).
