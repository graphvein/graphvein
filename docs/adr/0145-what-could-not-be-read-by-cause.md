# ADR 0145 - What could not be read, by cause

**Status:** Accepted (delegated review, 2026-12-28)
**Date:** 2026-12-27

## Context

The page "What Graphvein couldn't read" (ADR 0089) opened with five numbers and
listed everything below them. The numbers overlapped, one line of code could
appear in four lists, and no number said what it meant for the reader. The
questions a user can answer (ADR 0108) stood in a panel above, apart from the
gaps they close. The page, its copied text, the Overview's card and the MCP
tools each had words of their own.

## Options considered

**Where the grouping and the words are made.**
1. In the web UI, from the lists of `GET /api/v0/unread`. Coding agents get
   other words, and distinct counts can't be made from lists that are cut.
2. In the server, as a view of its own (chosen). `GET /api/v0/unread` keeps its
   form for those who use it.

**Where a question stands.**
1. In the panel on top, as before. It moves the causes down.
2. In the cause it helps with (chosen).

**What may add routes.** The Express linker names every function given to a
router that it can't prove to be a router, so a login check at 17 places was
listed 17 times.
1. Leave out functions by name. A name proves nothing.
2. Leave out the functions the login check reader follows or knows by their
   library (chosen): they get a request, a response and next, so they add no
   route.

## Decision

- `GET /api/v0/unread/causes` answers the causes in a fixed order (only the
  causes that take whole source files off the map, folders left out, files not read,
  languages without a reader and TypeScript configurations, stand by the number of those files), each with its
  words, at most five items first and the whole list with the stored codes
  (rows CR-53 to CR-60 of the claim contract
  [couldnt-read](../contract/claims/couldnt-read.md)). The page shows the causes
  on the left and one of them on the right; each area scrolls on its own. The
  Overview's card shows the same rows.
- Routes, files and calls are counted once per cause. The counts are new names
  in `counts`; the names of ADR 0089 stay.
- `GET /api/v0/questions` says which cause each question belongs to and how many
  answers it takes (rows HR-54 and HR-55 of
  [help-read-more](../contract/claims/help-read-more.md)). Questions about the
  same routes need one answer, and an answer that places all of them closes the
  others. An answer keeps its row when its cause is gone.
- A folder left out because of its name (ADR 0144) can be brought in from the
  page: a question of the new kind `include_folder` writes its line to
  `.graphveinignore` after a preview, with the guards of every other answer
  (row HR-53).
- A list of at most five items has one view, with the codes and the whole reasons:
  a switch would lead to the same items.
- Every place the page names has the code icon and the editor's logo at the end of
  its row, and an opened answer shows the lines it is about. The text comes from the
  source endpoint (ADR 0044), which takes a line of a stored file. The request names
  a stored file's identity, so its rules stay: no other file is read, and
  credentials are masked. For a file outside the index there is the editor only.
- The MCP tool `unresolved` has the causes in its first page and the whole list
  behind one with `cause` (row MC-61).

- A TypeScript configuration that builds on a package outside the repository is a
  cause of its own. The index holds the number of imports it leaves without a
  target, not its name; the name is read from the stored files again (row CR-60).

## Consequences

- One gap has one wording, in the server.
- Languages whose function calls are not read (Java, C# and Dart), and
  programming languages without a reader, are causes of their own. The page
  said nothing about the first and hid the second among images and text files.
- The first page of `unresolved` reads two more views.
- The marks of the question kinds are gone from the marker table: the cause
  says the kind.

## Known gaps

- Two unknown places that are alternative ways to the same routes are taken for
  places on one way: one answer closes the question about the other. The other
  place stays in the whole list, where its path can be entered in the Explorer.
- A question that needs an index run to show its effect says "Index again"; the
  page doesn't start the run itself.
- In a project with several members the page shows every member's causes, but
  asks no question, as before.
