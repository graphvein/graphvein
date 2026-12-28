# ADR 0122 - Credentials written in source code

**Status:** Accepted (delegated review, 2026-12-26; released in v0.4.3)
**Date:** 2026-12-23

## Context

A call such as `fetch('https://user:password@host/api/items?token=...')`
stored the password and the token: in the call's identity, name and URL
expression, in the origin of its paths and in the edges to it. From the
store they reached the web UI, the HTTP and MCP answers, project links, the
change journal and exports. The fact cache, which is in the same database
(for a team, a shared Postgres), held far more: every string constant,
connection string, option default and header literal of every file.

The secret classifier (`internal/secretclass`, [outbound
HTTP](../contract/claims/outbound-http.md)) already covered environment
values, and the server-side passes masked user information and token-like
path pieces. JavaScript client calls, query values, column defaults,
documents and the cache were not covered.

Two conditions hold for any solution. Masking must not cost a link: a path
segment can decide which route a call reaches. And ordinary text, such as
slugs, version names, UUIDs and file names with a hash, must stay readable.

## Options considered

- **Mask in each extractor.** Every new extractor and field is a new
  place to forget. Rejected.
- **Mask the stored facts for good, at extraction.** Simple, but the
  linkers then read masked text: a path segment, a format string or a
  constant loses what decides a link. Rejected.
- **Do not cache a file that holds a secret.** Correct, but such files
  would be parsed on every run, and what is a secret would have to be
  known exactly. Rejected.
- **Keep the exact facts in memory, and mask at the two places where
  anything leaves the run: the fact cache and the records** (selected).

## Decision

**Records.** Every link is made on the source's own text. Then one step
(`internal/secretmask.Records`) masks all nodes, edges, diagnostics, the
cached output of the entry point passes and the run's settings:

- user information of a URL is dropped, host and port stay;
- the literal value of a query, fragment or path parameter with a secret
  name, and a random-looking value of any parameter, becomes `{redacted}`;
  so do the password of a `key=value` connection string, of a SQL
  `PASSWORD` clause, of curl's `-u` and of a bearer header, and any known
  token (SEC-3);
- a random-looking path segment, and the last segment of a Slack, Discord
  or Telegram webhook whatever it looks like, becomes `{redacted}`, unless
  the same segment stands in a route of the repository: there it is part of
  the route table;
- the literal default of a column, parameter, option or `${name:default}`
  whose name is secret, and a literal given to a secret name in any stored
  expression, becomes `{redacted}`;
- in a route's middleware, wherever the route repeats it, and in
  diagnostics, so does every literal in a call whose name takes a credential
  (`basicAuth`, `requireToken`, `cookieParser`), and what a function given
  to such a call compares its argument with. The name of a secret
  (`x-api-key`), of a role, of a strategy and an option that says how the
  call works stay; a right such as `users:read` stays unless the call's name
  holds basic, token, key or secret, where it may be a user and a password;
- in the address of an environment value (`.env`, a Dockerfile's `ENV`,
  Compose, Kubernetes), and where a record repeats that address, so does a
  random-looking path segment of 16 to 19 characters.

The literals of an expression are read as the text they build:
`'?token=' + encodeURIComponent('x')`, `['https://u:', 'x', '@h'].join('')`
and `"?token={t}".format(t="x")` are found like `'?token=x'`. What fills a
credential's place in is masked to the end of its operand, except the name
a call reads it by (`getItem('token')`). A call that makes another text of
its argument (`QueryEscape`, `hashPassword`) reads nothing by it.

A name is secret when it holds password, token, secret, credential,
signature or a similar word anywhere, separators and case ignored, or is
`auth`, `sid`, `key`, `otp` or `pin` as a whole, or as the last part of a
name in brackets (`user[pin]`). A name that ends in type,
name, id, count, length, reset, expires or limit says something about a
secret and is none, except Vault's `secret_id`; `tokenizer` is no secret word.

