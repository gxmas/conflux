# Conflux

Conflux is a Go tool that runs a work unit the workflow 1 way. A work unit
is a graph of items that may span several repositories. Conflux runs the
ready items in parallel, each in its own git worktree with a coding agent,
and merges finished items into a unit branch per repository. A person is
brought in only when work can't move forward.

**Status: pre-release.** Nothing here is stable yet.

## Use

Run `conflux` with no arguments for the list of commands. The main ones:

```sh
conflux start <unit-folder>          # start a run; the engine starts itself
conflux status [--follow] [<run>]    # runs, items and questions
conflux answer <run> <question-id> <answer>
conflux pause [--now] <run>  |  conflux resume <run>  |  conflux cancel <run>
conflux status --report <run>        # the unit report
conflux clean [--yes] <run>          # remove a complete or cancelled run
conflux profile init <repo-dir>      # draft a repo profile (.conflux.yaml)
conflux skill install                # install the agent skill
```

Every command takes `--json`; the outputs are in
[docs/cli-json.md](docs/cli-json.md). The agent skill is
[skill/SKILL.md](skill/SKILL.md).

## Build

```sh
make build          # writes bin/conflux
./bin/conflux version
make test vet
```

Set the version string with `make build VERSION=v0.1.0`. It defaults to
`dev`.

## Design and plan

- [docs/design/](docs/design/): the design documents and the trial logs
  (`TRIAL-LOG.md` for the Pantry trial, `TRIAL-LOG-conflux.md` for
  building Conflux itself).
- [docs/replay-pantry-0.8.md](docs/replay-pantry-0.8.md): how to replay the
  Pantry 0.8 unit with Conflux.
- [issues/](issues/): the first-version plan. The work is tracked as
  sub-issues of [issue #1](https://github.com/gxmas/conflux/issues/1).

## License

MIT. See [LICENSE](LICENSE).
