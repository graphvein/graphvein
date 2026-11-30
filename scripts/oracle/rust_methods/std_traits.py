#!/usr/bin/env python3
"""Prints the function names declared by the traits of the Rust standard
library (core, alloc, std under rust-src), one per line, sorted: the list
internal/lang/rust/stdtraits.go holds (row RM-2 of
docs/lang/rust-method-calls.md). Reads sources only.

Usage: python3 std_traits.py "$(rustc --print sysroot)/lib/rustlib/src/rust/library"
"""
import os
import re
import sys

TRAIT = re.compile(r'\bpub(?:\([^)]*\))?\s+(?:const\s+)?(?:unsafe\s+)?(?:auto\s+)?trait\s+\w+[^{;]*\{')
TOKEN = re.compile(r'[{}]|\bfn\s+(\w+)')


def main(library):
    names = set()
    for lib in ("core", "alloc", "std"):
        for root, _, files in os.walk(os.path.join(library, lib, "src")):
            for f in files:
                if not f.endswith(".rs"):
                    continue
                with open(os.path.join(root, f), encoding="utf8", errors="replace") as fh:
                    s = re.sub(r"//[^\n]*", "", fh.read())
                for m in TRAIT.finditer(s):
                    i = j = m.end()
                    depth = 1
                    while j < len(s) and depth > 0:
                        depth += {"{": 1, "}": -1}.get(s[j], 0)
                        j += 1
                    depth = 0
                    for t in TOKEN.finditer(s[i:j]):
                        if t.group(0) == "{":
                            depth += 1
                        elif t.group(0) == "}":
                            depth -= 1
                        elif depth == 0:
                            names.add(t.group(1))
    for n in sorted(names):
        print(n)


if __name__ == "__main__":
    main(sys.argv[1])
