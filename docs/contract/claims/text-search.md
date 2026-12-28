# Claim contract: text search of the web UI

**Status:** Accepted ([ADR 0127](../../adr/0127-text-search-over-the-source.md),
addition of 2026-12-27). Rows `TX-1`..`TX-29` are reserved for this contract;
rows `TX-1`..`TX-17` and the default row `D` are in force. The code table is
`searchTextRows` in `internal/server/textsearch_api.go`, and
`TestSearchTextContractTable` keeps it 1:1 with the table below: every row is
in both, in the same order with the same topic, and names a test that exists.

`GET /api/v0/search/text` (one repository, or one project member with
`repository=`) and the same path without `repository` under
`graphvein serve --project` (every member) answer "Text in files" in the UI's
jump-to palette ([serve](../../cli/serve.md#get-apiv0searchtextq)). The search is
`server.SearchText`, the one of `graphvein search` and of the MCP tool
`search_text` (row MC-53). A match is a text, never a fact.

## Claim contract

| Row | Topic | Rule |
|---|---|---|
| TX-1 | query | `q` is required and searched as given, spaces at its ends included: 1 to 1,000 bytes of valid UTF-8 on one line, not only white space, else 400 `bad_request` with the reason. |
| TX-2 | expression | `regexp=1` reads `q` as a Go regular expression, one line at a time. One that Go cannot read, or that matches an empty line, is 400 with the reason. A flag other than `0` or `1` is 400. |
| TX-3 | case | Upper and lower case are alike unless `case=1`. |
| TX-4 | path | `path` keeps the indexed files at or below a path, or those a pattern matches (`web/**/*.ts`); `path_files` counts them. 0 means that no indexed file is there, not that the text is not. |
| TX-5 | scope | `scope` is `production` (default), `test`, `documentation`, `generated` or `all`, by the rules of row MC-53. `total` counts the matching lines and files of the scope, `by_scope` those of every scope; both are exact for the files searched. |
| TX-6 | page | `offset` and `limit` (1 to 500, default 100) select matching lines. `files[].lines` counts the matching lines of the whole file, also when the page ends in it. |
| TX-7 | order | Files are in path order, those in a folder whose name starts with a dot after the others; lines are in file order. |
| TX-8 | matched parts | `ranges` are the parts of `text` that match, as start and end (exclusive) in UTF-16 units. `text` is the line without its indentation, cut around the first match to 200 characters, with `…` where it is cut. |
| TX-9 | place | `in` is the innermost stored function, method, route or command around the line, else the declaration (row MC-53); null when that is the file. A route is named as in the names search (row JS-4). |
| TX-10 | credentials | The search runs on the lines as the source view shows them, with every recognised credential as `*` (ADR 0122). Whether a line matches never depends on a credential in it. |
| TX-11 | time limit | A search ends after 10 seconds, counted once for all members. `not_reached` counts the files left; while it is above 0 every count is a lower bound. |
| TX-12 | not read | `searched` counts the files read. `not_read` counts indexed files that could not be read now (deleted, larger than 4 MB, no longer text), `long_lines` the lines of which only the first 4,096 bytes were searched. |
| TX-13 | changed files | The lines are the current ones. `changed` marks a file that is not the indexed one any more; in it a place is named only where its own text still stands. A file saved while it is searched is 503 `index_changed`. |
| TX-14 | cancellation | A request that is aborted ends the search; it is looked at between files and between blocks of 2,000 lines. |
| TX-15 | project | Without `repository`, every member is searched, the one named by `first` first, then in manifest order; the page runs across them and the totals are their sums. A member without a checkout is listed with `checkout: false` and is not searched. An unknown `first`, or `first` with `repository`, is 400. |
| TX-16 | links | `ide` is the server-built editor link to the first matched part, null without links; `editor=<preset>` as on the other endpoints. In a changed file it is no exact link. `files[].id` is the file's stored node, by which `GET /api/v0/source` reads the file; null without one. |
| TX-17 | in-process reader | `/api/v0/search/text` is a `server.ReadPaths` view: the in-process reader answers the same JSON as HTTP. No MCP tool reads it. |
| D | default | Nothing else is claimed: files the index leaves out (ignored files, binary files, files added since the last index) are not searched, and no answer says that a text does not exist. |
