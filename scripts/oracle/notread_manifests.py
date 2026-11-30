"""Manifest oracle of T096 (docs/extract/frameworks-not-read.md, rows FN-M3
and FN-M5). Opt-in, never run by CI.

Reads every requirements*.txt and Cargo.toml of the fixture copies given
as the arguments before the last (frameworks-not-read and
frameworks-not-read-forms) and writes, as JSON to the last argument, the
names each declares, keyed `<fixture>/<path>`:

- requirements: pip's own parse_requirements (pip/_internal/req/req_file.py:
  join_lines, ignore_comments, option lines), each requirement named by
  packaging's PEP 508 parser; a line it cannot parse as PEP 508 (a bare
  URL or path) names nothing. `-r` and `-c` lines are removed first: row
  FN-M3 does not follow includes.
- Cargo.toml: `cargo metadata --offline --no-deps` in a scratch copy (a
  src/lib.rs added), the package name of every dependency; null when Cargo
  refuses the manifest.

No fixture code runs; Cargo reads manifests only.
"""

import json
import os
import shutil
import subprocess
import sys
import tempfile

from pip._internal.network.session import PipSession
from pip._internal.req.req_file import parse_requirements
from pip._vendor.packaging.requirements import Requirement


def requirement_names(path, scratch):
    with open(path, encoding="utf-8") as f:
        lines = f.read().split("\n")
    kept = [l for l in lines if not l.strip().startswith(("-r", "-c", "--requirement", "--constraint"))]
    copy = os.path.join(scratch, "requirements.txt")
    with open(copy, "w", encoding="utf-8") as f:
        f.write("\n".join(kept))
    names = []
    for parsed in parse_requirements(copy, session=PipSession()):
        if parsed.is_editable:
            continue
        try:
            names.append(Requirement(parsed.requirement).name)
        except Exception:
            pass
    return sorted(names)


def cargo_names(path, scratch):
    work = os.path.join(scratch, "crate")
    shutil.rmtree(work, ignore_errors=True)
    os.makedirs(os.path.join(work, "src"))
    shutil.copy(path, os.path.join(work, "Cargo.toml"))
    open(os.path.join(work, "src", "lib.rs"), "w").close()
    env = dict(os.environ, CARGO_HOME=os.path.join(scratch, "cargo-home"))
    run = subprocess.run(["cargo", "metadata", "--offline", "--no-deps", "--format-version", "1"],
                         cwd=work, env=env, capture_output=True, text=True)
    if run.returncode != 0:
        return None
    meta = json.loads(run.stdout)
    return sorted(d["name"] for d in meta["packages"][0]["dependencies"])


def main():
    roots, out = sys.argv[1:-1], sys.argv[-1]
    result = {"requirements": {}, "cargo": {}}
    with tempfile.TemporaryDirectory() as scratch:
        for root, dirpath, files in sorted((r, d, f) for r in roots for d, _, f in os.walk(r)):
            for name in sorted(files):
                full = os.path.join(dirpath, name)
                rel = os.path.basename(root) + "/" + os.path.relpath(full, root).replace(os.sep, "/")
                if name.startswith("requirements") and name.endswith(".txt"):
                    result["requirements"][rel] = requirement_names(full, scratch)
                elif name == "Cargo.toml":
                    result["cargo"][rel] = cargo_names(full, scratch)
    with open(out, "w", encoding="utf-8") as f:
        json.dump(result, f, indent=2, sort_keys=True)
        f.write("\n")


main()
