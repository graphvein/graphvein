# Claim contract: decision records

ADR 0138. `internal/decision` finds the decision records of a repository
(ADRs, RFCs and enhancement proposals kept as files) and reads what each
states about itself and what it names. `TestContractTable` keeps the package's
`Rows` and this table 1:1, and every row names a test there.

Everything is read from the text by these rows, without a model. A text no row
covers stays "not read", with one of the reasons of `ReasonTexts`. The forms
were counted in 23 public projects with 3,257 records.

The direction of all rows: a closed list of forms states something for certain,
and everything else is shown as written, without a meaning. A sentence about
another record never says anything about this one.

Comments and code blocks are removed first: `<!--` outside code marks, fences
(also one that opens inside a list item or a quote) and lines indented by four
spaces that belong to no list. Links are not looked for in a line of more than
20,000 bytes, nor replacements in a status of that length. The **head** is the text between
the title's heading and the next heading, with any text above the title. When
no heading is the title, it is the text before the first heading. In each group the first row that matches wins.

## Which files are records

The files are the scanner's: ignored folders are not looked at. A record is a
Markdown (`.md`, `.markdown`, `.mdx`) or AsciiDoc (`.adoc`, `.asciidoc`) file.
Folder names are compared without case.

| Row | Topic | Rule | Otherwise |
|---|---|---|---|
| DR-F1 | record folder at any depth | a folder named `adr`, `adrs`, `architecture-decisions`, `architecture_decisions` or `architecture-decision-records` holds records, with its subfolders; a monorepo may have one per package. The deepest such folder is the record's folder | DR-F2 |
| DR-F2 | record folder in a fixed place | `decisions` directly below `doc`, `docs`, `documentation` or `architecture`; `rfc` and `rfcs` at the root or directly below `doc` or `docs`; `beps` and `oteps` at the root | DR-F3 |
| DR-F3 | folder text | a numbered file directly in `text/` at the root whose head has an item "Feature Name", "Start Date" or "RFC PR" | not a record |
| DR-F4 | kep.yaml | the `README.md` beside a `kep.yaml`, in any folder; no other file of such a folder is one through this row | not a record |
| DR-F5 | number or date first | in a record folder, a file name that starts with a number of at most five digits (also after `adr-`, `rfc-`, `kep-`, `bep-` or `otep-`) or with a date (`2026-12-27` or `20261227`, also after such a prefix). A year and month (`2025-01-notes`) are neither | DR-F6 |
| DR-F6 | folder of one record | `README`, `index` or `decision` in a subfolder whose name starts like DR-F5; number and date come from the folder | DR-F7 |
| DR-F7 | other file name | a record only when a status is read or its field is there; else left out as a document | left out |
| DR-F8 | template | left out: a file or subfolder whose name has "template" and otherwise only words such as `adr`, `madr`, `short`, `minimal`, that starts with a placeholder (`NNNN-`, `XXXX-`, `YYYY`), or that starts with `0000-` and ends with `-template`. A record about templates stays one | a record |
| DR-F9 | index file | left out: `README`, `index`, `toc` or `summary`, with or without a number, outside DR-F6 | a record |
| DR-F10 | translated copy | left out: a file below a folder named by a language (`fr`, `zh-CN`), or with a language before the extension, when a record of the same file name stands at the same path without the language or with `en`. The codes `be`, `hr`, `id`, `io`, `ml` and `no` also name teams and parts of systems and do not count | a record |
| DR-F11 | test data | left out: a path with a folder `testdata`, `fixture`, `fixtures` or `__fixtures__` | a record |
| DR-F12 | document among records | left out as a document: a file by DR-F1 to DR-F6 without a status field in a folder where more than half of these files have one, unless the folder is declared (DR-A1) | a record, "status not read" |
| DR-F13 | other text format | a `.rst`, `.txt` or `.org` file named like DR-F5 in a record folder is left out, and the reason names the format | not looked at |
| DR-F14 | file or time limit | left out: a file, or its `kep.yaml`, of more than 512 KB, and every file not read when the pass has taken one minute. When only the search for names is cut short, the record says so (`names_reason`) | a record |

## Title

| Row | Topic | Rule | Otherwise |
|---|---|---|---|
| DR-T1 | title in the front matter | `title` | DR-T2 |
| DR-T2 | title item | an item "Title" or "Feature Name" in the head, unless it says N/A | DR-T3 |
| DR-T3 | level-1 heading | the first level-1 heading, unless it names a section such as Summary or Context | DR-T4 |
| DR-T4 | level-2 heading | the first heading, when it has level 2 and names no section | DR-T5 |
| DR-T5 | no title | the file name is shown, or the folder's name for DR-F4 and DR-F6 | - |

