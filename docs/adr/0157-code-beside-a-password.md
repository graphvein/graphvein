# ADR 0157 - The code beside a password

**Status:** Accepted (delegated review, 2027-01-01)
**Date:** 2026-12-31

## Context

Every place in the code can be looked at in the app, but for the passwords and
the published ports of the security overview: the line, or one beside it, holds
the value. The source view hides what it recognises ([ADR
0122](0122-credentials-in-source-code.md)), line by line and from the text alone.
Of 108 planted files of all kinds, 71 still showed a value: over several lines, in
a list, in a comment, behind an option of a command, beside its name in another
member, under a name only the security facts know.

The source endpoint answers any client. A value the page hides, or that only one
request of the page asks to hide, has left the server all the same.

## Options considered

- **No code at these places.** As before: the reader opens the editor for each row.
  Rejected by the developer.
- **Hide in the page.** The answer holds the value. Rejected.
- **A stricter masking on request**, for the rows of the security overview.
  The same lines without the parameter, the text search and the MCP tool would still
  show the value. Rejected.
- **Hide the whole line of a place.** Safe for the line, says nothing about its
  neighbours, and hides the name and the host a reader wants to see. Kept only
  where a value is not found as it is written.
- **One masking for every answer that holds lines, by the reader of the security
  facts** (chosen).

## Decision

1. `secretplaces.Ranges` finds the parts of a file that no answer shows:
   what `secretclass.HideLines` hides and what the rules HM-1 to HM-6 of the [claim
   contract](../contract/claims/security-overview.md) find in the whole file. The
   source endpoint, the text search, the text of a decision record, the overview
   pages an agent writes and the MCP tools `source` and `search_text` use it. The
   rules follow one principle, not a list of forms: what could be the value beside
   a secret name is hidden, and a closed list says what could not. In doubt it is
   hidden.
2. It reads the file as it is now, by the rows that record a place, so the text of
   a recorded place is hidden in every answer, also in a changed file.
3. Where a value is written in another way than it was read, the rest of its line is
   hidden. A file the reader fails on is hidden as a whole.
4. Neither time nor a hash tells a hidden text. The ranges of a file are looked up
   by its path and content hash before anything is asked of its text, and the search
   compares only the text with its stars. An index run finds the ranges of the files it
   read and keeps them in the parse cache ([ADR
   0150](0150-parse-cache-in-its-own-file.md)), as positions without a text; the
   server finds those of a file that changed since. `content_hash` in an answer of the
   server is an HMAC with a key made at its start: the plain hash of a file lets anyone
   who sees the rest of it test a guess. The hashes `graphvein.yaml` keeps can have no
   such key, because the file is shared. For a function or a route with a hidden part they
   are made of the text as it is shown, for a hop without its texts. The plain hash of an
   older entry fits as before and is written anew by the next edit.
5. The code window and the MCP tool `source` say once that Graphvein hides
   passwords and tokens, when a line has one.
6. `unchanged=1` on `GET /api/v0/source` gives lines only while the file is the
   indexed one. The rows of the security overview ask with it: in a changed file the
   line may be another one. The state says why there are no lines.
7. The answers whose lists name places have the editor links for them:
   `shape_links` also for `shares_code` and `uncalled`, and `place_links` for the path
   values of the Explorer and the suggestions of Try it.
8. Rows of `passwords` and `ports`, and calls to outside systems that are no stored
   node, have `source`, the id the source endpoint takes.

## Consequences

- More is hidden in every view of code. In 16 public repositories (10.6
  million lines) 1,600 more lines have a hidden part than line by line. Of 200 of them,
  chosen at random, 16 hold no secret; the others are made-up passwords and tokens of
  tests, examples and deployment files.
- The text search doesn't find a hidden text. A search answers for it as for a text
  that stands nowhere.
- A line is hidden by what stands in the rest of the file. The file is read once for
  each content (about 5 % of the processor time of a first index: 38.2 instead of 36.4 seconds on
  umami), once, and nothing in a run without changes. The positions of langfuse, 10,400 files, take 285 KB. A search for `const` then takes 2.0
  seconds instead of 2.8 to 3.3; one for a rare text 1.3 to 1.6 instead of 0.8 to 1.0, because
  every file is looked up by its content.
- `content_hash` in the server's answers has the form `keyed:...` and changes with
  each start of the server. It still tells whether two texts are equal within one run.
- No stored fact changes, but the line of a place below a literal that goes on
  behind a backslash: it was too small by the lines of that literal.

## Known gaps

- A password where nothing says that it is one stays readable: an argument by
  position of a call that is no login, what another call is given (`hash("...")`), a user
  and a password on a line without a name, three words under a name that is no password,
  a password with white space in an address, a word under an ordinary name
  (`GREETING=`), a word in a path, a word given as an example in an API
  description, a default whose parameter is called `token` when it is a word of
  letters only.
- A value whose words are the name of a secret stays readable, also when it is a
  password: `dbpassword`, `jwt-secret`, `summer-token-rain`. Letters that only hold a
  secret word (`summertokenrain`) are no name and are hidden.
- Files over 2 MB are masked line by line only, as before. A line over 64 KB is shown
  up to its first 8 KB.
- A text of fewer than six characters, or of fewer than twelve without a digit or a sign,
  and a word of ordinary letters are hidden where they are given, not elsewhere in the file: `shop` may be a password in one line and an
  image in the next. Neither are the usual names of products and defaults (`postgres`,
  `changeme`), nor a word that a program uses as a name,
  nor a text that also stands under a name that is no secret.
- `graphvein.yaml` is shown as it is in Settings (ADR 0122), with the plain hash of its
  text, which an edit needs. A plain hash that v0.4.4 wrote into it is shown until the next
  edit. A change of the hidden part alone does not show at a mark.
- A portable index file and `graphvein changes --json` hold the plain hashes: the index
  compares files with them. They are made by a command of the user, not by the server.
- Hidden text keeps its length.
