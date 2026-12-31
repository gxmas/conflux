# Experiments

Small experiments run before the code that depends on them. Each one has
a script under `scripts/experiments/` and a doc here that ends with a
Findings table.

| Experiment | Doc | What it settles |
|---|---|---|
| E1: Claude Code headless contract | [e1-claude-headless.md](e1-claude-headless.md) | Session IDs, deny rules in `-p` mode, resume after an interrupt, cost reporting, `--max-budget-usd`. Used by the Claude Code adapter. |
| E2: git mechanics | [e2-git.md](e2-git.md) | `merge-tree` output, which merge commands run hooks, compare-and-swap `update-ref`, worktree listing, copy-on-write copies. Used by the git layer. |

E3, the Pantry 0.8 unit folder, is test data under `testdata/units/`; its
findings are in [e3-pantry-unit.md](e3-pantry-unit.md).
