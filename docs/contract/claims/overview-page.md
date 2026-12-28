# The overview page of the user's agent

ADR 0132, ADR 0133. `internal/pages` hands the user's own agent a package of
numbered places, checks the answer and stores it in one file beside the index.
Graphvein calls no model. `pages.Rows` holds the rows; every row has a refusal
in `internal/pages/testdata/answers.json`.

All problems of an answer are collected and returned together. With one problem
nothing is stored.

## Checks

| Row | Check | Accepted when | Message, filled in |
|---|---|---|---|
| OP-1 | form | one JSON object, also inside one Markdown code fence, with exactly the fields of form 1, none of them twice; sections by their ids, each at most once, 1 to 8 statements each; `purpose` is there, with at most 3 | `parts, statement 2: "confidence" is not a field of this form` |
| OP-2 | package | it is one of the last three that `graphvein task show` printed for this repository and that has no stored answer yet | `Package 5f0c1a2b cannot be answered: it was not printed for this repository, already has a stored answer, or three newer ones were printed. Run: graphvein task show overview` |
| OP-3 | number of places | 1 to 5 different places per statement | `purpose, statement 1: name 1 to 5 places in "refs"` |
| OP-4 | place | each place is in the package | `parts, statement 1: there is no place p9 in package 5f0c1a2b` |
| OP-5 | name in code marks | a name in code marks stands, as a whole, in the text of a place the statement names; `save()` counts as `save`. So does a word outside them that only code has: it ends in `()`, holds `_` between letters, or is a path to a file | ``outside, statement 1: `SendGrid` does not stand in p2, the only place this statement names`` |
| OP-6 | number | each number in digits outside code marks, also before a unit (`30s`), stands as a whole in a place the statement names; the line number of a place does not count | `parts, statement 1: the number 12 does not stand in p1, the only place this statement names` |
| OP-7 | length | 1 to 300 characters | `flows, statement 3: 412 characters, at most 300` |
| OP-8 | plain text | no address, no link, HTML or Markdown besides code marks, no line break, no character that does not show, is not assigned or changes the direction of text, at most two accents on a letter, each code mark closed | `start, statement 1: no addresses or markup, only plain text and code marks` |
| OP-9 | says what the places cannot show | by closed English lists, the text does not say that something is unused or without callers, whether something is safe, tested or checks a login, or what Graphvein checked. Such a word that describes what the code does passes: "removes unused images" | `data, statement 2: do not say that something is unused; Graphvein does not see every caller`, or `parts, statement 1: do not say whether something is safe, tested or checks a login; the places are only a selection` |
| OP-10 | credential | the source view would mask nothing in the text | `data, statement 1: holds what looks like a credential` |
| OP-D | everything else | accepted, and shown as the agent's words | - |

What the checks do not prove: that a sentence is right. A sentence that connects
two real places wrongly passes, and so does a number that stands in the place
and means something else, a name of ordinary form without code marks, a number in
words, and a statement of row OP-9 in other words or another language. The page therefore says that
the code it names exists, and no more.

A stored page is checked again each time it is read, by OP-1, OP-3 and OP-7 to
OP-10, and every place it names must be in the file. A page that fails is told as
one that cannot be read. A page file inside the indexed folder is never read: it
may come with the repository. One plain line says that it was left aside.

## What the package holds

Every place is made from the answers the web page shows, by one function per
block. Parts, links, routes, commands, tables, outside systems, functions and
what is not read each state how many there are. A count of callers counts calls
Graphvein read as facts; anything inferred says so in its line.

A list of tables and a number of uses hold what Graphvein read. Where the code has
uses of tables whose table it could not read (`table_access_unknown`), the line says
how many:

| Place | Counted | Line, filled in |
|---|---|---|
| route or command | the uses in its handler and in the functions the handler calls directly | `may use tables in other ways: Graphvein couldn't read 2 uses`; without a table before it `may use tables: ...` |
| function | the uses in it | the same |
| table with a number of uses | the uses that can be of this table, in functions that are not among its users; not those in tests | `may be used at more places: Graphvein couldn't read 9 uses` |
| link from a part to a database | as Architecture counts them | `there may be more: Graphvein couldn't read 11 uses` |

The code block starts with functions that bring other code together: handlers of
routes that change something, then functions that call into several files. After
them come functions called from many folders. Without calls read as facts it lists
folders, and "NOT READ" says so. A README's sections about installing, building and
testing give way to its other paragraphs.

Documents are the README nearest the root and then those that mention the most
different places of the package ([mentions](mentions.md)). Left out are files for
agents (`AGENTS.md`, `CLAUDE.md`, rule files), change logs, licences, translated
copies, templates, generated files, hidden folders, and files under a test,
example or vendored folder. Every line that the repository's authors wrote starts
with `|`; credentials are masked as in the source view, and characters that do
not show are removed.

## When a statement is marked

| Found in the current index | State |
|---|---|
| the code a place rests on has another content hash | changed |
| the line of the place, made again, is another one | changed; a number of files, calls or uses, also of uses that were not read, counts only when the statement repeats it |
| the code or the place is not there any more | gone |
| an excerpt does not stand exactly once in its document | changed |
| only line numbers moved | current |
