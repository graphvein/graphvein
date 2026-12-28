# ADR 0132 - The understanding layer and its storage

**Status:** Accepted (delegated review, 2026-12-28). Built so far: the overview page, kept in one file, and `understanding.allow`
**Date:** 2026-12-27

## Context

Graphvein reads code by fixed rules. Some questions it leaves open can be
answered by a model: the text a variable holds, the routes of a language
Graphvein does not read, what a service is for. Such answers are useful and can
be wrong, so three things must hold:

- a reader sees at once which statement rests on a model;
- no fact changes because a model said something else;
- everything works without a model, and that is the default.

Answers also differ from the index in what they cost. An index can be made
again in seconds or minutes. An answer costs money or a plan's limits, and a
person's decision cannot be computed at all.

## Options considered

**Where the answers are kept.**

1. *In the index, as nodes and edges with another provenance.* Every view would
   show them without new code. But a view that forgets the provenance shows a
   guess as a fact, an index run removes what it did not write, and the contract
   ([v1](../contract/v1.md)) would carry statements that are not from code.
2. *In tables of their own in the index store.* No mixing. But users reset an
   index by deleting `index.db`, an index run holds the only write place of a
   SQLite file until it commits, and a new table makes older programs refuse the
   index.
3. *In a second store beside the index* (chosen). It survives a reset, can be
   written during an index run, and can be deleted alone.
4. *In files in the repository.* Reviewable and shared by Git. But answers
   change with every run and would fill pull requests, and Graphvein writes
   nothing into a repository by itself.

**When the answers meet the facts.**

1. *At the index run*, as declarations do. A new answer would need a run, and
   hiding the layer another one.
2. *When a view is read* (chosen). Links that rest on an answer are made by the
   linkers over the stored facts plus the answers, after each submission and
   each index run, and kept in the second store.

## Decision

**A second store.** `records.db` beside `index.db`; with Postgres, tables of its
own with a schema version of its own. Both are behind the `store` interface.
It holds what cannot be computed from the code again:

| Table | Content |
|---|---|
| `answers` | accepted answers and pages: task, form, content, source, agent and model as reported, run, date |
| `anchors` | the places an answer or a decision rests on: identity, content hash, hash and number of the lines handed out |
| `runs` | a series of submissions, to be removed as a whole |
| `derived_links` | links the linkers made with an answer; rebuilt, never edited |
| `decisions` | what people decided ([ADR 0135](0135-decisions-and-decision-records.md)) |

`graphvein store move`, `list` and the portable copy handle both files. A store
without `records.db` is a normal store.

**Facts stay untouched.** Nothing of this layer enters the index, the contract
stream, the change journal or the fact cache. With the layer hidden, every view
and answer is byte for byte what it is without `records.db`.

**Precedence:** the user's choice, then a fact, then what Graphvein inferred,
then the agent's answer. Where Graphvein and the agent differ, Graphvein's
answer is shown and the agent's stands beside it. The user can choose either;
the choice is asked again when the code under it changes. An agent's answer
never removes a warning or an unknown that Graphvein lists.

**One look.** "read by your agent", for pages "Written by your agent", with one
icon and one line style in every view, legend, answer and export. JSON answers
carry `read_by: "agent"`. Counts are kept apart from Graphvein's. An answer the
user accepted is "declared by you, suggested by your agent". No answer carries
a confidence number of a model, and Graphvein publishes no accuracy figure for
models; where both read the same places in one run, it shows the plain count for
that run.

**Staleness.** An anchor is current while its identity has the same content
hash, or while all lines that were handed out for it still stand, unchanged and
exactly once, in the changed node. The quotes of an answer are not enough: a new
line above a quoted one can change its meaning. The store keeps the hash of the
lines, not the source. Otherwise the answer is outdated: a page's statement stays and is marked; an
answer that made a link makes none any more. Line numbers are always taken from
the current index. Where Graphvein comes to read the same place itself, its
answer replaces the agent's.

**Settings.** What a person wants is kept on their machine, per repository: Off
(the default), Overview, Gaps, Other languages, All languages, Everything, or
single switches. `graphvein.yaml` says the most that is allowed:

```yaml
understanding:
  allow: off   # off, overview, gaps, other_languages, all_languages, everything
```

It can only restrict. A repository cannot turn anything on. One switch per
browser hides the layer without deleting it; `--facts-only` does so for the MCP
server and the exports.

**Teams.** In Postgres, answers and decisions are shared and found by identity
and content hash, so a colleague on another commit sees them wherever the code
is the same. Presets, limits, keys and the switch stay personal.

**First step.** Before `records.db` exists, the overview page alone is kept in
one file, `overview-page.json`, in the folder of the index. The store takes it
in when it is first created.

## Consequences

- Views read two stores and join them in Go by identity. The number of answers
  is far smaller than the number of nodes.
- "Nothing of a model is in the index" can be checked by looking at the files.
- Two files to move, copy and back up. The commands for it change once.
- Every view needs a place for the label before it can show an answer. A view
  without one shows nothing of the layer.
- The layer has no use for the provenance values `assessment` and
  `agent_proposed` that the architecture document names for edges. They leave it.

## Known gaps

- With SQLite, answers are not shared between people.
- A route's content hash covers its registration and not its handler. The table
  of task kinds names the anchors each kind needs.
- A node that is renamed or moved to another file loses its answers: its
  identity changes.
- Whether the person whose preset is Off sees answers from a shared store is
  open. The proposal: not until they choose "Show".