## Status

The label or heading is "Status", or French "Statut" or "État".

| Row | Topic | Rule | Otherwise |
|---|---|---|---|
| DR-S1 | status in the front matter | `status`; a list of one text is that text | DR-S2 |
| DR-S2 | status item | "Status:" as a list item of the first level in the head, bold or not, with its further lines: the indented ones, and the next ones until an empty line, another item, "Label:", table row, quote or rule. An item inside another one describes that one and is not read | DR-S3 |
| DR-S3 | status line | "Status:" at the start of a line in the head, with its further lines as in DR-S2 | DR-S4 |
| DR-S4 | status table row | a row of two cells in the head whose first is "Status". In a table's header row, where the cells name columns, only when the second cell has a meaning by DR-M1 or DR-M2 | DR-S5 |
| DR-S5 | status section | the first line of a "Status" section that is the first section after the title, with the lines directly below it that begin with a small letter or a bracket. Of a list of boxes (`- [x]`) the only one that is ticked. A later section may describe something else and is not read | DR-S8 |
| DR-S6 | status in kep.yaml | `status` of the `kep.yaml` beside the record; it comes before every other row | DR-S1 |
| DR-S7 | status not filled in | the field is empty or holds the template's text (`{proposed}`, `<status>`, `[your status]`, `proposed \| accepted`; a text behind or between tags is filled in, and only the tags are dropped), or not exactly one of its boxes is ticked. `[Accepted]` is filled in and shown as written | - |
| DR-S8 | no status | "status not read" | - |
| DR-S9 | YAML that does not parse | the front matter or the `kep.yaml` is no valid YAML: "status not read" with that reason, when the YAML has a status label or no other row reads one | DR-S1 |
| DR-M1 | status word alone | proposed, draft; accepted, approved; rejected; deprecated; superseded, or the French forms, give the meaning proposed, accepted, rejected, deprecated or superseded. Only spaces, emphasis and a check mark may stand before the word | DR-M2 |
| DR-M2 | status word with a date or a reference | the word, for a replaced record "by" and its references, then at most one date, version, issue, address or "delegated", "lazy", "team" or "peer review"; in one pair of brackets also references to records, and a review whose words are all on a list: "developer", "maintainer", "tech lead", "architecture", "team", "board" and the like, or with its date also "security", "design", "code", "privacy" or "legal". "Accepted (security review)" may name one still to come and has no meaning, like "(pending review)", "(no developer review)" or "(developer review required)". "Superseded ADR-2" leaves open which one is replaced and has no meaning | DR-M4 |
| DR-M3 | status section with more lines | a further line has a status word, a word that ends or limits the decision ("no longer", "not", "obsolete", "until", "expired", "on hold", "retired", "revoked", "under review" and the like), speaks of a replacement, a change or a withdrawal, or names another record without starting with a word such as "see", "related to", "extended by" or "builds on": no meaning; every line is given. A line that only says "supersedes", "replaces" or "amends" with its references changes nothing | the first line's meaning |
| DR-M4 | any other status | no meaning: the text is shown as written | - |
| DR-M5 | several statuses | two of the places DR-S1 to DR-S5 state a status of different meaning: no meaning; the first is the text, the others follow it | the first one's meaning |

## Date

| Row | Topic | Rule | Otherwise |
|---|---|---|---|
| DR-D1 | date in the front matter | `date` or `creation-date` | DR-D2 |
| DR-D2 | date item | "Date:" or "Start Date:" as a list item of the first level in the head; the label is kept | DR-D3 |
| DR-D3 | date line | "Date:" at the start of a line in the head | DR-D5 |
| DR-D4 | date in kep.yaml | `creation-date`; it comes before every other row | DR-D1 |
| DR-D5 | date in the file name | only when none is written, and said so | DR-D7 |
| DR-D6 | date in another form | a written date that is not exactly `2026-12-27` is shown as written and gives no day to sort by | - |
| DR-D7 | no date | "date not read"; a template's date pattern is no date | - |

## Records that replace each other

