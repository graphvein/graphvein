# ADR 0138 - Reading decision records

**Status:** Accepted (delegated review, 2026-12-28)
**Date:** 2026-12-27

## Context

Many repositories keep their design decisions as files: ADRs, RFCs, design
documents, enhancement proposals. They answer why the code is as it is, but
nothing links them to the code, and a reader does not see which still hold.

How they are written was counted in 23 public projects with 3,257 records. The
title, the status and the date stand in a few fixed places, so rules read them
without a model. Three findings shaped the design:

- A status is a sentence as often as a word. Two thirds start with a word such
  as accepted or proposed, and that word alone can mislead: "accepted, with one
  part replaced by a later record".
- Some repositories hold more than a thousand records, in folders all over the
  tree, with translated copies, templates and notes among them.
- Where code and records share a repository, about half the records name a file,
  one in seven names a route.

## Options considered

**How the text is read.**
1. A language model. It reads any form, costs a call per record and can be
   wrong without a trace.
2. A Markdown library and a schema per template (Nygard, MADR). Most records
   mix the forms, and 9 of 23 projects have their own.
3. A closed table of places, counted first (chosen). What no row covers is
   "not read", with the reason.

**What a status means.**
1. Its first word. Wrong for the sentences above.
2. The text as written, and a meaning only where the whole text has a closed
   form: the word alone, or with a date, a version, a review or a reference
   (chosen).

**Records whose files never state a status.** In some projects a merged file is
an accepted one. The file does not say so, and Graphvein does not assume it. The
team can declare the folder in `graphvein.yaml` (chosen; off by default).

**When records are read.**
1. At each request, from the files. No new kinds, but the MCP server, the change
   journal and the search would each need their own reader, and freshness would
   not cover it.
2. In the index run, after every pass that makes a node a record can name
   (chosen). Reading 1,000 records takes about a second, so nothing is cached.

**Names of files, routes and services.** A path that leads to a stored file is a
fact. A file name, a route or a service name that only agrees with one in the
index may mean another system's; these links are inferred, each with its
assumption. A name such as `index.json` means a tool's output as often, so data
files are linked by their path only.

**Hostile files.** A file over 512 KB is not read as a record, and the pass ends
after one minute; both are said with the reason. The time limit is the only
part of the result that depends on the machine.

## Decision

`internal/decision` reads the records by the rows of the
[claim contract](../contract/claims/decision-records.md). The index run stores
them; contract version 1 stays, because kinds are extensible.

| Kind | What it is |
|---|---|
| node `decision_record` (level 3) | one record; its attributes hold title, status, date, replacements and names, each with file, line and the row that read it, or the reason it was not read |
| node `decision_left_out` (level 3) | a file of a record folder that is not a record, with the reason |
| edge `record_replaces` | from the newer record to the older one, whichever of the two states it, with every place that does. Fact. A record that is proposed, rejected or otherwise not in force replaces and amends nothing by its own words |
| edge `record_amends` | the same for a change or a replacement in part: the older record still counts. A replacement is whole only when nothing after its references may limit it; the record holds the words. Fact |
| edge `record_names` | from a record to a file, route, service or other record it names. Fact, or inferred with confidence 0.3 until its assumption (DR-V1 to DR-V3) is checked |

- `decisions.accepted_folders` in `graphvein.yaml` lists folders whose records
  count as accepted when they state no status. Whatever a record says about its
  status, in any place or form, wins over the declaration. The key is an index input, recorded only when it is set, and a
  folder without a record is reported (`declared_folder_without_records`).
- `GET /api/v0/decisions` lists the records with counts per folder and status,
  and filters them by status, folder and by what they name.
  `GET /api/v0/decision` answers one, with its text on request.
  `GET /api/v0/decisions/named` answers the code that most records name.
- The web UI shows them in a section "Decisions" of its own: a first look, the
  list, and the record beside it. A record's text belongs to other people, so it
  is drawn as plain Markdown: no HTML, no picture and no address is loaded, a
  link inside the repository opens in the app, and an address outside it is
  shown as text. A route's page says which records name it.
- "Help Graphvein read more" asks about a folder in which no record has a status
  field, and writes the answer to `decisions.accepted_folders`.
- The MCP server gains the tool `decisions` over both (row MC-58).
- A record is a target of `callers`, `impact` and the MCP tools by its identity
  only. Its name is the title of a text and would stand beside a function of the
  same name.
- `GET /api/v0/search` finds records when `kinds` names `decision`. They are not
  among the kinds searched by default yet.
- Changes lists the new kinds under "Other facts" (row C16).

## Consequences

- The first index run with this version adds records to a repository that has
  them, and Changes lists them as added.
- The meaning of a status is missing where a reader might expect one
  ("implemented", "active", "accepted for now"). The text is always there.
- A proposal that would replace a record says so on its own page only; the
  record it names stays accepted until the proposal is.
- A record that another one replaces keeps its own status text, and the answers
  name the replacing record beside it.

## Known gaps

- Only the counted folder names are read. A folder `design/` or `proposals/` is
  not, nor are records in a wiki, an issue tracker or another repository.
- Status words are known in English and French.
- Names in plain text and in code blocks are not read, except
  `METHOD /path`. A service is known by its Compose name only.
- "No file at this path" does not say whether there ever was one, and a record may
  mean a file of another repository.
- A statement about a replacement in a form the rows do not list ("ADR-2 made this
  one unnecessary") is shown as text, not as a link between the records.
- A copy in another language is left out only when it keeps the file name of its
  original.
