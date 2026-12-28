# ADR 0127 - Text search over the source

**Status:** Accepted (delegated review, 2026-12-26; released in v0.4.3)
**Date:** 2026-12-25

## Context

An agent that has only Graphvein's MCP server could look up names, not texts.
A setting, a topic, a table name inside a SQL string or an error message has
no name in the index, so the agent answered "I don't know" where one text
search would have shown the line. It also had no way to check that a list was
complete.

Other calls were spent without an answer. A misspelled name, a name of two
functions and a file given as a target were refused as errors. `overview` and
`unresolved` answered with 54,000 to 66,000 characters.

## Options considered

**Where the text comes from.**

1. *A text index in the store.* Fast on any size, but the store would hold the
   source, which it does not today (ADR 0122), and it grows by the size of
   the code.
2. *An external tool (`rg`, `git grep`).* Fast, but a program that may be
   missing, runs outside the rules for files and credentials, and is one more
   process on Windows.
3. *Read the indexed files at each search* (chosen). No new data and no new
   dependency. langflow has 10,233 files and 222 MB with its media, and a
   search of it takes about a second.

**Credentials.** The source view masks the credentials it recognises. A search
must do the same and must not confirm one either.

1. *Search the files, mask what is shown.* The number of matches then says
   whether a guess is right.
2. *Drop a match that touches a masked place.* An expression can still ask:
   `password=(\*{7}|guess)` finds the masked line only if the guess is wrong.
3. *Search the masked lines* (chosen). The answer depends on nothing but the
   text the source view shows.

## Decision

- **`search_text`** (MCP) and **`graphvein search`** (terminal) run
  `server.SearchText`. The files are the indexed ones, read as the source view
  reads them: inside the repository, no symbolic link, valid UTF-8, at most
  4 MB. Rows MC-53 to MC-57 of the
  [claim contract](../contract/claims/mcp-server.md) say what an answer may
  state.
- **Search on masked lines.** Masking every line of a repository takes too
  long. From the expression the search takes texts that every match must hold,
  without `*` in them. A line without such a text cannot match, masked or not,
  so only the other lines are masked and compared. An expression without such
  a text (`[0-9]+`) reads every line.
- **Go's regular expressions**, whose time grows with the text only. One line
  at a time; an expression that matches the empty line is refused.
- **Bounds:** 10 seconds, 4,096 bytes of a line, 500 matching lines per page,
  200 characters per line shown. Each says so when it applies. Files are read
  side by side.
- **Place.** Each match names the innermost stored function, method, route or
  command around it, else a class, table or constant, else the file. In a file
  that changed since the index a node is named only where its own text still
  stands at its place.
- **Four kinds of files,** counted apart: production, test (the test-scope
  rule), documentation (ADR 0109, and Markdown, reStructuredText and AsciiDoc
  files anywhere) and generated (lock files, minified code, source maps,
  committed bundles, and files whose first lines say so).
- **A target that names nothing** is answered, not refused: the nearest names
  and up to five lines that hold the text, each under its own heading, and a
  sentence that neither answers the question.
- **A name of two to five nodes** is answered for each in `callers`, `source`
  and `table`. `impact` and `chain` keep the refusal: their answers are long.
- **Places in the code are targets:** a file, `file:line`, `file:name`, and
  for `chain` a component by its short name.
- **`overview` and `unresolved` are compact by default** (`detail`), at most
  about 15,000 characters: a page holds as many rows as fit. `detail: "full"`
  gives what they gave before.

The masking rules now check a line for the characters and words a rule needs
before they run its expression. Their result is the same: compared on 367,000
lines of five repositories and this one's fixtures, 1,248 of them with a
credential or what looks like one, without a difference.

## Consequences

- The MCP server has sixteen tools. Envelope version 1 stays: fields were
  added, and `not_found` became an answer with the unknown `no_match`.
- A client that read `unresolved` rows by `id` passes `detail: "full"`, or
  uses `at`, which every tool takes as a target.
- The first search after a start costs as much as any other.

## Known gaps

- A search reads one line at a time: a text that a line break splits is not
  found.
- What masking does not recognise (ADR 0122, known gaps) can be found, as the
  source view shows it.
- Files the index leaves out are not searched: ignored files, binary files and
  files added since the last index.
- An expression without a fixed text reads every line and can reach the time
  limit in a large repository. The answer then counts the files not searched.
- The nearest names are found by letters and words. A name with another word
  for the same thing is not among them.

## Addition of 2026-12-27: the search in the web UI

**Status:** Accepted (delegated review, 2026-12-28)

### Context

The search was in the terminal and for agents only. In the web UI, jump-to
finds names and paths; a user who looked for an error message or a setting
found nothing there and had to leave the app.

### Options considered

**When a search starts.** On langflow (10,233 files) a search for a whole word
takes about a second, one for its first letters up to the time limit, because
they are on nearly every line. (1) At every key, or after a pause: of the
searches started while a word was typed, 1 of 19 and 1 of 5 finished. (2) On
Enter (chosen): one search, for what was meant.

**Where the text of the side panel comes from.** (1) A new endpoint for a file
by its path: a second reader of files with rules of its own. (2) The lines
around each match in the search's answer: no whole file, and up to 500 times
the text. (3) Pages of the existing source endpoint (chosen).

**Who finds the matched parts.** (1) The browser: it reads some Go expressions
differently. (2) The server (chosen).

### Decision

- **`GET /api/v0/search/text`** answers `SearchText` for a repository and, with
  one time limit and one page across its members, for a project. Rows TX-1 to
  TX-17 of the [claim contract](../contract/claims/text-search.md) say what an
  answer may state. It adds the matched parts of each line, the number of
  matching lines per file and an editor link per line, and lists files in
  folders whose name starts with a dot last. The terminal and the MCP tool
  keep path order.
- **`GET /api/v0/source`** takes `from`, a page of 400 lines of the node's file,
  and `mark`, whose matches on the returned lines it adds. The request still
  names a node, never a path (ADR 0044), and the marks are found on the masked
  lines, so neither confirms a credential.
- **Jump-to has two sides**, "Routes & symbols" and "Text in files", switched
  by Shift+Enter; each keeps its result. A text is searched on Enter and again
  when a chip or an option changes; a new search aborts the one before.
- **A side panel** shows the whole file of the selected row on both sides. Only
  the lines in view are in the page, and pages are read as they come into view.
- **`graphvein mcp` answers what it has read** before it ends with its input.
  The session ended at once and lost the answers still being written. The wait
  ends with the last answer, when the output is closed, or after 2 minutes.

### Consequences

- A file saved while it is searched is the answer `index_changed`, which the
  web UI asks once more.
- In a file that changed after the search the panel says so and points at no
  line.

### Known gaps

- Two searches in two browser tabs share the processors; neither is refused.
- The panel has no syntax colours.
