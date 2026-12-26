"""Fills content/comparison.json from the tables of a benchmark run.

    python3 site/tools/comparison.py TABLES.md QUESTIONS.json \
        --tool graphvein=Graphvein --tool cbm=codebase-memory-mcp ... \
        --verdict correct=right ... [--fact run-date="3 January 2027" ...]

TABLES.md is what the runner's `tables` command writes. It gives the verdict
per question, the items per kind, and tokens and cost, which are means. QUESTIONS.json holds
the questions, each with id, kind, repo and ask. --tool and
--verdict say which name of the run is which name in comparison.json. Nothing
is guessed: a name without a mapping stops the script. Projects of the
questions are matched by the last part of their name.
"""
import argparse
import json
import pathlib
import re
import sys


def tables(text):
    """{heading: [table, ...]}, a table being a list of rows keyed by column."""
    out, head = {}, ""
    rows = []
    for line in text.splitlines() + [""]:
        if line.startswith("|"):
            rows.append([c.strip() for c in line.strip().strip("|").split("|")])
            continue
        if rows:
            out.setdefault(head, []).append([dict(zip(rows[0], r)) for r in rows[2:]])
            rows = []
        if line.startswith("## "):
            head = line[3:].strip()
    return out


def number(text):
    return float(re.sub(r"[,$ ]", "", text) or 0)


def pairs(values, what):
    out = {}
    for v in values:
        key, sep, name = v.partition("=")
        if not sep:
            sys.exit(f"{what} {v}: write it as name=name")
        out[key] = name
    return out


def fill(data, text, questions, tool, verdict, facts):
    t = tables(text)
    known = {x["name"]: x for x in data["tools"]}
    if set(tool.values()) != set(known):
        sys.exit(f"--tool must name each of {', '.join(known)} once")
    if "**Not complete.**" in text:
        sys.exit("the run is not complete")

    def word(cell):
        w = cell.removesuffix(" (split)")
        if w not in verdict:
            sys.exit(f"no --verdict for {w!r}")
        return verdict[w]

    got = {r["question"]: {tool[k]: word(r[k]) for k in tool} for r in t["Verdict per question"][0]}
    projects = {p["name"].split("/")[-1]: p["name"] for p in data["projects"]}
    data["questions"] = []
    for q in questions:
        if q["id"] not in got:
            sys.exit(f"question {q['id']} has no verdict")
        repo = q["repo"].split("/")[-1]
        data["questions"].append({"id": q["id"], "kind": q["kind"], "project": projects[repo],
                                  "text": q["ask"], "outcomes": got[q["id"]]})

    for x in known.values():
        x["items"] = {}
    for r in t["Items"][0]:
        if r["kind"] != "all":
            known[tool[r["tool"]]]["items"][r["kind"]] = {
                "right": int(number(r["true"])), "missed": int(number(r["missed"])),
                "wrong": int(number(r["false"])), "struck": int(number(r["unsupported, struck"]))}

    cost = t["Tokens and cost"]
    same = {r["tool"]: r for r in cost[1]} if len(cost) > 1 else {}
    for r in cost[0]:
        spent = lambda tokens, usd: {"tokens": round(tokens), "usd": round(usd, 4)}
        per = lambda column: number(r[column]) if re.match(r"[$\d]", r[column]) else 0
        s = same.get(r["tool"])
        known[tool[r["tool"]]]["cost"] = {
            "answer": spent(number(r["all"]), number(r["USD"])),
            "right": spent(per("all per correct answer"), per("USD per correct answer")),
            "same": spent(number(s["mean of all tokens"]), number(s["mean USD"])) if s else spent(0, 0)}
    m = re.search(r"Only the (\d+) answers in which every tool was correct", text)
    data["same_right"] = int(m.group(1)) if m else 0

    ids = {f["id"]: f for f in data["facts"]}
    for k, v in facts.items():
        if k not in ids:
            sys.exit(f"no fact {k}")
        ids[k]["value"] = v
    return data


def main():
    p = argparse.ArgumentParser(description=__doc__, formatter_class=argparse.RawDescriptionHelpFormatter)
    p.add_argument("tables", type=pathlib.Path)
    p.add_argument("questions", type=pathlib.Path)
    p.add_argument("--tool", action="append", default=[])
    p.add_argument("--verdict", action="append", default=[])
    p.add_argument("--fact", action="append", default=[])
    p.add_argument("--file", type=pathlib.Path, default=pathlib.Path(__file__).parent.parent / "content/comparison.json")
    a = p.parse_args()
    q = json.loads(a.questions.read_text("utf-8"))
    q = q["questions"] if isinstance(q, dict) else q
    data = fill(json.loads(a.file.read_text("utf-8")), a.tables.read_text("utf-8"), q,
                pairs(a.tool, "--tool"), pairs(a.verdict, "--verdict"), pairs(a.fact, "--fact"))
    a.file.write_text(json.dumps(data, indent=2, ensure_ascii=False) + "\n", "utf-8")
    print(f"{len(data['questions'])} questions, {len(data['tools'])} tools written to {a.file}")


if __name__ == "__main__":
    main()
