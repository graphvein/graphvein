#!/usr/bin/env python3
"""Compare the paths Graphvein claims with the ones the real routers serve.

usage: compare.py OUT   (OUT/cases.json, OUT/index.ndjson, OUT/served.txt)
"""
import collections, json, re, sys

out = sys.argv[1]
served = {int(l.split()[0]): set(l.split()[1:]) for l in open(f"{out}/served.txt") if l[0].isdigit()}
claims = collections.defaultdict(set)
for line in open(f"{out}/index.ndjson"):
    r = json.loads(line)
    if r.get("kind") == "route":
        n = int(re.match(r"cases/c(\d+)/", r["file"])[1])
        claims[n] |= {e["template"] for e in r["attributes"].get("paths") or []}
wrong, claimed, kept, refused = [], 0, 0, collections.Counter()
for line in open(f"{out}/cases.json"):
    c = json.loads(line)
    n = c["case"]
    if n not in served:
        sys.exit(f"case {n} was not run")
    claimed += bool(claims[n])
    if claims[n] - served[n]:
        wrong.append((c, sorted(claims[n]), sorted(served[n])))
    if c["store"] == "nothing" or c["owner"] == "other_struct":
        if claims[n]:
            kept += 1
        else:
            refused[c["owner"] + "/" + c["router"] + "/" + c["writes"]] += 1
print(f"cases {len(served)}, claimed {claimed}, wrong {len(wrong)}; without a store into the struct: claimed {kept}, refused {sum(refused.values())} {dict(refused)}")
for c, got, want in wrong:
    print("WRONG", json.dumps(c), "claimed", got, "served", want)
sys.exit(1 if wrong else 0)
