# ADR 0142 - Places of passwords, and the address of a published port

**Status:** Accepted (delegated review, 2026-12-28)
**Date:** 2026-12-27

## Context

The security overview shows what the code and the deployment files declare.
Two of its kinds had no stored facts to rest on.

**Passwords and tokens.** The source view hides credentials ([ADR
0122](0122-credentials-in-source-code.md)), and hides too much on purpose: 202
lines in three repositories, of which 16 were passwords or tokens in code,
deployment, CI or example files. The environment entries that are stored do not
say whether a value is fixed or a variable.

**Published ports.** The long form of a Compose entry was stored without its
`host_ip`. An entry bound to `127.0.0.1` would have been shown as open on every
address of the machine.

## Options considered

**Which texts are entries**

- **Every line the source view hides.** Icons, translations and lock file
  versions would fill the list. Rejected.
- **A search by random look.** Most random texts are no secrets, and most
  passwords in Compose files are words. Rejected.
- **A closed list of forms** (chosen): private keys, tokens in a form one
  service gives them, addresses with a password, and a fixed value given to a
  name that says it is a secret.

**How code is read**

- **From the syntax trees.** They are gone when links are made, so every
  language's cached facts would hold one more list, and a cached list of
  literals is what ADR 0122 avoids. Rejected.
- **From the text, line by line.** Comments, literals over several lines and
  conditions are not told apart. Rejected.
- **From tokens** (chosen): one small reader splits a program into words,
  literals and signs and leaves comments out. It knows per language how
  comments and quotes look, and nothing else.

**What is stored**

- **A hash or the length of the value**, to tell two entries apart. Both say
  something about a short password. Rejected.
- **Name, form, file and line** (chosen).

**What the list says about a text such as `replace-me`**

- In a Compose file the service runs with it until someone replaces it, so it is
  an entry (chosen). It is marked as a text to replace, has a count of its own
  and comes last. In an example file it shows where a value goes, and is none.

**Which name is shown**

- **Every name as written.** The key of a map can be the token itself:
  `USERS = {"<token>": "alice"}`. Rejected.
- **Only names of a shape people give, and none from a map of tokens, users or
  keys** (chosen). The place keeps its file and line. Some harmless names are
  lost.

**What a name says**

- **A secret word anywhere in it, less a list of endings.** Every new ending is a
  wrong entry first: `NEXT_PRIVATE_UPLOAD_REGION`, `reset_password_per_user`.
  Rejected after a judged sample.
- **The last word, from a closed list** (chosen). `API_KEY_ACME` gives nothing
  then.

- **The last word, and the word before a product** (added after a second sample).
  In `API_KEY_ACME` the last word is no kind of value. In 46 public repositories
  and the corpora this gives no further place.

**Whether a place is a fact**

- **A fact of the text.** The text is one, but that it is a password is read from
  its name: 3 of 66 places in a second judged sample held something else. Rejected.
- **Inferred, with one shared assumption** (chosen), 0.9 for places found by name
  or form (57 of 60, without the keys and tokens below). Private keys and tokens in the format of a service have their own count,
  10 of 10, which the bands for inferred links cap at 0.6.

**Addresses given to a base class**

In two of 36 repositories (seerr and Maintainerr, 6 and 4 classes) a class per
service hands its address to one base class that sends the requests.

- **A client call per class.** The request stands in the base class; counting it
  again would change every count of calls. Rejected.
- **A record on the file and an edge `calls_external` from the class** (chosen), when
  the base class makes an axios instance with exactly that parameter and a request
  goes through it. Inferred at 0.3 until places are judged. Every other public address
  at `super(...)` is counted as not followed.

**Which group a file is in**

- **By its ending.** Settings of a test suite are counted as deployment. Rejected
  after a judged sample.
- **Wider test and documentation scopes.** They decide which routes and calls are
  production's; a folder `e2e` or `suites` would change both. Rejected.
- **One table for groups beside them** (chosen), `testscope.GroupOf`, which asks
  both scopes first.

## Decision

