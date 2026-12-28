# ADR 0143 - Files for readers without Graphvein

**Status:** Accepted (delegated review, 2026-12-28)
**Date:** 2026-12-27

## Context

Tables of Graphvein left it in three ways: login checks as CSV and JSON with a
preview, passwords and ports as CSV and JSON without one, and the links of the
architecture view as CSV made in the browser. Each had its own columns, words and
care for cells that a spreadsheet runs as a formula; the released CSV of the links
had none.

A file is handed on to people who have neither Graphvein nor the repository: a
colleague, an auditor, a customer. They need to know what "none seen" means, what
was not read and how old the data is. And a file travels: what it should not hold
cannot be called back.

## Options considered

**Who makes the file**

- **The browser, from the answers it has.** The command line would need a second
  implementation, and a page holds only a part of the data. Rejected.
- **The server and the command from one package** (chosen).

**How an .xlsx is made**

- **A library.** The known ones read, calculate and draw as well; we write tables.
  Rejected: a dependency for a zip with six small XML files.
- **The standard library** (chosen): `archive/zip` and `encoding/xml`.

**What a CSV of several tables is**

- **One table, with a hint that the explanations are in the Excel file.** The hint
  would stand in the dialog, and its reader is not the reader of the file.
  Rejected.
- **The explanations in front of the header.** Programs that read CSV take the
  first line for the header. Rejected.
- **A zip with one file per sheet, "About" among them** (chosen). One sheet alone
  can be copied, and written with `graphvein export --format csv --sheet`.

**How a text stays a text**

- In CSV an apostrophe in front of `=`, `+`, `-`, `@`, a tab or a line end, as
  before. In Excel a cell has a type: text is an inline string, and a cell that
  starts like a formula is also marked so that it stays a text when it is edited.

**How rows of a view are chosen**

- **The view's filters as parameters.** Every filter would be built twice, once
  for the page and once for the file. Rejected.
- **The keys of the rows shown** (chosen), in a POST, because hundreds of keys
  fit in no address.

**Assumptions of the tables**

- **The texts of the Schema view.** They name rules, versions and rows of the
  contract. Rejected for this reader.
- **A sentence per kind of assumption** (chosen). Several rows of the catalogue
  share one.

## Decision

1. `internal/export` writes a book of sheets as `.xlsx`, as a zip of CSV files or
   as JSON. The header row is fixed, a filter is on, widths fit the cells. No
   macro, no formula, no link to another file. The same book gives the same bytes:
   times in the zip are fixed, and the file carries the time of the index.
2. `POST /api/v0/export` and `graphvein export` make five books: security (login
   checks, places of passwords and tokens, outside systems, published ports, routes
   without a caller), routes with their
   login check and callers, database tables with columns and uses, decision
   records, and the links between the parts of a project. The sheets are made from
   the answers of the views ([claim contract](../contract/claims/export.md)).
3. The first sheet of every book is "About": project, commit and time of the
   index, version, what each word means that a row uses, each assumption once with
   an id and the number of rows, what was not read, and what a missing entry does
   not prove.
4. A file never holds the value of a secret, a folder of the computer, a user's
   name in one or an editor link. The columns are chosen so, and every text passes
   one last check on its way into the file.
5. One dialog in the web UI: Excel, CSV or JSON, the rows shown or all, the first
   rows of each sheet. One icon button at the right end of the title row of
   Security, API, Schema and Decisions, and above the links of the architecture
   view. A file with places of passwords says so before it is saved.
6. The exports of `GET /api/v0/access` and `GET /api/v0/security` (`format=`) are
   gone; neither was in a release. `graphvein access` keeps its columns for scripts.
7. What an agent found has a column of its own, which is left out while no row has
   a value in it.

## Consequences

- The CSV of the links has other columns than in v0.4.3, in words instead of row
  ids, and comes in a zip.
- A new column has to say whether it holds names of the code (`Exact`), so that a
  route such as `/home/settings` is not taken for a folder.
- The numbers of functions that use a table, and "All writes read", are left open
  where Graphvein does not read how the code uses the database, although the view
  shows a zero or "No table seen" there.

## Known gaps

- Excel holds 1,048,576 rows and 32,767 characters in a cell. A longer sheet is
  refused with the advice to take CSV or JSON, a longer text is cut and says so.
- Commands and tools for agents are counted in the routes book, not listed.
- A person's name in a title or a file name of the repository stays, because
  nothing tells it from another word.