| Row | Topic | Rule | Otherwise |
|---|---|---|---|
| DR-R1 | replacement in the status | "superseded by", "replaced by", "amended by", "supersedes", "replaces", "amends" or the French forms, in the status or its section, when its sentence holds nothing before it but status words, dates, "this record" and words such as "and", "but", "now", "is", "has been", "update". "It" is this record only when nothing but status words and dates stands before that sentence, also in the lines above: in "See ADR-3. It supersedes ADR-2" it is ADR-3. So "The storage part is superseded by ADR-2", "ADR-3 supersedes ADR-2", "until it is replaced by ADR-2", and an item below another record's name say nothing about this record. Nor is anything stated when the clause after the references depends on something, denies it or only plans it ("once that is accepted", "if", "until", "not", "(proposed)", "in the future"), or when such a word begins the text behind the mark that ends the clause ("- once accepted", ". Not yet in effect"); a new sentence with "if" or "when" explains the statement. What is struck out (`~~`, `<del>`) is not read. Another record after a comma or "and" is left out when the text goes on about it ("ADR-2 and ADR-3 builds on it"). The direction is kept | no relation |
| DR-R2 | replacement in a field | an item of the head, or a key of the front matter or `kep.yaml`, with one of these names; DR-R7 applies. Nothing is stated by a value without a link, a number or a file name ("ADR-XXXX"), by a dash or a struck-out text, nor by "no", "nothing", "aucun" or a value that starts with "none", "n/a" or "not" | no relation |
| DR-R3 | reference by link | a link inside the repository to a record, its address in the text or elsewhere in the file (`[text][name]`). A backslash before a sign (`\[`) is dropped | DR-R6 |
| DR-R4 | reference by file name | the full file name, with or without extension, of one record of the same record folder | DR-R6 |
| DR-R5 | reference by number | the number of exactly one record of the same record folder. "ADR-2, 3 and 4" with nothing behind it names three. "RFC-2" is followed only where the folder or its file names hold RFCs, and the same for ADR and KEP | DR-R6 |
| DR-R6 | reference not followed | shown as written with the reason: no such record, several, a web address, another kind of record, the record itself, no reference | - |
| DR-R7 | replacement in part | a replacement counts for the whole record only when its references are followed by nothing, a date or version, an issue or place to read more ("see PR #45"), a mark that ends the statement (`.`, `;`, `:`, `)`, a dash) or another such statement, and neither the rest of that sentence nor the next one has a word that limits it ("part", "only", "section", "except", "the rest", "stays", "otherwise", `§` and the like). Everything else, and a link to or named after a section, is an amendment (`partial`) with the statement in `text` | a whole replacement |
| DR-R8 | statement of a record that is not accepted | what a record says it replaces or amends has no effect while its status means proposed or rejected, or has no meaning and holds such a word or one such as "provisional", "withdrawn", "in review", "pending" or "not"; of a text that starts with "accepted" only the first sentence and the further lines count, as it may go on about a rejected option. The statement is kept with its target and the reason; it makes no edge, so the other record still counts. What the older record says of itself ("superseded by") is not touched | the statement counts |

## What a record names

Read from links, from names in code marks and from "METHOD /path" in the text.
Code blocks are not read: they hold examples.

| Row | Topic | Rule | Otherwise |
|---|---|---|---|
| DR-N1 | file by path | a link to a stored file, or a path with a `/` in code marks that is one from the root, the record's folder or exactly one folder above it. Fact. A path in code marks that starts with `/` may be a place on a machine or an address: DR-N2. Links inside code marks are not read | DR-N2 |
| DR-N2 | file by the end of its path | exactly one stored file outside test data (DR-F11) has this name or ends with this path. Without an extension only `Dockerfile`, `Makefile`, `Justfile`, `Procfile` and `Jenkinsfile` count. A data file (`.json`, `.yaml`, `.yml`, `.toml`, `.xml`, `.properties`) counts only when it is written with a folder and does not start with `/`: its bare name often means a file of an installation or a tool's output. Inferred, assumption DR-V1. Several: said so for a path with a `/`, none is taken | DR-N3 |
| DR-N3 | file that is not there | a link, or in code marks a path with a `/` that starts with `./` or `../`, whose folder is there, or (no data file) that starts with a folder name of the repository; it ends like a source, configuration or document file and matches nothing: "No file at this path. It may be planned, generated or an example." Not stated for a file the scanner saw and did not read, for code marks that start with `/` or a domain name, nor for a path with `...`, `~`, `$`, `@` or `node_modules` | not a mention |
| DR-N4 | other record | a file by DR-N1 or DR-N2 that is a record; a link to a translated copy leads to its record. Also the full name of a record without its extension, when it starts with a number or date and one record has it (inferred, assumption DR-V1) | - |
| DR-N5 | route by method and path | one route has this method and path; the names of parameters do not count. Inferred, assumption DR-V2. None or several: said so. "GET / POST /orders" is `POST /orders` alone | - |
| DR-N6 | route by path | a path of two or more segments in code marks: all routes with it, when no two have the same method. Inferred, assumption DR-V2 | DR-N2 |
| DR-N7 | service | a name in code marks that exactly one service has (inferred, assumption DR-V3), unless the root, the record's package or the folder beside the records has a folder of that name; or the path of a service's folder, not after `/` (fact) | DR-N6 |