1. `internal/extract/secretplaces` reads the retained sources of a run (rows
   SO-1 to SO-8, SO-24 and SO-25 of the [claim
   contract](../contract/claims/security-overview.md)) and stores the places on
   the file's node as `secret_places`. Nothing is cached: every link pass reads
   anew. Files over 2 MB and lines over 5,000 characters are searched for private
   keys and tokens of known services only, and the place says so.
   Every place is inferred and stored with its confidence and the id of its
   assumption. Published ports are facts.
2. No value leaves that package, nor a part, the length or a hash of one. A
   file it fails on gives the diagnostic `secret_places_unread`, which names the
   file only.
3. A Compose port entry is stored with its `line` and `host_ip`, a service with
   its `network_mode`. `deploy.ReadPort` says where the entry opens the port.
   Without an address that is every address of the machine; a variable without a
   default makes it "not known", also in `${PORT}:80`, where the variable may
   hold an address.
4. `GET /api/v0/security` answers with one object per kind: count, groups, what
   was read, a line for the page and the rows, and with the list of what to look
   at first. The login checks are a kind with its counts only: their routes stay in
   `GET /api/v0/access`, and their entries of the first list are made here, so that
   every reader of the answer gets one order. Outside systems (from the stored client
   calls, one row per public host) and routes without a caller (the verdicts of ADR
   0114) are further kinds. An explanation several rows share stands once, with an id and
   the number of rows, and the rows name the id.
   A count of zero counts the files read to the end only and speaks of what is
   outside tests, examples and documentation. The answer lists the
   others by cause. The rows can be exported ([ADR 0143](0143-files-for-readers-without-graphvein.md)).
5. A Compose file that `include` or `extends` names is read as a file of its own.
   One that is not in the index gives a diagnostic without its name, unless the
   name is a path of the repository.
6. The MCP tool `security` (row MC-60) gives the same answer in the same order, and
   the rows of one kind on request.
7. An index of an earlier version answers `known: false`. It never answers with
   a count of zero.

## Consequences

- File nodes with a place have a new attribute, and Compose services new members
  in `ports`. No link, identity or confidence changes.
- A file whose classes give a base class an address has `base_class_addresses`, and
  the architecture view shows the outside systems they name. `service_identity` of a
  call to an outside system through a variable has the `scheme` of the value.
- A repository has to be indexed again before the overview has facts.
- A row's key holds no line, so an entry a user accepts later keeps its key when
  the line moves. Renaming the file or the name makes a new entry.
- Passwords in tests, examples and documentation are counted apart.

## Known gaps

- A password without a telling name (`connect("root", "x")`), one built from
  pieces, and one in a call's plain argument are not found, except a text typed into a
  password field and the user and password of `curl` and `base64`.
- A name in small letters that ends with a product (`apiKeyAcme`) gives nothing.
- A comment that says what a file is for ("test keys only") is not read, and neither
  is a form such as `.env.docker` recognised when no file of the repository copies it.
- Which routes lead to an outside system is known for handlers that are functions
  of their own; what a handler written in place calls is not stored.
- Calls that a library makes by itself (a payment provider's), requests of Node.js's
  `http` and `https` modules, `curl` in scripts, WebSocket connections, and addresses that a Python class gives its base class are not read.
- SQL (`PASSWORD 'x'`) and XML are not read.
- A name that says secret and holds a public key by design (a search key a site
  ships) is listed: the text does not say which it is. Supabase's anon key and
  the key of a Firebase configuration are known and marked.
- A key in a map whose name says nothing about tokens or users is shown when it
  has the shape of a name.
- `ports: !reset` and `!override` are not read; the file is named as not read.
- Compose files are read one by one. An override that removes or adds a port, a
  profile that is not started and a firewall are not taken into account, nor is
  an env file that sets a variable with a default.

## Revision 1 (2026-12-31, v0.4.5)

**Status of this revision:** Accepted (delegated review, 2027-01-01)

Places found by name have the confidence 0.6: 46 of 60 places held a password, a
token or a key, chosen from what the count shows (code, build and deployment, without
tests, examples and documentation) and judged by somebody who did not build the rules.
The sample behind the 0.9 above held tests, too. Values whose own words say that they
stand for one (`mock-api-key`, `NO-DEFINED`), names and references of a variable
(`env(NAME)`) and examples that a script prints are no longer listed; the row SO-6 of the claim contract has the rule. A view hides them as before.
