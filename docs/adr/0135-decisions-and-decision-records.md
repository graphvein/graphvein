# ADR 0135 - Decisions and decision records

**Status:** Accepted (delegated review, 2026-12-28). Built so far: the reader of records kept as files and its declaration
**Date:** 2026-12-27

## Context

Two things are called decisions. Teams write **decision records** into their
repositories. And people will decide things **in Graphvein**: this risk is
accepted, this answer is the right one, this rule holds here. Both have a
subject, a reason, a date and a place in the code, and a reader wants them in
one place.

The architecture document planned "dispositions" for risks and "rationale" with
two sources. Built one by one, risks, choices and rules would each get a table,
an author field and a way to go stale.

A count over 3,257 records of 23 public projects shows how teams write them: the
title can be read from fixed places in 93%, the status in 76% and the date in
60%; a third of the statuses do not start with a word of agreed meaning; about
half of the records that share a repository with the code name a file.

## Options considered

**One store or several.**

1. *A table per feature* (risks, choices, rules).
2. *One shape for every decision, with the feature as a field* (chosen).
3. *Everything as decision record files.* A choice between two answers about a
   route is no document, and a tool that writes hundreds of files into a
   repository is not wanted.

**What Graphvein does with the team's records.**

1. *Copy them into the store.* Two versions of one text.
2. *Read them at each index run and link to them* (chosen). The file stays the
   source.

## Decision

**Team records are read, never written.** The indexer reads title, status and
date from an exact row or says "status not read". The status is shown as the
team wrote it. A project may declare that the records of a folder count as
accepted:

```yaml
decisions:
  accepted_folders: [docs/adr]
```

It is off by default and labelled "declared by you". A record's own status wins,
and a record that says it was replaced is shown as replaced. The rows are in the
claim contract of the decision record reader.

**Decisions made in Graphvein** have one shape, in the table `decisions` of
[ADR 0132](0132-understanding-layer-and-its-storage.md)'s store:

| Field | Meaning |
|---|---|
| `kind` | `risk`, `choice`, `rule`, `reason`; a closed list |
| `subject` | what it is about: the risk, the place and property, the rule |
| `verdict` | from a closed list per kind, for example accepted, to fix, not a risk; this answer; active, off |
| `reason` | the person's words; required for an accepted risk |
| `author`, `date` | the name shown and changeable in the form, proposed from the repository's Git settings; no e-mail address |
| `anchors` | the places it stands on, as in ADR 0132 |
| `source` | a team record, document or agent answer it came from, linked and not copied |
| `replaces` | an earlier decision |

A decision is never edited or deleted: a new one replaces it, and the history
stays readable. "Undo" is a decision too.

**When the code changes,** a decision whose anchor is no longer current (the rule
of ADR 0132) stops applying. It is shown as "asked again: `src/orders.ts`
changed", with the old reason, and one press renews it with the new anchors. A
rule or a reason taken from a document has that document as an anchor.

**Only a person decides,** in the web page, after seeing what changes. Agents
suggest through tasks.

**Where they are kept.** `decisions.source: database` (in `records.db` or
Postgres) or `files`, never both. As files, each decision is one Markdown file
under `.graphvein/decisions/`, with `status` and `date` in its front matter, so
that it reads well in a pull request and the same reader reads it. Writing one
is previewed like every edit of `graphvein.yaml`
([ADR 0088](0088-settings-editing.md)).

**What stays in `graphvein.yaml`.** An answer that a key exists for (a prefix, a
base, a wrapper, a service name) is written there and nowhere else. An accepted
suggestion adds `suggested_by: agent`.

**One list.** "Decisions" shows both, each with its source, and filters by kind.
Views show a small mark at a place that a decision stands on or a record names.

## Order of building

1. The reader of team records, with its declaration.
2. The table `anchors`, with the first answers.
3. The table `decisions`, with accepted risks as its first kind, then choices.
4. Reasons an agent found, proposed and accepted; then rules.

No step needs a table the step before did not plan.

## Consequences

- Risks, choices, rules and reasons share one form, one history, one rule for
  changed code and one page.
- The names "disposition" and "rationale" leave the architecture document.
- `.graphvein/` is left out by the scanner, so the reader opens
  `.graphvein/decisions/` by name.

## Known gaps

- Decisions kept in a wiki, an issue tracker or another repository are not read.
- The author is a name a person confirmed, not a proven identity.
- Two people who decide at the same time leave two decisions; the later one is
  shown, with the other in the history.
- With SQLite and `database`, decisions stay on one machine. `files` is the way
  to share them there.
