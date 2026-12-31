# Handoff: building the Conflux first version

Paste the prompt below into a fresh coding-agent session started in
`~/Perso/github/gxmas/conflux`.

---

We're building Conflux, a Go tool that runs a work unit (a graph of items
that may span several repos) the workflow 1 way: ready items run in
parallel in their own worktrees with coding agents, and finished items
merge into a unit branch per repo, with no human in the loop unless work
can't move forward.

The design and the first-version plan are done. Read, in this order:

1. `issues/conflux-first-version/brief.md`: what the first version
   includes and leaves out, settled decisions, constraints. Folders only as
   the unit source; GitHub and GitHub Enterprise are intended later
   sources and must not be blocked.
2. `issues/conflux-first-version/approach.md`: experiments E1 to E3 and the
   build order.
3. GitHub issue https://github.com/gxmas/conflux/issues/1: the work,
   as one sub-issue per pull request (PR N is issue #N+1), with "blocked
   by" links forming the dependency graph. The issues are the record to
   work from; read them with `gh issue view <n> --repo gxmas/conflux`.
   The parent lists two open points to confirm before starting.
   (`issues/conflux-first-version/pr-slices.md` is the original they were
   generated from.)
4. `issues/conflux-first-version/verification.md`: the checks, ending with
   the Pantry 0.8 replay.
5. `docs/design/AUTOMATE-WORK-LOCAL-DESIGN.md`: every design decision, for detail. Its
   "Open follow-ups" lists what the design left open.
6. `docs/design/TRIAL-LOG.md`, `AUTOMATE-WORK-LOCAL-USE-CASE.md` and
   `AUTOMATE-WORK-LOCAL.md` (same folder): background and test references.

Treat settled decisions as fixed unless I reopen one. If something looks
wrong or contradicts the trial log, say so and ask; don't change it
silently.

Next steps:

1. Confirm with me the two open points in issue #1. The code goes in
   this repo, with Go module `github.com/gxmas/conflux` (remote
   `origin`).
2. Then work through the sub-issues of #1. A sub-issue can start once
   every issue blocking it is closed. Start one only when I say so, and
   close it from its pull request with `Closes #<n>`.
