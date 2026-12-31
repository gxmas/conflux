#!/usr/bin/env python3
"""Generates GitHub issue drafts (one parent, one sub-issue per PR) from ../pr-slices.md.

Writes:
  drafts/00-parent.md
  drafts/NN-<slug>.md      one per PR, with front matter: pr, title, blocked_by
  drafts/graph.json        {"<pr>": [<blocked_by prs>]} for create.sh to link and verify
Run from anywhere: python3 generate.py
"""
import json, re, sys
from pathlib import Path

SLUG_MAX_CHARS = 50

here = Path(__file__).resolve().parent
src = (here.parent / "pr-slices.md").read_text()
out = here / "drafts"
out.mkdir(exist_ok=True)
for old in out.glob("*.md"):
    old.unlink()

# Dependency map
dep_map = re.search(r"## Dependency map\s+```text\n(.*?)```", src, re.S).group(1)
deps = {}
for line in dep_map.splitlines():
    m = re.match(r"PR (\d+)\s+(.+?)\s+\(([\d, ]+|none|all)\)", line)
    if not m:
        continue
    n = int(m.group(1))
    dep_spec = m.group(3).strip()
    deps[n] = dep_spec if dep_spec == "all" else ([] if dep_spec == "none" else [int(x) for x in dep_spec.split(",")])
# "all" means: blocked by every PR that nothing else depends on (the sinks)
for n, dep_spec in deps.items():
    if dep_spec == "all":
        used = {x for k, v in deps.items() if k != n and v != "all" for x in v}
        deps[n] = sorted(k for k in deps if k != n and k not in used)

shared = re.search(r"## Shared context \(paste with every PR\)\n\n(.*?)\n\n## ", src, re.S).group(1).strip()

# PR sections
sections = re.split(r"^## PR (\d+): (.+)$", src, flags=re.M)
prs = {}
for i in range(1, len(sections), 3):
    n, title, body = int(sections[i]), sections[i + 1].strip(), sections[i + 2]
    fields, cur = {}, None
    for line in body.splitlines():
        m = re.match(r"- \*\*(Goal|Contract / Interface|Out of scope|Constraints|Verify):\*\*\s*(.*)", line)
        if m:
            cur = m.group(1); fields[cur] = [m.group(2)] if m.group(2) else []
        elif cur and line.startswith("  - "):
            fields[cur].append(line[2:])
    prs[n] = (title, fields)

missing = sorted(set(deps) ^ set(prs))
if missing:
    sys.exit(f"dependency map and sections disagree on PRs: {missing}")

def slug(s):
    return re.sub(r"[^a-z0-9]+", "-", s.lower()).strip("-")[:SLUG_MAX_CHARS]

def block(lines):
    text = "\n".join(lines).strip()
    text = text[:1].upper() + text[1:]
    lines_out = []
    for line in text.splitlines():
        # Real struct tags: a code span holding backticks needs double-backtick delimiters.
        if "'json:" in line and line.count("`") == 2:
            before, code, after = line.split("`")
            line = before + "`` " + code.replace("'json:", "`json:").replace("\"'", "\"`") + " ``" + after
        lines_out.append(line)
    return "\n".join(lines_out)

graph = {}
for n in sorted(prs):
    title, pr_fields = prs[n]
    blocked_by = deps[n]
    graph[str(n)] = blocked_by
    blocked = ", ".join(f"PR {x}" for x in blocked_by) if blocked_by else "nothing"
    body = f"""Part of the Conflux first version (parent issue: {{PARENT}}).

Blocked by: {blocked}. The GitHub "blocked by" links are the record; this line is for readers.

## Goal

{block(pr_fields.get('Goal', []))}

## Contract / Interface

{block(pr_fields.get('Contract / Interface', []))}

## Out of scope

{block(pr_fields.get('Out of scope', []))}

## Constraints

{block(pr_fields.get('Constraints', []))}

## Acceptance

- {block(pr_fields.get('Verify', []))}
- `go build ./...`, `go vet ./...` and `go test ./...` pass on the branch.

## Context

{shared}

Plan: issues/conflux-first-version/ (brief.md, approach.md, verification.md, pr-slices.md).
"""
    fm = f"---\npr: {n}\ntitle: \"PR {n}: {title}\"\nblocked_by: {json.dumps(blocked_by)}\n---\n"
    (out / f"{n:02d}-{slug(title)}.md").write_text(fm + body)

maplines = "\n".join(
    f"- PR {n}: {prs[n][0]}" + (f" (blocked by {', '.join('PR '+str(x) for x in deps[n])})" if deps[n] else "")
    for n in sorted(prs))
parent = f"""---
title: "Implement the first version of Conflux"
---
Build the first version of Conflux: a `conflux` binary in Go, for macOS and Linux, that runs a work unit defined in a folder, spanning one or more git repos, from `conflux start` to local unit branches that are ready and pass the final check across repos. No human is in the loop unless work can't move forward.

Each sub-issue is one pull request. The "blocked by" links between sub-issues form the dependency graph: a sub-issue can start once every issue blocking it is closed.

## Plan and design

- Brief (scope, settled decisions, constraints): `issues/conflux-first-version/brief.md`
- Approach (experiments, build order): `issues/conflux-first-version/approach.md`
- Verification (checks, ending with the Pantry 0.8 replay): `issues/conflux-first-version/verification.md`
- Design: `docs/design/AUTOMATE-WORK-LOCAL-DESIGN.md`

## Shape of the work

- **Spikes:** PR 2 (Claude Code headless contract), PR 3 (git mechanics), PR 7 (Pantry unit as test data).
- **Foundation, one layer per PR:** PRs 1 and 4 to 17.
- **Tracer bullet:** PRs 18 and 19 run a unit end to end with a fake agent.
- **Vertical increments:** PRs 20 to 43 each add one capability on top of the skeleton.
- **Suggested order:** take PRs 25, 26 and 27 right after PR 19, so a real agent runs inside the loop early. Their blocking issues allow it.

## Settled before starting (accepted 2026-12-30)

- `conflux-run` asks the engine for a heavy-step slot over the engine socket (unlike `conflux-agent`), so merge tests keep priority over agent runs. The future OS sandbox must allow that socket.
- PR 32 adds two repo profile fields, `test_paths` and `failed_tests_regex`. When either is missing, the engine reruns the full suite.

## Context for every sub-issue

{shared}

## Sub-issues

{maplines}
"""
(out / "00-parent.md").write_text(parent)
(out / "graph.json").write_text(json.dumps(graph, indent=1) + "\n")

# Acyclicity check
seen, stack = set(), set()
def visit(n):
    if n in stack: sys.exit(f"cycle through PR {n}")
    if n in seen: return
    stack.add(n)
    for d in deps[n]: visit(d)
    stack.discard(n); seen.add(n)
for n in deps: visit(n)
edges = sum(len(v) for v in deps.values())
print(f"wrote {len(prs)} sub-issue drafts + parent to {out}; {edges} blocked-by links; graph is acyclic")
