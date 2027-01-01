# ADR 0147 - One table of what is found and not read, and one place for every gap

**Status:** Accepted (delegated review, 2027-01-01)
**Date:** 2026-12-30

## Context

Graphvein names the frameworks it finds and does not read (ADR 0095). Three
lists did this: the framework table, the database clients of table access and
the HTTP clients that are not read. They differed, so two pages gave two
answers. The framework table looked at manifests only, so a package with many
parts (Effect ships HTTP, commands, SQL and tools in one) could not be in it,
and it had no kind for background jobs, Electron messages or SDKs. "Couldn't
read" counted none of it and said "Graphvein read this repository, except for 7
things" beside 123 tables it had not read.

Other gaps were stored and shown nowhere: about sixty diagnostic codes, routes
that a project registers through its own router, and the calls of a function
that a chain does not follow.

## Options considered

**How a library is found.**
1. By its manifest, as before. It can't tell the parts of one package apart.
2. By imports alone. A library that is declared and loaded by configuration is
   missed.
3. By both (chosen). The import gives the files; without one the line says
   "declared".

**Where the words are made.**
1. On each page and in each answer. A page can forget a kind, and wordings
   drift.
2. In the server, one line per kind with the pages that show it (chosen). A test
   checks every kind against every page, answer and file.

**Routes behind a project's own router.**
1. Read them as routes. Their paths and handlers depend on the project's code,
   and a wrong path is worse than none.
2. Count the calls of a function that registers what it is given, and the
   registrations on a router the project's code makes (chosen). No route is
   claimed.

**Stored diagnostics that nothing shows.**
1. Add the known ones to a page. The next code is forgotten again.
2. A closed list with a place, or a reason, for every code, compared with the
   indexer's source by a test (chosen).

**A call to a written public host whose client is not proven.**
1. Change what is stored. The index would claim that the code sends a request.
2. Treat it as a call to an outside system when it is read (chosen), so that the
   API page, the map and Security agree.

## Decision

- `internal/extract/notread` holds the only table. A row has a package, the
  imports that show it, its kind and whether a declaration alone shows it. Table
  access and the HTTP client pass read their lists from it.
- A reader that ships adds what it reads to the read list: a package, a module or
  one export. The row goes on for the other parts.
- Each kind has one line in the server, in `frameworks_not_read.lines`. The API,
  Schema, Architecture and Overview pages, "Couldn't read" (its first cause), the
  MCP answers and the exported files show these lines.
- `route_registrations_unlisted` counts the registrations behind a project's own
  router on the file that makes them; `server_with_few_routes` marks an app in a
  package with at most one route. Both count on "Couldn't read".
- `storedCodes` is the closed list of diagnostics. What was not shown is a note
  under its cause; configuration files read in part are a cause of their own.
- A chain names, for each function, the calls that could not be followed (row
  CH17).
- A call whose every address is a written public host is a call to an outside
  system on every page. The map shows the hosts that Security lists.

## Consequences

- An index made before `extractors-73` says that these libraries were not looked
  for.
- The first sentence of "Couldn't read" counts more things than before.
- A file that imports a library of the table has one more info diagnostic.
- The words "found in 2 manifests" are replaced by the number of files that use a
  library.

## Known gaps

- A library outside the table is not named.
- Python, Java and Rust registrations behind a project's own function are not
  counted, nor is a Go router that matches paths itself without a library.
- A script that calls a registering function outside every function is not
  counted while such calls have no stored caller.
- The SDK table names common packages only. That a library is an SDK says nothing
  about which hosts it calls.
- `require("axios").default` is not read as Axios.