The assumptions have confidence 0.3 until they are checked:

- **DR-V1:** The record means the only file of this repository with that name.
- **DR-V2:** The record means this repository's route with that address, not
  another system's.
- **DR-V3:** The record means the service with that name.

## Records you declare accepted

| Row | Topic | Rule | Otherwise |
|---|---|---|---|
| DR-A1 | declared folder | a record below a folder of `decisions.accepted_folders` that says nothing about its status counts as accepted, "declared by you". The deepest declared folder is named. Off by default | DR-S8 |
| DR-A2 | own status under a declared folder | the record's own status wins, also one without a meaning, an empty one and one that is not filled in | - |
| DR-A3 | declared folder without a record | reported as unused | - |
| DR-A4 | status mentioned in another form | the declaration is not applied, with the reason, when the YAML does not parse; a heading, line, item, quote, table cell or attribute anywhere has a status label, also in Spanish, Italian, Russian, Chinese, Japanese or Korean; the YAML has such a key, or `state`, `stage`, `deprecated`, `superseded`, `rejected` or `withdrawn`; the title or file name has a status word or a word such as "superseded" or "replaced"; the head or the first section says that something was replaced or withdrawn, "no longer" holds, or that something replaces "this"; the head says that it is a draft, proposed ("Proposed by", "is proposed", not "the names proposed here"), still a proposal, in work, under discussion or not yet decided; a heading ends with a word such as "deprecated" or has one before "by", unless it is about options or alternatives; a later paragraph says so with "this record" or another record's name; or another record replaces this one | DR-A1 |
| D | everything else | not read: records in wikis, issue trackers and other repositories, other folder names, status and date in other places, commit dates | - |

## Reading them

`internal/server` answers from the stored index. `decisionRows` and this table
are kept 1:1 by `TestDecisionContract`.

| Row | Topic | Rule |
|---|---|---|
| DL-1 | whether records are known | `known` is false with a reason when nothing is indexed, or when the last run was made by another indexer or by a version that did not read records. An empty list then says nothing about the repository |
| DL-2 | list | `GET /api/v0/decisions` answers the records in path order, `limit` (200, at most 2,000) and `offset`, with the counts per folder and status of all of them |
| DL-3 | status filter | `status`: a meaning, `as_written` (a status without one) or `not_read` |
| DL-4 | folder filter | `folder`: one record folder |
| DL-5 | records that name something | `names`: a stored file by its path, or a stored node by its identity; its records by the `record_names` edges. An unknown one is 404 |
| DL-6 | replaced by another record | `replaced_by`, `replaces`, `amended_by` and `amends` name the other records with the places that state it, whichever of the two files does. A record that another says it replaces keeps its own status text. A replacement in part is an amendment, and its place has the statement in `text` |
| DL-7 | files left out | `left_out_total` counts the files of record folders that are not records. `left_out=true` lists them in place of the records, by `limit` and `offset`, each with its row and reason |
| DL-8 | one record | `GET /api/v0/decision?path=` answers one record with its replacements, everything it names with file and line, the names that were not found, and the records that link to it. Another path is 404 |
| DL-9 | texts | `reasons` and `assumptions` hold the sentence of every code in the answer |
| DL-10 | code named by most records | `GET /api/v0/decisions/named` answers the files, routes and services that `record_names` edges lead to, by the number of records that name them, then by identity. A record counts once for each. `inferred` is the number of those records that name it only through DR-V1, DR-V2 or DR-V3. Other records and files of prose (Markdown, AsciiDoc, `.rst`, `.txt`, `.org`) are not counted: they are no code |
| DL-11 | text of a record | `text=1` on `/api/v0/decision` adds the file's text as it is now, at most 1 MiB. `state` is `changed` when the file is not the one the index read, and a state of the source view when it cannot be read. Credentials are shown as `*`, as in the source view (ADR 0122) |
| DL-D | everything else | an unknown filter value is 400 |
