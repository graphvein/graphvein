# ADR 0144 - Folders left out because of their name

**Status:** Accepted (delegated review, 2026-12-28)
**Date:** 2026-12-27

## Context

The scanner leaves out folders by their name: agent folders, installed
packages, and `build`, `dist`, `target`, `vendor` and a few more. Nothing said
so. A page component in a folder named `build` was missing from the map with
its two API calls, and no page, answer or command mentioned it.

A count of the files Git tracks, in 36 public projects:

| Name | Folders | Source files | Of these the project's own code |
|---|---|---|---|
| `build` | 2 | 5 | 5 |
| `dist` | 1 | 14 | 0 |
| `vendor` | 3 | 177 | 3 |
| agent folders | 1 | 3 | 0 (templates) |

The rule was then tried on 18 further projects. 12 of them, 11
from a held-out sample and the project of the second case below, have no
`build` folder with source. The other 6 were chosen because such a folder was
likely: 5 have 9 folders with 385 source files, by their
names all the project's own code (the build command of a framework, an image
builder, a version package). The rule reads 8 of the 9, with 384 files.

A second case is the opposite: one project keeps whole copies of other
repositories in a folder with a leading dot, 29,504 of its 41,604 files. They
were read as if they were the project.

## Options considered

**Which folders are read.**
1. None, as before. The two largest cases above are lost.
2. Every folder Git tracks source in. It brings back minified output and
   copied libraries: 188 of 199 files in the first count.
3. `build` alone, under tests of its place and content (chosen). It is the one
   name that is an ordinary word for source. `vendor` held the project's own
   code once in 3 folders, too little for a rule.

**How output in a `build` folder is told from source.**
1. By content only. Unminified output has no reliable mark.
2. By place, then by content (chosen). Build tools write beside the package
   file or at the top of the project; source with this name stands among other
   source files. One generated file refuses the whole folder: a half-read
   folder is harder to explain.

**How a user includes a folder.**
1. Any negated line of `.graphveinignore` that matches. `!build/` may stand
   there today for another purpose and would suddenly read much more.
2. A key in `graphvein.yaml`: a second place for the same question.
3. The exact line `!/<path>/` (chosen). It had no effect before.

**Where the facts of a left-out folder are kept.**
1. A new record type: a contract change for a few rows per project.
2. A diagnostic whose message has a fixed form, read back by the package that
   writes it (chosen; the route linkers do the same).

## Decision

- Rows CR-48 to CR-52 of
  [what Graphvein couldn't read](../contract/claims/couldnt-read.md) are the
  rule. `internal/scan/leftout.go` holds it, so the index run, the freshness
  check and the reading of deployment files cannot disagree.
- Every folder left out for its name in which Git tracks source files is named,
  with its reason and, where possible, the line that includes it.
- The reader gets it in layers. First one line with the number of folders and
  what it means: the page, `graphvein index`, the MCP tool `unresolved`. Then
  the folders, those without generated files first. Then the reason and the
  line for each.
- Agent folders, installed packages and copied repositories hold no code of the
  project. They stand at the end of the list and are not in the number. Copied
  repositories get a line of their own in the first layer, with the number of
  their files, because they can be most of what a checkout holds.
- A folder with a leading dot that consists of whole repositories is left out
  like an agent folder.
- Without an answer from Git no folder is read by the new rule, and the line
  says that the folders were not checked.
- `internal/generated` holds the marks of generated files, which the scanner,
  the client linker and the text search share.

## Consequences

- Git is asked once per scan, and only when a folder with such a name is met
  that no ignore rule covers.
- In a `build` folder that is read, or an included folder, a file is read once
  Git tracks it. Elsewhere untracked files are read as before.
- The scan of a folder without Git that holds a `dist` or `target` records one
  more info diagnostic.
- `graphvein project suggest` keeps its own list of folders. It looks for a few
  configuration files by name, which source folders named `build` do not hold,
  and it also runs on folders that were never indexed.

## Known gaps

- A `build` folder whose parent holds only folders is left out and named
  (`internal/build` in one of the 18 projects, one file).
- Committed output in a source folder without any mark of a generator is read
  as source.
- Files in languages Graphvein does not read, such as Vue and Svelte, count
  only where a folder holds nothing else: it is named, without a line to
  include it.
- A file, not a folder, with one of the names is left out without a record.
