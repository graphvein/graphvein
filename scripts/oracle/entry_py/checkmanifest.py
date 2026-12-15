"""checkmanifest.py: compare the oracle's observations with a round-0 manifest.

Usage: python3 checkmanifest.py MANIFEST OUT/truth.jsonl [--update OUT_MANIFEST]

For every probe the observations at the selected release must equal the
manifest's truth (exit 1 on any disagreement); the releases of the other
behaviour lines whose observations differ are listed (each must be one the
audit's behaviour lines predict, recorded in the manifest's
`oracle_runs.other_lines_differing`). With --update, writes the manifest
with `oracle` (`confirmed` or `disagrees`) and `oracle_runs` filled from
the observations.

Truth entries (one per program and environment):

- click/typer (`kind` `click` or `typer`): `served` {path: handler}, the
  handler the run of that path must end with (the last `ran <name>` line,
  exit 0), or null (a group that runs no handler: nothing ran); a list is
  the exact sequence of `ran` lines; `absent` [path]: the run fails (exit
  not 0) and nothing ran; `throws` "Type": every run ends with that error
  (or a SystemExit with that text) and nothing ran; `attributes` {path:
  {hidden, deprecated}} as the walk lists them.
- mcp (`kind` `mcp`): `tools` {name: handler}: listed at the program's run
  and the call printed `ran handler` (null: listed, the handler is not
  compared); `absent` [name]: not listed; `after` [names]: the listing
  after one call of each tool; `throws` "Type": no server was observed and
  the process ended with that error; `attributes` {name: {title,
  read_only, destructive}}.
"""
import collections
import json
import sys


def check_cli(t, o):
    problems = []
    runs = o.get("runs", {})
    if t.get("throws"):
        for p, r in runs.items():
            if r["exit"] == 0 or r["ran"] or t["throws"] not in (r.get("err") or ""):
                problems.append(f"path {p!r}: expected {t['throws']}, got exit {r['exit']} ran {r['ran']} err {r.get('err')!r}")
        return problems
    for p, h in (t.get("served") or {}).items():
        r = runs.get(p)
        if r is None:
            problems.append(f"path {p!r} not run")
            continue
        if isinstance(h, list):
            if r["ran"] != h:
                problems.append(f"path {p!r}: ran {r['ran']}, want {h}")
        elif h is None:
            if r["ran"]:
                problems.append(f"path {p!r}: ran {r['ran']}, want nothing")
        elif not r["ran"] or r["ran"][-1] != h or r["exit"] != 0:
            problems.append(f"path {p!r}: exit {r['exit']} ran {r['ran']} err {r.get('err')!r}, want {h}")
    for p in t.get("absent") or []:
        r = runs.get(p)
        if r is None or r["exit"] == 0 or r["ran"]:
            problems.append(f"absent path {p!r}: {r}")
    if t.get("attributes"):
        cmds = {c["path"]: c for c in (o.get("walk") or {}).get("commands", [])}
        for p, a in t["attributes"].items():
            c = cmds.get(p)
            for k, v in a.items():
                if c is None or c.get(k) != v:
                    problems.append(f"attribute {k} of {p!r}: {None if c is None else c.get(k)}, want {v}")
    return problems


def check_mcp(t, o):
    problems = []
    r = o.get("runs", {}).get("", {})
    srv = r.get("server")
    if t.get("throws"):
        text = json.dumps(srv) + " " + (r.get("err") or "")
        if srv and srv.get("first") is not None or t["throws"] not in text:
            problems.append(f"expected {t['throws']}, got {srv} err {r.get('err')!r}")
        return problems
    if not srv or srv.get("first") is None:
        return [f"no server observed: {srv} exit {r.get('exit')} err {r.get('err')!r}"]
    first = srv["first"]
    for name, h in (t.get("tools") or {}).items():
        if name not in first:
            problems.append(f"tool {name!r} not listed ({sorted(first)})")
            continue
        if h is not None:
            ran = srv["calls"].get(name, {}).get("ran", [])
            if not ran or ran[-1] != h:
                problems.append(f"tool {name!r}: ran {ran}, want {h}")
    for name in t.get("absent") or []:
        if name in first:
            problems.append(f"tool {name!r} listed")
    if t.get("exact", True) and t.get("tools") is not None and set(first) != set(t["tools"]):
        problems.append(f"listing {sorted(first)}, want exactly {sorted(t['tools'])}")
    if t.get("after") is not None and srv.get("after") != sorted(t["after"]):
        problems.append(f"after calls {srv.get('after')}, want {sorted(t['after'])}")
    for name, a in (t.get("attributes") or {}).items():
        for k, v in a.items():
            if first.get(name, {}).get(k) != v:
                problems.append(f"{k} of {name!r}: {first.get(name, {}).get(k)}, want {v}")
    return problems


def main(argv):
    manifest = [json.loads(ln) for ln in open(argv[1], encoding="utf-8") if ln.strip()]
    obs = collections.defaultdict(list)
    for ln in open(argv[2], encoding="utf-8"):
        if ln.strip():
            r = json.loads(ln)
            obs[r["id"]].append(r)
    bad = 0
    for p in manifest:
        rows = obs.get(p["id"], [])
        if not rows:
            print(f"{p['id']}: no observation")
            bad += 1
            p["oracle"] = "not run"
            continue
        sel_problems, differing, sel, other = [], set(), set(), set()
        for r in rows:
            if "error" in r and "entry" not in r:
                sel_problems.append(r["error"])
                continue
            t = p["truth"][r["entry"]]
            probs = check_mcp(t, r) if t["kind"] == "mcp" else check_cli(t, r)
            if r["selected"]:
                sel.add(r["release"])
                sel_problems += [f"{r['release']} entry {r['entry']}: {x}" for x in probs]
            else:
                other.add(r["release"])
                if probs:
                    differing.add(r["release"])
        if sel_problems:
            bad += 1
            print(f"{p['id']}: DISAGREES")
            for x in sel_problems:
                print(f"  {x}")
        runs = p.setdefault("oracle_runs", {})
        runs["selected_release"] = sorted(sel)
        runs["other_lines"] = sorted(other)
        runs["other_lines_differing"] = sorted(differing)
        p["oracle"] = "disagrees" if sel_problems else "confirmed"
        if differing:
            print(f"{p['id']}: other lines differ: {', '.join(sorted(differing))}")
    if "--update" in argv:
        with open(argv[argv.index("--update") + 1], "w", encoding="utf-8") as f:
            for p in manifest:
                f.write(json.dumps(p, ensure_ascii=False) + "\n")
    print(f"checkmanifest: {len(manifest)} probes, {bad} not confirmed")
    sys.exit(1 if bad else 0)


if __name__ == "__main__":
    main(sys.argv)
