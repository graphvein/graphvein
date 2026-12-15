#!/usr/bin/env python3
"""Compares the Rust entry oracle's observations (run.py's OUT/obs.jsonl)
with the round-0 manifest's truth.

Usage: checkmanifest.py MANIFEST OBS > summary.jsonl

At the selected release (the release the probe's Cargo.lock selects) every
truth entry must hold: each served path runs exactly the named handlers
and exits 0, each absent path runs no handler, a program marked
`built: false` is not built, `panics` says whether the runs panic, the
attributes (`hidden`, `aliases`) match clap's built tree, and an MCP
server lists exactly the named tools, each call answering `ran <handler>`.
Exit 1 when any probe disagrees. The other releases' observations are
checked the same way and listed with their differences (to be explained
by the behaviour lines of the Rust API audit (an internal record)).
"""
import json
import sys

SELECTED = {"clap": "4.6.9", "rmcp": "3.11.0"}


def node_at(tree, path):
    n = tree
    for w in path.split():
        nxt = None
        for c in n.get("children", []):
            if c["name"] == w or w in c.get("aliases", []):
                nxt = c
                break
        if nxt is None:
            return None
        n = nxt
    return n


def check_entry(t, obs, profile):
    """Problems of one truth entry against the observations of one build."""
    probs = []
    mine = [o for o in obs if o.get("program") == t["program"] and o.get("profile") == profile and o.get("features") == t["features"]]
    errs = [o for o in obs if o.get("profile") == profile and o.get("features") == t["features"] and ("build_error" in o or "error" in o)]
    if errs:
        return ["build failed: " + (errs[0].get("build_error") or errs[0].get("error", ""))[-300:]]
    if t.get("built") is False:
        if not any(o.get("built") is False for o in mine):
            probs.append("program %s was built" % t["bin"])
        return probs
    if any(o.get("built") is False for o in mine):
        return ["program %s was not built" % t["bin"]]
    if t["kind"] == "rmcp":
        runs = [o for o in mine if "mcp" in o]
        if not runs:
            return ["no MCP run"]
        o = runs[0]
        listed = {}
        for l in o["mcp"]:
            if "tool" in l:
                texts = [c.get("text", "") for c in (l.get("result") or {}).get("content", []) if isinstance(c, dict)]
                listed[l["tool"]] = texts
            elif "list_error" in l or "client_error" in l:
                probs.append("client: %s" % l)
        want = t.get("tools", {})
        if set(listed) != set(want):
            probs.append("tools %s, want %s" % (sorted(listed), sorted(want)))
        for name, h in want.items():
            if name in listed and ("ran " + h) not in listed[name]:
                probs.append("tool %s answered %s, want ran %s" % (name, listed[name], h))
        for name in t.get("absent", []):
            if name in listed:
                probs.append("tool %s listed" % name)
        for name, attrs in t.get("attributes", {}).items():
            pass
        return probs
    runs = {o["path"]: o for o in mine if "path" in o}
    for p, h in t.get("served", {}).items():
        want = h if isinstance(h, list) else [h]
        o = runs.get(p)
        if o is None:
            probs.append("path %r not run" % p)
        elif o.get("timeout"):
            probs.append("path %r timed out" % p)
        elif o["ran"] != want or o["exit"] != 0:
            probs.append("path %r ran %s exit %s, want %s" % (p, o["ran"], o["exit"], want))
    for p in t.get("absent", []):
        o = runs.get(p)
        if o is None:
            probs.append("path %r not run" % p)
        elif o.get("ran"):
            probs.append("path %r ran %s, want none" % (p, o["ran"]))
    if "panics" in t:
        for p, o in runs.items():
            if p in t.get("served", {}) or p in t.get("absent", []):
                if bool(o.get("panic")) != t["panics"]:
                    probs.append("path %r panic %s, want %s" % (p, o.get("panic"), t["panics"]))
    attrs = t.get("attributes", {})
    trees = [o for o in mine if "tree" in o and o["tree"]]
    if attrs and any(k in a for a in attrs.values() for k in ("hidden", "aliases")):
        if not trees or "tree" not in trees[0]["tree"]:
            probs.append("no tree for attributes")
        else:
            tree = trees[0]["tree"]["tree"]
            for p, a in attrs.items():
                n = node_at(tree, p)
                if n is None:
                    probs.append("tree has no %r" % p)
                    continue
                if "hidden" in a and n["hidden"] != a["hidden"]:
                    probs.append("%r hidden %s, want %s" % (p, n["hidden"], a["hidden"]))
                if "aliases" in a and sorted(n["aliases"]) != sorted(a["aliases"]):
                    probs.append("%r aliases %s, want %s" % (p, n["aliases"], a["aliases"]))
    for p, a in attrs.items():
        if "runnable" in a:
            ok = p in t.get("served", {}) if a["runnable"] else p in t.get("absent", [])
            if not ok:
                probs.append("runnable of %r is not stated by served/absent" % p)
    return probs


def check(probe, obs):
    probs = []
    for t in probe["truth"]:
        profiles = ["debug", "release"] if t["profile"] == "both" else [t["profile"]]
        for pr in profiles:
            for x in check_entry(t, obs, pr):
                probs.append("%s %s %s: %s" % (t["bin"], pr, ",".join(t["features"]) or "default", x))
    return probs


def main():
    manifest = [json.loads(l) for l in open(sys.argv[1])]
    obs = [json.loads(l) for l in open(sys.argv[2])]
    bad = 0
    for p in manifest:
        mine = [o for o in obs if o["probe"] == p["id"]]
        runs = {}
        for o in mine:
            runs.setdefault((o["lib"], o["release"]), []).append(o)
        sel = [k for k in runs if k[1] == SELECTED.get(k[0])] or ([k for k in runs][:1] if p.get("pinned") else [])
        if not sel:
            print(json.dumps({"id": p["id"], "confirmed": False, "problems": ["no run at the selected release"]}))
            bad += 1
            continue
        probs = check(p, runs[sel[0]])
        other, differing = [], []
        for k in sorted(runs):
            if k == sel[0]:
                continue
            other.append("%s@%s" % k)
            d = check(p, runs[k])
            if d:
                differing.append({"release": "%s@%s" % k, "problems": d})
        if probs:
            bad += 1
        print(json.dumps({"id": p["id"], "confirmed": not probs, "selected": "%s@%s" % sel[0], "problems": probs,
                          "other_lines": other, "other_lines_differing": differing}, ensure_ascii=False))
    sys.exit(1 if bad else 0)


if __name__ == "__main__":
    main()
