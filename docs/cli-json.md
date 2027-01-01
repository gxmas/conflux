# conflux --json output

Every `conflux` command takes `--json`. With it, the command prints JSON on
stdout instead of text, for scripts and for the conflux agent skill
(`skill/SKILL.md`). The field names and types below are stable: a later
version may add fields but won't rename or remove these.

Rules that hold for every command:

- On success (exit 0), stdout holds one JSON value, indented with two
  spaces, then a newline. The follow modes (`status --follow`, `watch`)
  print one compact JSON value per line instead, until interrupted.
- On failure (exit 1 for an error, 2 for bad usage), stdout is empty and
  stderr holds the reason as text. The one exception is `answer`: when the
  engine refuses the answer it prints its JSON with `"accepted": false` and
  exits 1.
- Lists are `[]` when empty, never `null`.
- Flags may come before or after the positional arguments, except for
  `answer`, whose flags must come before the run because every word after
  the question ID is part of the answer.

The examples below are checked by `internal/cli/json_test.go`: each
command's output must have the same fields, with the same JSON types, as
its example.

## start

`conflux start --json <unit-folder>` prints the ID of the new run and
`warnings` about its settings (the run starts anyway), such as a cost limit
the agent adapter can't enforce because it reports no cost.

```json start
{
  "run_id": "demo-20261231-1a2b",
  "warnings": []
}
```

## status

`conflux status --json [<run>]` prints every run, or only `<run>`. It reads
the run files and works while the engine is down. `state` is the run's
state: `in_progress`, `waiting`, `stuck`, `final_check`, `complete`,
`paused`, `cancelled`, or `unknown` with `error` set when the run's files
can't be read. An item's `state` is one of `blocked`, `ready`, `running`,
`verifying`, `queued`, `merging`, `merged`, `done`, `waiting` and `dropped`.
`questions` lists every question asked, answered or not. Optional fields,
left out when empty or false: `source_changed` and `error` on a run,
`proposed` on an item. Exit code 1 when a run can't be read; the other runs
are still printed.

`conflux status --follow --json [<run>]` prints the same value, compact,
once at the start and again after each change.

```json status
{
  "runs": [
    {
      "run_id": "demo-20261231-1a2b",
      "unit": "demo",
      "state": "waiting",
      "items": [
        {
          "id": "a",
          "repo": "app",
          "state": "waiting",
          "attempt": 1,
          "worktree": "/home/me/.conflux/worktrees/demo-20261231-1a2b/app/a"
        }
      ],
      "questions": [
        {
          "id": "Q-1",
          "item": "a",
          "text": "Which table?",
          "options": [
            "users",
            "accounts"
          ],
          "recommendation": "accounts",
          "answered": false,
          "answer": ""
        }
      ]
    }
  ]
}
```

## status --report

`conflux status --report --json <run>` builds the run's unit report from
its files, writes it to `path` (the run's `report.md`, replacing the one
written when the run completed, if any) and prints it in `report`, as
Markdown. It works while the engine is down and on a run that hasn't
ended; its sections are, in order: Risks, Summary per repo, Decisions,
Conflicts resolved, Left out, Proposed follow-ups, Questions, Done outside
the unit, Outside actions.

```json status-report
{
  "run_id": "demo-20261231-1a2b",
  "path": "/home/me/.conflux/runs/demo-20261231-1a2b/report.md",
  "report": "# Unit report: demo\n\n- Run: demo-20261231-1a2b\n..."
}
```

## answer

`conflux answer --json <run> <question-id> <answer>` answers a question.
`accepted` is false, with the reason in `reason` and exit code 1, when the
question was already answered or is unknown.

```json answer
{
  "run_id": "demo-20261231-1a2b",
  "question_id": "Q-1",
  "accepted": true,
  "reason": ""
}
```

## pause, resume, cancel, clean

`conflux pause [--now] --json <run>`, `conflux resume --json <run>`,
`conflux cancel --json <run>` and `conflux clean --yes --json <run>` print
the run and what happened to it. `result` is `paused`, `resumed`,
`cancelled` or `cleaned`. `clean --json` needs `--yes`, because the
confirmation question would go to stdout; without it, clean exits 2.

```json pause
{
  "run_id": "demo-20261231-1a2b",
  "result": "paused"
}
```

```json resume
{
  "run_id": "demo-20261231-1a2b",
  "result": "resumed"
}
```

```json cancel
{
  "run_id": "demo-20261231-1a2b",
  "result": "cancelled"
}
```

```json clean
{
  "run_id": "demo-20261231-1a2b",
  "result": "cleaned"
}
```

## watch

`conflux watch --json <run> <item>` follows the agent transcript of the
item's latest attempt and prints one object per line until interrupted.
`event` is `waiting` (no attempt has started; `attempt` is 0), `attempt` (a
new attempt started) or `line` (a line of the transcript, in `text`).
`text` is empty for the other events.

```json watch
{"event":"waiting","attempt":0,"text":""}
{"event":"attempt","attempt":1,"text":""}
{"event":"line","attempt":1,"text":"> Bash: go test ./..."}
```

## export-proposed

`conflux export-proposed --json <run> [--to <dir>]` copies the run's
accepted proposals into `<dir>/items` and lists the files written.

```json export-proposed
{
  "files": [
    "/home/me/units/demo/items/cache.md"
  ]
}
```

## profile init

`conflux profile init --json <repo-dir> [--name <name>] [--write]` prints
the draft profile. `path` is the profile file the draft is for
(`<repo-dir>/.conflux.yaml`), `written` tells whether `--write` created it,
and `draft` is the YAML text.

```json profile-init
{
  "path": "/home/me/src/app/.conflux.yaml",
  "written": false,
  "draft": "version: 1\nbuild: \"go build ./...\"\n"
}
```

## skill install

`conflux skill install --json [--dir <path>] [--force]` writes the skill to
`<path>/SKILL.md` (`~/.claude/skills/conflux/SKILL.md` by default).
`written` is false when the file already held the same text. A file with
other text is left alone and the command exits 1, unless `--force` is
given.

```json skill-install
{
  "path": "/home/me/.claude/skills/conflux/SKILL.md",
  "written": true
}
```

## version

```json version
{
  "version": "0.1.0"
}
```

## serve

`conflux serve --json` accepts the flag and prints nothing on stdout. The
engine logs to stderr.