What the code fills in at run time (`${token}`) stays. A call whose text
changes gets the identity of its masked text; calls that become equal keep
separate identities by the existing `@2` rule, in source order. All other
identities are byte-identical.

A stored `{redacted}` segment is matched again when projects are linked. It
then counts as a literal of the call: it takes a route parameter, as its
value did, and equals no literal segment.

"Random-looking" is SEC-4 with one more test for text in code: a part of
ten or more characters that is not made of words. Most neighbouring letters
of a word are one of 200 common pairs; in random text a third are. A UUID, a
name with a number in it (`zigbee2mqtt`, `testBinaryToHexDigit4`) and a file
name with a hash are no secrets, nor is a 40 or 64 character hash after
`sha256:` or a segment such as `commit` or `blob`; elsewhere it is one.

**Fact cache.** Before a file's facts are saved, every literal of its source
that may be a secret is replaced by its position in the source
(`<~start:length~>`). An entry is only read together with the source of the
same content hash, so reading it puts the exact text back. The search for
such literals can therefore be generous (every literal near a secret word)
without changing a fact.

**Stores of earlier versions.** Schema version 7 changes no table. Its
migration applies the same step to every repository in the store: graph,
diagnostics, run settings, journal, pins, branch snapshots and project
links, and empties the fact cache. Older programs refuse to open the store
afterwards. One that was indexing into the same Postgres database during the
upgrade is stopped too: `fact_cache` and `index_runs` get a column
`credentials_masked` without a default, so its inserts fail ("null value in
column "credentials_masked" ... violates not-null constraint") and its run
rolls back. On SQLite the index lock keeps two programs from writing one
store. `graphvein status` says that an older index must be made again and
leaves the store as it is.

A declaration in `graphvein.yaml` names a base expression by its stored
text. Keys an earlier version wrote with a credential in them mean the same
expression.

SQLite keeps deleted text in free pages. The first writer therefore runs
`VACUUM` once and truncates the write-ahead log; `user_version` 1 marks a
clean file, and a failed attempt is repeated by the next index run.
Postgres keeps old row versions until a vacuum reuses their space.
Graphvein empties the fact cache with `TRUNCATE`, which drops its file, but
does not run `VACUUM FULL` by itself: it locks the tables of a database that
others use. An administrator should run it once, and backups and the
write-ahead log archive keep what they held.

**Source view.** `GET /api/v0/source` and the MCP `source` tool show a file
as it is on disk. They show the characters of a credential they recognise
as `*`, column for column: the credentials of a URL, a known or
random-looking token, a literal given to a secret name, the value of a
secret name in a configuration file to the end of its line, and the lines of
a private key. The view stores nothing and shows the reader's own file, so
where a rule could hide ordinary code it shows it: hashes, translations,
the names of secrets, certificates, the checksums of a lock file.

The settings page is the exception: its editor holds the text of
`graphvein.yaml` that it saves again, so it shows that file unchanged. A
refusal of `graphvein.yaml` quotes the refused value without its credential.

## Consequences

- No link, confidence or count changes.
- The first index run after the upgrade parses every file, and a store must
  be indexed once before it can be read (as after any schema change).
- A credential that was in a shared database should be replaced: masking
  does not undo that others could read it.

## Known gaps

- No rule can tell a password of ordinary letters where nothing says that it
  is one: a path segment, the argument of a call without a telling name
  (`check('x')`), a constant with an ordinary name, free text. Such a value
  is stored where the place itself is (a call's expression, a title, a
  column default), and in the fact cache.
- Random text of 16 to 19 characters is recognised only in the address of an
  environment value: elsewhere four in ten names of that length would be
  masked. Of 20 characters 1 to 11 in 100 are missed, of 32 and more under 3.
- Content hashes cover the source text, credentials included.
- A credential in a file or directory name is not masked.
- Records of an external indexer (ADR 0010) are stored as it sends them.
