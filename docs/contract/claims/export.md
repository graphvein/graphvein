# Files a user hands on

ADR 0143. `internal/export` writes the formats, `internal/server/export*.go` the
sheets (`POST /api/v0/export`, `graphvein export`). The reader of a file has neither
Graphvein nor the repository. A file states what the views state and nothing
beyond it.

| Row | Topic | Rule |
|---|---|---|
| XL-1 | one source | the sheets are made from the answers of the views, in every format from the same rows. The same index and request give the same bytes |
| XL-2 | first sheet | "About" says which project, commit and index the rows come from, what a missing entry does not prove, what each sheet holds and what each state means that a row has |
| XL-3 | what was not read | one sentence per cause with a name, the same in every workbook, its count and what it means for the reader. Files that are no code are left out. Without a cause the sheet says so |
| XL-4 | never in a file | the value of a secret, a folder of the computer, a user's name in one, a link that opens an editor. Every text passes one last check; what it takes out leaves words in its place. The path of a route is no folder |
| XL-5 | assumptions | each stands once in "About" with a short id and the number of rows that name it. The assumptions of tables have the sentences of the Schema view, the API and the MCP tools (`assumptionTexts`); several ids can share one |
| XL-6 | chosen rows | a request with rows gives these rows only, and "About" says that there are more. Callers, columns and uses follow the row they belong to |
| XL-7 | formats | `xlsx`; `csv`, a zip with one file per sheet, or one sheet alone; `json`. In CSV a text that starts with `=`, `+`, `-`, `@`, a tab or a line end gets an apostrophe. A CSV file starts with the UTF-8 byte order mark, so that Excel on Windows reads its letters; what `--out -` writes and what the dialog copies has none. In Excel every text is a text, never a formula |
| XL-10 | login checks | here and in "Routes" one row for each path of an entry (LC-53), with "…" in front of a path that is not complete, as `graphvein access` writes it. One row per entry of `GET /api/v0/access`, with its state, the check and its place, and the reasons of a state that is not known. "Why" is empty for every other state. "Declared by you" is "stated by a person". "Rests on assumption" names what the check rests on and, for a path that is not complete, what its known part rests on (`path_assumption_ids`) |
| XL-11 | writes of an entry | "yes" under "All writes read" only when the use of every table's tool is read and tables were found; else "not known". "no" when some code was not read |
| XL-12 | callers | one row per stored call edge in the scope of the view, and per link of the project. The number of a route is the number of its rows |
| XL-20 | passwords | one row per place of the security overview, inferred, without the value |
| XL-21 | ports | one row per published port of the security overview |
| XL-22 | outside systems | one row per call to an outside system, then one per call whose address is not known. The address has no user name, password or query |
| XL-23 | routes without a caller | one row per route of SO-15, with "none found" or "not known" and the sentence of its verdict |
| XL-30 | tables | one row per table of the Schema view. The numbers of functions are empty for a tool whose use in code is not read, and "About" names it |
| XL-31 | columns | one row per column. A type or default that differs between databases names each |
| XL-32 | uses | one row per stored read or write of a function, with its operations |
| XL-40 | decision records | one row per record, with its status as the file writes it |
| XL-41 | names of a record | one row per file, route or service a record names, also those that were not found |
| XL-50 | links | one row per link of the architecture view, with the role of both ends in the words of the map (ADR 0156) |
| XL-D | everything else | another workbook, format, sheet or field is refused, and so is an index that does not hold the facts, so that no empty table reads as "none seen" |
