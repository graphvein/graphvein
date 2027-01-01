# ADR 0149: Answers that survive the request and the restart

**Status:** Accepted (delegated review, 2027-01-01)

## Context

The first views after a start read much of the index from the disk: about
0.9 GB for a repository of 12,000 files. On a disk that gives 50 MB/s the
status, the map, "couldn't read" and Security took 15 to 16 s each. The page
gave up on a request after 15 s, and the server then threw its nearly
finished answer away, so "Retry" started again and failed again.

## Part 1: a request that is gone

Options: (a) a longer limit in the page only: a reload still starts again;
(b) the server finishes an answer although its request is gone, and lets a
request that comes meanwhile wait for the same one; (c) a queue of
background jobs with an address to ask for the result: a new interface for
every view.

Decision: (b), and the page has no limit for reads.

- An answer is made in its own goroutine, whose context ends only when the
  index is closed or the server stops. Its key is the answer cache's (path,
  query, fingerprint, generation; ADR 0087), so a request joins only an
  answer that the cache would serve it. An answer that read files of the
  checkout is given to a joined request only while they are unchanged.
- At most four answers that nobody waits for go on. Beyond that the one left
  first is stopped, so clicking through many views can't pile up work.
- `GET /api/v0/status` is never shared, and its check ends with its request, as
  before: a check describes the files when it started, so a later request that
  got its result could miss an edit. Part 4 keeps it from starting again at
  zero.
- The time a client may take to read an answer (2 minutes) starts when the
  answer is written, not when the request came.
- The page waits, and says from 3 s on that it loads the index and for how
  long. It shows an error only when the connection fails or the server
  answers with one. A change (POST) keeps its limit.

## Part 2: a restart

The answer cache (ADR 0087) lives in the server's memory, so every start made
the answers of the Overview again, from the whole index.

Options: (a) store finished pages of the UI: another thing to keep in step
with the code; (b) save the answers of the Overview with the index, under the
key the answer cache uses; (c) save every answer the server makes: a server
that only reads would then write to the disk.

Decision: (b).

- A run, in the terminal or started from the app, ends by making the five
  cached answers the Overview asks for and saving them in the parse cache
  (ADR 0150), with the digests of the checkout files that they link to.
- Their key is the path and query, the fingerprint of the answer cache
  (latest run, `graphvein.yaml`), the version of the program (for a build
  without one, the digest of its file) and the folder, whose path editor
  links hold. The server reads them where its memory has none, and checks the
  files as it does for its own answers.
  This also holds for a server that is running while a run in the terminal
  ends.
- They are never needed: without them, or with another program, the server
  makes the answers as before. A failure to save them only logs a warning.
- They are saved only for an index of at least 64 MB (`index.db` alone). Making
  them costs every run that found a change one to a few seconds, and below that
  size a start gains little: from a disk that gives 50 MB/s the first Overview
  is there after 1.7 s without and 0.5 s with them for an index of 45 MB, and
  after 2.4 s and 0.5 s for one of 60 MB. For one of 350 MB it is 12 s and 1.2 s.
  An index that falls below the limit drops the rows of earlier runs.
- With Postgres they are neither saved nor read. Editor links in them hold the
  folder of whoever ran the index, which a database shared by a team must not
  hold, and nobody else could use them.
- A test holds the list of requests against the page.

Known gap: a project's answers are not saved, because they depend on every
member and the link pass.

## Part 3: a run with nothing to do

A re-index of an unchanged repository parsed nothing but linked everything
again: 3 min 9 s and 7.3 GB for 12,000 files, more than half of a first run.

Options: (a) end when no file's content changed: wrong, since a run also
reads names, Git's index, settings and some ignored files; (b) list each of
these by hand in the check: the list goes out of date with the next pass
that reads something; (c) record what a run reads while it reads it, and
compare that.

Decision: (c).

- The scan runs as always. Its whole result (each file with its hashes, the
  names skipped, the folders, what was left out and why, its diagnostics) is
  one digest with `graphvein.yaml`, the options and the extractor version. The
  digest of the program itself is compared too, so another build never skips.
- What a pass reads beside the scan goes through `internal/outside`, which
  notes the read. The next run repeats these reads and compares. A test fails
  when a package of the run reads a file, a folder, the environment or a
  command in another way.
- The commit and whether the files are exactly that commit are compared, since
  the run stores them: a commit without a change of a file leads to a run.
- The record is kept in the parse cache under the id of the run it is about,
  and written last, after the answers of part 2. A run that is stopped before
  leaves none, so the next one makes the answers.
  Another indexer's run, an ingest or a deleted cache leave no record of the
  latest run, and the next run does all its work.
- A run that could not parse a file, or that a time limit cut short, leaves no
  record: the next one may read more.
- The stored run stays as it is, with its time. The record notes when a run
  last found nothing changed (`index.checked_at` of the status).
- `--force`, `{"force": true}` and "Force re-index" do all the work.
- In a project each member ends early on its own; the link pass always runs.

Known gap: a new entry that an ignore rule leaves out (a log file, a build
folder) leads to a full run, because the names left out decide some facts.

## Part 4: the check of the files

After a restart of a Windows laptop the first status of a repository of 41,836
files took 102 s, and all other answers together 10 s. The same check took 2 s
when it was repeated: opening and reading a file for the first time costs about
2.4 ms there, one after the other. The page waited for the status before it
asked for anything else.

Options: (a) compare sizes and times only: fast, but an equal size and time is
no proof, and "Fresh" would be a guess; (b) let the page draw everything
without the freshness, and compare every content behind it; (c) keep the
hashes in a file for the next start: every start would trust a file's time
over days.

Decision: (b).

- `GET /api/v0/status?wait=false` answers at once from the index, with the
  freshness `checking` and the progress of a running check. The page asks for
  it beside the status it waits for, and every second until that one answers.
  A parameter, and not a new meaning of the present request: scripts and
  `graphvein mcp` still get a result or wait.
- "Fresh" is said only after the content of every file was compared.
- The check begins with the files that most likely changed (not in the index,
  or of another size), so a change usually shows within a second. A size alone
  proves nothing: Git may have changed the line ends.
- 32 files are read at once, by the check and by an index run. Opening is
  waiting, not work: with 2 ms for each, 12,262 files took 28 s with 1 reader,
  7.2 s with 4, 3.7 s with 8, 1.9 s with 16, 1.1 s with 32 and 0.8 s with 64.
- While the page waits for a view made from the index, the check reads one file
  at a time: it would otherwise take the disk from the view.
- An answer made from files of the checkout is served again only after these
  were compared, which for "Couldn't read" can be thousands. With `wait=false`
  it is served as it was made for its run. The Overview's card asks so; the
  section itself doesn't.
- The server remembers the hash, size and times of every file it read, some
  300 bytes for each. Another check reads a file again when one of these
  differs, or when the file had changed within 2 s of its reading (as Git's
  index does). A check that ended with its page goes on where it stopped.
  The page, the workspace list, the change report and the project share this
  memory. A restart keeps nothing of it.
- An index run reads every file, always.
- A view that was drawn before the result keeps its place: its stale banner
  comes with the next visit, and the badge in the top bar tells at once.

Known gap: Windows tells no time of the last change of any kind. A program that
writes a file of the same size and sets its old time back goes unseen there
until a restart or the next index run.

## Consequences

- A page that is closed can leave up to four answers being made; they read
  the store and hold the memory of one answer each.
- A server that hangs without ending its connections shows as loading with a
  growing time, not as an error.
