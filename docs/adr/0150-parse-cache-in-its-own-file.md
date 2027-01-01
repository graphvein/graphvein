# ADR 0150: The parse cache in a file of its own

**Status:** Accepted (delegated review, 2027-01-01)

## Context

The parse cache (ADR 0006) keeps the facts of every file, so that a run parses
only what changed. It was a table of the index. For a repository of 12,000
files it took 2.9 of the 3.4 GB of `index.db`, and only index runs read it.
Copying, moving or backing up an index carried it along, a damaged
page in it made the whole index unreadable, and nothing in it could be deleted
without a new index.

## Options

- (a) Leave it, and compress the rows: about a third of the size, more time for
  every run, still in the way.
- (b) A folder with one file for each source file: many small files, slow on
  Windows, and no transaction for the rows of one file.
- (c) A second SQLite file beside the index.

## Decision

(c). The SQLite store keeps the table `fact_cache` in `<index>-cache`
(`index.db-cache`), in WAL mode with `synchronous=NORMAL`: a power cut can lose
its last rows but not damage it. The rows, their keys and the interface of
`store.Store` stay as they are. The outputs of the entry point passes, the
record of a run's inputs and the saved answers (ADR 0149) are rows of it too.

A new cache file has pages of 32 KB instead of 4 KB: most rows are larger than a small
page, and a row spread over many pages takes longer to write and to read.

**Nothing in it is needed.** Every row is found by the content it was made
from, so a cache that is older, newer or of another folder gives no wrong
fact. A writer that finds the file missing, damaged or of another format
starts with an empty one; damage that shows only while a run reads removes the
file, and the run starts once more by itself. When the damaged file can't be
removed (on Windows, while another process has it open), the run works with an
empty one of its own, `index.db-cache-spare`, and removes that at its end. A
reader goes on without it. Deleting the file is always allowed while no index
run is going on.

**Two files, no common transaction.** The run commits to the index first. Then
the cache drops the rows of files that are gone. A crash between the two leaves
rows that nothing asks for, and the next run drops them.

**Who opens it.** An index run, under the index lock, for as long as it runs;
two processes that find no file create it one after the other. A reader
(`serve`, `status`) opens it for one read and closes it, so that on Windows it
never keeps the file from being deleted.

**Existing stores.** The first index run deletes the rows in the index, under
the index lock; no other command does. It doesn't move them: they are of
another extractor version, so no run could use them. Then it compacts the file
once (`VACUUM`), as it already does after an upgrade that removed credentials.
Both are transactions of SQLite: a crash leaves the index as it was or as it
should be, and the next run finishes the rest, which it recognises by one old
row that is deleted last. A lack of disk space for the compaction only leaves
the file large. No schema version changes: v0.4.4 and this version open each
other's stores, and going back costs one full parse.

**Moving an index.** `graphvein store move` takes the cache along when both
places are on one disk, and deletes it otherwise. A switch of portable mode
deletes it. The next run that has something to do then parses every file once.

**Postgres** keeps the table in the database: it is shared by a team, read by
key, and its pages are the server's to manage.

## Consequences

- A start reads about as much as before (447 instead of 451 MB for the
  Overview of the repository above): SQLite skipped the cache's pages already.
  What makes a start fast is the saved answers (ADR 0149): 13 MB.
- `graphvein store where`, `store list` and Storage in Settings count both
  files.
- A copy of `index.db` alone is a complete index.
- The first run of this version writes the index file anew once, which takes
  free space of about its size without the cache.
