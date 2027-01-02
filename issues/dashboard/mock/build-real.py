"""Turn Conflux's event logs into real-run.js. Read-only on Conflux's files.
Run again any time: python3 build-real.py"""
import json, os, re, glob, datetime as D
HERE = os.path.dirname(os.path.abspath(__file__))
RUNS = os.path.expanduser("~/.local/state/conflux/runs/")
ITEMS = os.path.expanduser("~/Projects/pantry/backlog/manifest/items/")
p = lambda s: D.datetime.fromisoformat(s[:19] + "+00:00")
step = {"item.started": "write", "item.finished": "check", "verify.started": "review", "item.queued": "queue"}
back = {"verify.failed", "check.failed", "item.failed", "item.rework"}

def build(run_id, name, limit):
    ev = [json.loads(l) for l in open(RUNS + run_id + "/events.jsonl")]
    t0 = p(ev[0]["t"]); m = lambda e: round((p(e["t"]) - t0).total_seconds() / 60, 2)
    ended = any(e["type"] in ("unit.complete", "unit.cancelled") for e in ev)
    now = m(ev[-1]) if ended else round((D.datetime.now(D.timezone.utc) - t0).total_seconds() / 60, 2)
    I, added, n = {}, {}, 0
    def item(i, title=None, after=None):
        if i in I: return
        f = ITEMS + i + ".md"; s = open(f).read() if os.path.exists(f) else ""
        dep = re.search(r"^depends_on: (.*)$", s, re.M); t = re.search(r'^title: "(.*)"', s, re.M)
        I[i] = dict(id=i, title=title or (t[1] if t else i), after=after if after is not None else (json.loads(dep[1]) if dep else []),
                    state="blocked", attempt=0, cost=0, segs=[], fail=[])
    # An item is part of this run when the run worked on it. Items suggested during the run get a short name.
    for e in ev:
        if e["type"] == "item.proposed":
            n += 1; d = e["data"]; added[d["id"]] = "added-%d" % n
            item(added[d["id"]], d["title"], d["by"]); I[added[d["id"]]].update(slug=d["id"], by=d["by"], born=m(e))
        elif e["type"] == "item.started": item(added.get(e["item"], e["item"]))
    for i in I.values(): i["after"] = [a for a in i["after"] if a in I]
    run = dict(id=name, work="manifest", runid=run_id, real=True, state="done" if ended else "running", elapsed=now, limit=limit, extra=0, asks=[])
    open_, failed = {}, set()
    def sw(i, s, t):
        if i in open_:
            k, a = open_.pop(i)
            if t - a > .05: I[i]["segs"].append([k, a, t])
            if i in failed and I[i]["segs"]: I[i]["fail"].append(I[i]["segs"][-1][2])
        failed.discard(i)
        if s: open_[i] = (s, t); I[i]["state"] = s
    for e in ev:
        t, i, d, k = m(e), added.get(e.get("item"), e.get("item")), e.get("data") or {}, e["type"]
        if k in back and i in I: failed.add(i)
        if k == "item.started": I[i]["attempt"] = d["attempt"]
        if k in step: sw(i, step[k], t)
        elif k == "batch.started":
            for x in d["items"]: sw(added.get(x, x), "merge", t)
        elif k == "item.merged": sw(i, None, t); I[i]["state"] = "done"
        elif k == "cost.spent":
            if i in I: I[i]["cost"] += d["cost_usd"]
            else: run["extra"] += d["cost_usd"]
        elif k == "question.asked":
            run["asks"].append(dict(id=d["id"], at=t, item=added.get(d.get("proposal")), raw=d["text"].replace(os.path.expanduser("~"), "~"), options=d["options"]))
        elif k == "question.answered":
            for q in run["asks"]:
                if q["id"] == d["id"]: q.update(answered=t, answer=d["answer"])
        elif k == "final_check.started": run["final"] = [t, None]
        elif k == "final_check.passed": run["final"] = [run["final"][0], t, "passed"]
        elif k == "final_check.failed": run["final"] = [run["final"][0], t, "failed"]
    for i, (k, a) in open_.items(): I[i]["segs"].append([k, a, now])
    # The run's own report: the branch that holds the result, and each builder's notes.
    rp = RUNS + run_id + "/report.md"
    if os.path.exists(rp):
        txt = open(rp).read(); br = re.search(r"^- Unit branch: ([^,\n]+)", txt, re.M)
        if br: run["branch"] = br[1]
        risks = txt.split("## Risks", 1)[1].split("\n## ", 1)[0] if "## Risks" in txt else ""
        for block in risks.split("\n### ")[1:]:
            i = block.split(":", 1)[0].strip(); i = added.get(i, i)
            if i in I: I[i]["notes"] = [re.sub(r"\s+", " ", b).strip() for b in re.findall(r"^- (.*(?:\n  .*)*)", block, re.M)]
    run["items"] = sorted(I.values(), key=lambda i: (i["id"].startswith("added"), i["id"]))
    print(name, "elapsed", now, run["state"], "cost", round(sum(i["cost"] for i in run["items"]) + run["extra"], 2), "final", run.get("final"), "asks", [(q["at"], q.get("answered"), q["item"]) for q in run["asks"]])
    for i in run["items"]: print(" ", i["id"], i["state"], "attempt", i["attempt"], round(i["cost"], 2), "after", i["after"], "sent back at", i["fail"], i.get("born", ""), "notes", len(i.get("notes", [])))
    return run

out = "// Made by build-real.py from Conflux's event logs. Don't edit by hand.\n"
out += "const REAL=" + json.dumps(build("manifest-20270101-6e48", "manifest", 25), indent=1) + ";\n"
out += "const EARLIER=" + json.dumps(build("manifest-pilot-20270101-f781", "manifest-pilot", 20), indent=1) + ";\n"
open(os.path.join(HERE, "real-run.js"), "w").write(out)
