# Security overview: what the files declare

ADR 0142. `internal/extract/secretplaces` (rows SO-1 to SO-8, SO-20, SO-21,
SO-24, SO-25),
`internal/extract/deploy` (SO-12 to SO-14, SO-19, SO-22, SO-23),
`internal/extract/clients` (SO-26 to SO-28) and `internal/server`
(rows SO-9 to SO-11, SO-15 and SV-*, `GET /api/v0/security`).

Rows about ports and routes state a fact of the text and have neither an assumption nor a
confidence. Every place of a password, token or private key is inferred, because
its name or its format says what it is (table "How sure a place is"). No row says
that something is secure or a problem.

## Passwords, tokens and private keys

A place is a row, a form, a name, a file and a line. The value stays in the
reader: no value, no part, length or hash of one is stored, logged, answered or
part of an error text. Places are stored on the file's node in the attribute
`secret_places`: `{"group": ..., "places": [{"row", "form", "name", "line",
"provenance", "confidence", "assumes"}]}`
with `service` (SO-2), `setting` (SO-7), `condition` (SO-5), `local` (SO-3,
SO-7: an address on `localhost` or a loopback address), `to_replace` (SO-3 to
SO-7: the text asks to be replaced, such as `replace-me` or `changeme`, or starts with the name it is given to) and
`public` (SO-2) where they apply.

### How sure a place is

| `assumes` | Rows | Confidence | From | Assumption |
|---|---|---|---|---|
| `by_name` | SO-3 to SO-7, SO-24, SO-25 | 0.6 | 46 of 60 places that the count shows (code, build and deployment; tests, examples and documentation left out) held a password, token or key, judged by somebody who did not build the rules; the others were stand-ins, examples that a script prints, names and references: the lower bound of the 95% Wilson interval, rounded to one decimal | Graphvein recognises passwords by their name and form, so a place may hold something else. |
| `by_format` | SO-1, SO-2 | 0.6 | 10 of 10 places of both judged samples (8 private keys, 2 tokens): the band of 5 to 29 claims, at most 0.6 | Graphvein recognises private keys and tokens of known services by their format, so a place may hold a text that only looks like one. |

### Names and values

A name is secret when the source view decides so (SEC-1) and its **last word** is
a secret's: `password`, `passphrase`, `secret`, `token`, `key`, `credential`,
`signature`, `salt`, `dsn`, `jwt`, `otp`, `pin`, `private` and the like. Earlier
words do not count: `NEXT_PRIVATE_UPLOAD_REGION`, `token_type`,
`reset_password_per_user` and `JWT_EXP` name something else. Behind the last word
may stand a number or a word that says which of several it is: `TOKEN_2`,
`SECRET_KEY_BASE`, `DB_PASSWORD_DEV`, `password_confirmation`. A name in capitals may also end with the product a key is
for: in `API_KEY_ACME` the words before count, unless the last one says what else
the value is (`API_KEY_ID`, `API_KEY_URL`, `ACCESS_TOKEN_NAME`). References and hashes
are none either: `existingSecret`, `from_secret`, `PASSWORD_SHA256`.

No value is a secret, whatever its name: a count with its seconds (`10:60`), a rate
(`5/minute`), the region of a cloud (`eu-central-1`), a duration, a reference, also as
`$name` or `$$name` inside an address, a connection string without a fixed password,
and an address whose user and password are words in capitals (`USER:PASSWORD`).
In code, neither is a UUID under a name that ends in `Passwords` (the identifier of
a product, `ApplePasswords`), nor the class a highlighter gives a piece of a
program (`token: "delimiter.curly"`).
Nor is a value whose own words say that it stands for one: written words only (a
word has at most two digits), and one of them is `mock`, `fake`, `dummy` or `stub`,
or, for a key or a token outside a deployment file, `test`, `example` or `sample`
(`mock-api-key`, `load-test`). A password `test` stays: programs run with it. In
code, a name built from an earlier word of the name it is given to is none either
(`grant_expert_credential: "expert_admin"`), nor is a text that says there is none
(`no-authentication`), nor a fallback that ends by saying that nothing is set (`no` or
`not` with `set`, `defined`, `configured` or `provided`: `NO-DEFINED`, `token not
configured`). A text in capitals that is or ends with the name it is given to only names
the variable that replaces it; the prefix a bundler wants (`VITE_`, `NEXT_PUBLIC_`) does
not count, and both have several words (`VITE_SENTRY_DSN=SHOP_SENTRY_DSN`). `env(NAME)` in
Supabase's `config.toml` is a reference. What a script prints to the terminal with `echo`
or `printf` gives nothing a value (`echo "Example: export DB_PASSWORD=text"`); it does
where the output goes into a file, to another command or into a variable, and where the
printed text is `NAME=value` and nothing else. A view hides all of these in the code all the same.
`private`, `public`, `hashed` and the like count under a password's name only.

| Row | Form | Claim | Nothing is stated for |
|---|---|---|---|
| SO-1 | a block `BEGIN ... PRIVATE KEY` with its end and a body of at least 60 characters | `private_key`, at its first line | a header alone; a body that is dots, one repeated sign or a sentence; public keys and certificates |
| SO-2 | a text of a form that one service gives its tokens (closed list: AWS, GitHub, GitLab, Slack, Discord, Telegram, Stripe, Google, Anthropic, OpenAI, SendGrid, npm, PyPI, Hugging Face, DigitalOcean) or a signed token (JWT, three parts) | `service_token` with the service; `public` for a JWT whose own claims say `iss: supabase` and `role: anon`, and for a Google key that is the `apiKey` of a Firebase configuration or whose name says Firebase | the example of a service's documentation, repeated or counted signs; keys meant to be public (`pk_live_...`, a Sentry address); a JWT in a test; lock files |
| SO-3 | an address with a password as a whole literal or value: a URL, Go's `user:password@tcp(host)`, a connection string with host and password | `address`, under the name it is given to | an address inside a sentence; a password that is a variable; an `@` behind the first `/`, `?` or `#`, as in `http://localhost:5173/@vite/client`; a host that only shows a form (`host`, `example.com`) |
| SO-4 | code: a secret name is given one whole literal, PHP's `$name` and `define('NAME', ...)`, RSpec's `let(:name) { "text" }` and the `default` of a Terraform `variable` included, without spaces, also through `[]byte("...")`, `"...".to_string()`, `SecretStr("...")` and the like | `fixed_value` | any other call, a literal in pieces, a template, a type, a message key, a field name, a header, a selector, a stored hash, a text that masks (`__REDACTED__`), the name of a stored entry (`app_access_token_v2`), one lower-case word given to a member of an object whose name is no password's and not written like a setting (`secret: "renew"`; in tests it counts), a comment; the password `android` in a Gradle file, which is that of every debug key; a media type (`relay-access+jwt`); a text in capitals with underscores that ends like the name of a secret (`SHOP_CLIENT_SECRET`; `ACME2024SECRET` counts); a text that says the name again with a word or an algorithm in it (`CLOUD_PRIVATE_KEY = "cloud-ed25519-private-key"`), for a key or token; one lower-case word under `authorization` |
| SO-5 | code: as SO-4, and the literal is one branch of a condition | `fixed_value` with `condition` | - |
| SO-6 | Compose, `.env`, Dockerfile, properties, ini, toml, YAML, a script's `NAME=value`: a secret name with a fixed value | `fixed_value` | `${NAME}`, `${NAME:?text}`, `${NAME:-}`; `true`, `read`, `write`, `none`, `inherit`; a number of at most 6 digits, unless the name is a password's and it has 3 or more; a path; a duration; a number under a name that ends in `TOKENS`; a reference (`arn:`, `op://`, `vault:`); YAML that shows or describes a value (`example`, `description`, `permissions`); `encryptedData` of a SealedSecret |
| SO-7 | the text used when a variable is not set: `${NAME:-text}`, Spring's `${name:text}`, `process.env.NAME \|\| 'text'`, `getenv("NAME", "text")`, `getOrDefault`, `setdefault`, Rust's `env::var("NAME").unwrap_or("text")`, a schema's `.default('text')` | `fixed_value` or `address`, with `setting` | an empty default; the name of a further variable, given to a function of the program that reads one (`requireEnv("API_KEY", "ACCESS_KEY")`); `${NAME-text}` outside Compose, env files, Dockerfiles and scripts, where the dash belongs to the name |
| SO-8 | the path, the content and the use of the file | the group its places are counted in: `test`, `example`, `documentation`, `ci`, `deployment`, `code`, the first that fits (table below); `tests.*` and `docs.*` of `graphvein.yaml` and the files of [test-code.md](test-code.md) apply; a place in a Rust module or function under `#[cfg(test)]` has `in_test` and counts in `test` | - |
| SO-20 | the name of a place | the name as written | no name: one over 80 characters or random-looking; a name in a map or section called tokens, users, keys, accounts, sessions or passwords, unless it is a usual field (`password`, `api_key`) or written like a setting (`DB_PASSWORD`); a key written as a literal in a program (JSON and PHP excepted) or a word of prose, unless it is a usual field or several words without a digit or dash; the text before the colon in `user:token` |
| SO-21 | how much of a file is read | `part` with `long_lines` (a program's lines over 5,000 characters are left out) or `too_large` (over 2 MB); private keys and tokens of services are looked for in all of it | a file read in full: nothing |
| SO-24 | a browser test types a literal into a password field: `locator("#password").fill("text")`, `page.fill("#password", "text")`, `type(getByLabel("Password"), "text")`, `fill_in "Password", with: "text"` | `fixed_value` without a name | a field found by a variable; a field whose selector or label does not say password; a key such as `{enter}` |
| SO-25 | a command holds a user and a password in one argument: `curl -u user:text`, `printf "user:text" \| base64` | `fixed_value` without a name | a variable in the password; the option on another line than `curl`; any other command |
| SO-D | everything else, a random-looking text without a secret name included | nothing | - |

### What a view of the file hides

A view of a file shows "*" for every character of a value, column for column
(ADR 0157, `secretplaces.Ranges`). These rows only hide: none makes a place. They read
the file as it is now, after what the source view hides line by line (ADR 0122).

One rule stands over the rows. Where a secret name stands in the place of a name (an
identifier, a key, a column, an option, a label, or a literal that is itself a secret
name), every literal or word of the same statement, pair, row or line that could be its
value is hidden. In doubt it is hidden. What can't be a value is a closed list:

- a reference or a placeholder: `${X}`, `{{ token }}`, `$1`, `%s`, `@name`, `<your-token>`, `<< parameters.token >>`;
- a type or a keyword, in a schema or a query of GraphQL also `String!` and `[Key!]!`, `true`, `false`, `null`, `inherit`, a duration, a date;
- a path, a file name, an address without credentials, the version or place of another
  part (`workspace:*`, `#/components/headers/X`);
- under a name that is no password, a sentence; under any name, one with a break of lines
  and four words in a line;
- the name of another setting, in capitals with an underscore;
- an identifier of the program outside a literal.

| Row | Form | Hidden | Shown |
|---|---|---|---|
| HM-1 | a place of SO-1 to SO-7, SO-24, SO-25, whatever the group of the file, a signed token in a test included | its text; of an address the password; the rest of the line when the text is written in another way there | a text of an example file that only shows where a value goes |
| HM-2 | env files, Dockerfiles, Makefiles, nginx, properties, ini, toml, YAML, scripts: the value of a secret name, also over several lines (a block, quotes, `"""`, a backslash at the end, `<<EOF`), in a list or a map of secrets, in `name: ...` with `value: ...`, behind an alias, below it as `key:` or `value:`, and every member of `data` and `stringData` of a Kubernetes `Secret`; a short token in the path of an address. A YAML file with templates (Helm) is read a second time with each `{{ ... }}` as a reference; a literal inside one is hidden on the line of a secret name, under any key of a `Secret`, behind a secret name in `dict` and as the password of a `printf` address. `<<EOF` opens a text only when a later line is its closing word alone | the value on all its lines | the closed list; the name of a secret |
| HM-3 | programs and JSON: what a secret name is given, in pieces, over several lines, in a branch or a list; `"name": ..., "value": ...`; a secret name as a literal and the literal behind it (`put("password", "...")`, `ENV["X"] \|\|= "..."`); `#define NAME "..."`, `NAME{"..."}`; any sign that gives a value (`=`, `:=`, `\|\|=`, `??=`, `<-`, `=>`, `:`), also behind a type, brackets or accessors (`password[32] = "..."`, `Password { get; set; } = "..."`), and a block or call that only holds the literal (`by lazy { "..." }`, `SecretStr("...")`, `%q(...)`); an argument by position of a login (`new Sequelize`, `login`, `createConnection`); the first argument of a call that takes a token (`requireToken("...")`); the default of an option | the literals; a number under the name of a password | what another call is given, a message, a selector |
| HM-4 | comments, prose, tables of Markdown and CSV, SQL, markup, and texts with a name and a value in them: `# DB_PASSWORD=...`, `**Password:** ...`, `the password is ...`, `--password ...`, `-p...` of MySQL's commands, `curl -u user:...`, `Authorization: Bearer ...`, `INSERT INTO t (password) VALUES (...)`, `<input type="password" value="...">`; a command that sets a variable (`set -x`, `setx`); the password of an address up to its last `@` | the value: one with a digit or a sign, a word at the end of its line, or any word behind `NAME=` | a word inside a sentence |
| HM-5 | the text of HM-1 to HM-4 elsewhere in the file, as a whole word | the text | fewer than six characters, fewer than twelve without a digit or a sign, a word of ordinary letters, usual names (`postgres`), a text that also stands under a name that is no secret, and in a program a word outside literals and comments |
| HM-6 | a file the reader fails on | every line | - |
| HM-7 | what an answer says besides the text | the hash of a file or a node is keyed with a key the program makes at its start; the text search compares the hidden text only, so a right guess and a wrong one cost the same. `graphvein.yaml` and its previews keep the hash of a marked function or a route as its text is shown, and of a hop without its texts, when there is a hidden part | the plain hash of an older entry, until the next edit |

Limits, each with a fixture that shows it: an argument by position of a call that is no
login (`WiFi.begin("net", "...")`, `DBI->connect($dsn, "u", "...")`), what another call is
given (`hash("...")`, `Some("...")`, `hmacShaKeyFor("...")`), a word inside a sentence (`the password is
...` in the middle of prose, "Log in with `admin` / `...`"), three words or more under a name
that is no password, a user and a password in a block or a line without a name (`bob ...` in a
Caddyfile, `admin:...` in a block), a value under an ordinary name (`Cookie`, `GREETING`), and
a password with white space in an address. Files over
2 MB are read line by line only; of a line over 8 KB the part behind the first 8 KB is
read by the rows alone, and over 64 KB that part is hidden whole. A portable index file holds the plain
hashes, because the index compares files with them.

Groups (SO-8) follow the folder and the use of a file, not its ending.
`testscope.GroupOf` holds the one table. Test scope and documentation scope
(`docs/extract/test-scope.md`, `docs/extract/documentation-scope.md`) come first and
stay as they are, because they also decide about routes and calls; the folders below
decide about groups only.

| Group | Files |
|---|---|
| `test` | test scope; folders such as `e2e`, `*-e2e`, `spec`, `suites`, `testing`, `fixtures`, `mocks`, `test_resources`, `test-data`, `test-utils`; test names of other languages; env files whose name says test (`.env.ce_test`); a file with `e2e`, `smoke` or `testing` as a word of its name or of one of its last two folders (`configure-e2e-env.sh`), unless it is documentation or a file of a CI service, or the name speaks of an A/B test or of encryption |
| `example` | a file to copy and fill in (`.env.example`); folders `examples`, `samples`, `demo`, `docker_example`; an env file such as `.env.docker` that a setup copies to `.env` (`cp`, `copy` or `copyFile` in prose, a Makefile, `package.json`, `composer.json` or a script named after setup, install, bootstrap or init) and that no Compose file and no `--env-file` names, unless its name says production, live or staging |
| `documentation` | prose; folders `docs`, `doc`, `code_samples`, `snippets`; the requests and responses in `api/requests` and `api/responses`; a JSON or YAML file that starts as an OpenAPI or Swagger description; a program a tool wrote ("Code generated") to hold such a description. Other generated programs are code |
| `ci` | the files of a CI service; a folder `ci` that is not below `src`, `internal`, `pkg`, `app`, `lib` or `cmd`; a file a workflow names by its whole path and no other file names. Compose files and files a tool finds by name (`.env`, `Dockerfile`, `values.yaml`) are not taken from their group by a workflow |
| `deployment` | YAML, Terraform, env files, Dockerfiles, properties, ini and toml |
| `code` | everything else |

What a comment says about a file ("test keys only") is not read.

A text such as `replace-me` in a Compose file is a value: the service runs with
it until someone replaces it. It is marked `to_replace`. In an example file it only shows where a value
goes and gives nothing; in code, `your-key-here` gives nothing and `changethis`
does.

Prose (`.md`, `.rst`, `.txt`) is read for SO-1 and SO-2 only. Files of
translations and files a tool writes (lock files, bundles, snapshots) are not
read for SO-3 to SO-7. Lock files, bundles and source maps are read for SO-1
only. A Kubernetes `Secret`'s base64 `data` is read like any other mapping: the
name is what counts.

## Published ports

| Row | Form | Claim | Otherwise |
|---|---|---|---|
| SO-12 | an entry of a Compose service's `ports` | published port, target, protocol, service, image, file and the entry's line | an entry without a port: none |
| SO-13 | the address of the entry: before the ports, or `host_ip` | `every_address` without one, or with `0.0.0.0` or `[::]`; `this_machine` for a loopback address; `named_address` for another | `not_known`: a variable without a default stands where the address is, or could hold one (`${PORT}:80`); in `${PORT}:${PORT}` it can hold a port only, so the address is `every_address` and the port not known; a variable's default is used and the variable named |
| SO-14 | SO-13 `every_address`, and the image is a database of the closed list (`deploy.Database`) | an entry of the first list | any other image: a port like the others |
| SO-19 | `network_mode: host`, also as the default of a variable | `machine_network`: the container uses the machine's network, and Docker drops its `ports` | - |
| SO-22 | `network_mode` `none`, `service:...` or `container:...` | no published port | a variable without a default: the entries are `not_known` |
| SO-23 | a file that `include` or a service's `extends.file` names by a local path | read as a Compose file, whatever its name, and what it names in turn | another address, a variable or a path the index does not hold: the diagnostic `deploy_compose_named_unread` on the file that names it |

SO-13 is `not_known` for an entry without an address when a network of the file
sets `com.docker.network.bridge.host_binding_ipv4`; which service is on that
network is not followed. A published port `0` is one Docker chooses.

Files are never merged: an entry of `compose.override.yml` names that file. When
a service there has neither an image nor a build, SO-14 takes the image of the
service of that name in the file Compose reads first in the folder, and the row
names that file (`image_file`).

## Outside systems

A row is one public host with every place that calls it. The host and the scheme
come from the stored calls (`client_call`, `external_system`, `clients_not_read`,
`base_class_addresses`); nothing is looked up. A public host is the one of
[outbound-http.md](outbound-http.md) (`outbound.PublicHost`): loopback, private,
reserved and placeholder hosts, single names and the services of the repository
are none. A user name, a password, a query and a fragment of an address are never
shown.

| Row | Form | Claim | Nothing is stated for |
|---|---|---|---|
| SO-9 | a call whose address has a public host: written out (SI-E1), the value of a variable (SI-E2, SI-D4), or stated in `graphvein.yaml` (SI-D); a request of rows UC-C1 to UC-C5 that writes its address out | an outside system, with the call's place | an address that is linked to a route of the repository; any other host. A call written out is a fact, one through a variable keeps its confidence and assumption |
| SO-10 | the scheme of SO-9's address: written out, or that of the variable's value | `encrypted` for `https` and `wss`, `not_encrypted` for `http` and `ws`; `mixed` for a host that is called both ways | `not_known`: no scheme is stored, as for an address that `graphvein.yaml` only names |
| SO-11 | a call whose host is not known: status `dynamic`, or `unplaced` or `unmatched` with a base that is not read; a request helper whose call sites are not all followed (UC-H1, UC-H2, UC-H4) or that no read call goes through; a class of SO-26 that hands on a value which is not written out | a call whose address could not be read: a setting, or put together in a way that is not followed | a helper whose call sites are followed; a call to a path of its own server; the calls of SO-28; a call that is linked to a route or may be to several; a base that is a setting for a path (`basePath`); a host that is known and not public |
| SO-26 | TypeScript and JavaScript: a class calls `super(...)` once with an address written out, the parameter at that place is the `baseURL` of the `axios.create` that the constructor of its base class puts into a field, and one of the two classes sends a request through that field | an outside system, at the line of the address, with the edge `calls_external` from the class; inferred, assumption `base_class`. A request of the class that gives a `baseURL` of its own, written out, goes to that host instead, with its method and path: `this.F.get(path, { baseURL })`, or `this.M(path, { baseURL })` with a method of the base class that hands that parameter on as the options of its requests | everything of SO-27; classes in tests; a request whose path does not start with a written `/`, or whose options hold a spread |
| SO-27 | a class calls `super(...)` with a public address written out, and SO-26 does not hold: the base class is not in the repository, changes the parameter, writes the field or `baseURL` again with something else, takes the address in an object, or is not seen to send a request | nothing is claimed; the address is counted in what was not read (`base_class`) | another host, an address inside a longer text |
| SO-28 | a call whose address is not read, but that can't leave the program's own server or machine: a relative address without a base (`img/a.png`); a base address (`own_server`), or an address given to `fetch` or to axios without a base, whose every value is empty or starts with one `/`, a parameter included that its function first gives the slash (`if (!url.startsWith("/")) url = "/" + url`), and the page's own origin as a base; `http://localhost:${PORT}/x` and the other loopback hosts, whatever the port (`authority_host`); `http://${process.env.HOST \|\| "localhost"}:${process.env.PORT \|\| 3000}/x` when a `listen(port, host)` of the same package takes the two variables, also when a function of the program returns that `host:port` | nothing: the call is in no list and in no number of this kind. Its status stays as it was, and nothing is linked by this row | a relative address whose first part is not written out or holds a colon (`"http" + s + "://" + host`); a base that a page gets from its server in a template (`pageData.baseURL`); an address in options or state (`selected.url`); a wrapper's address that its callers give; a base set while the program runs (`config.set("url", ...)`); a host behind `localhost` without its colon: they stay in SO-11 |

`base_class` (confidence 0.3, no place judged yet): Graphvein
assumes that the base class sends the requests of the class to the address in its
`super(...)` call.

The field may be written again with a call that takes the field as its first argument
(`this.axios = rateLimit(this.axios, ...)`): the assumption covers what that returns.

The path of a call keeps the text before a value that is not read (`/bot{token}/sendMessage`,
TypeScript, JavaScript, Python, Go and Rust). Its method is the one the code states:
where the reader of requests does not prove that a request with `method: 'POST'` is
sent, the call has no method for the links, and this view shows the one written
(`method_expression`, `method_written` for options held by a name).

Never read, and named in the kind's `about`: commands such as `curl` in scripts,
WebSocket connections, requests of Node.js's own `http` and `https` modules, and
calls that a library makes by itself.

Python's `super().__init__("https://...")`, a field a base class reads
(`baseURL = "https://..."`) and other clients than axios are not read and not
counted.

## Routes without a caller

| Row | Form | Claim | Otherwise |
|---|---|---|---|
| SO-15 | a route with the verdict UC-V5 of [uncalled-routes.md](uncalled-routes.md), in production scope | no caller found. Its path is shown as on the API page, with `…` for a prefix that is not known, also for a router whose mount is not read; its method stands apart from it | every other verdict: `not_known`, with the sentence of its row. A route with a caller, in a project also one in another member, is in neither number |

## The answer (`GET /api/v0/security`)

| Row | Rule |
|---|---|
| SV-1 | `known` is false, with the reason, for a repository without an index, an external indexer or an index before extractors-72 |
| SV-2 | a kind's `count` holds code, deployment files and CI; tests, examples and documentation are in `groups` only, and rows of tests are listed with `tests=true`. A group's number is what was found there; 0 does not say that tests hold none. Every number is that of the rows listed for it: texts to replace (`to_replace`) and keys that are public by design (`public_by_design`) are in it. How many of them there are stands beside it, and they are listed last, in this order |
| SV-3 | a count of zero says where nothing was seen, always without tests, examples and documentation ("none seen outside tests, examples and documentation in 234 files", "no Compose file seen in 234 files"). Only files read to the end are in that number. `read.left_out` gives the others by cause, each with a sentence, a count and the files: `not_read`, `not_in_index` (SO-23), `too_large`, `long_lines` (SO-21), `tokens_only` and `keys_only` (files no row but SO-1 and SO-2, or SO-1, is looked for in). Files that could not be read are also named beside a count above zero |
| SV-4 | a row's key is row, file and name (for a port: service and ports), without a line; a second one of the same key gets `@2` |
| SV-5 | `first`, at most six entries, one per cause: 1 private keys and tokens of the services of SO-2 outside tests; no other entry names a place in tests, examples or documentation, and there a signed token (JWT) is none: it is mostly a sample, and it expires, 3 passwords in code as one entry, 4 deployment files with passwords (two files at most, one that only holds addresses on `localhost` last, one that only holds texts to replace behind every other entry), 5 databases opened on every address, 7 what decides whether routes ask for a login, one entry per thing that decides, most routes first. A title names the method only where every route of the entry has the same one, and a route for every method has none. Step 2 is the routes without a login check seen: those that write to a table, then those with a method other than GET, HEAD or OPTIONS whose writes were not read. Routes opened on purpose are in neither; those called only behind a check are named last, with their number. A route of step 7 counts for its first reason only, and one that hands on to procedures for none. A place of a password "may hold" one (SV-9). An entry's `id` names its cause, without a line or a count. `first_more` is the number of causes left out. 6 the outside systems of SO-10 that some code or deployment file calls without encryption, as one entry. The step is an order and no rating |
| SV-6 | an explanation that rows share stands once in its kind's `notes`, with an id, the text and the number of listed rows it covers; rows and entries of `first` name the id. Every text is in `securityNotes`. What holds for every row is `about` |
| SV-7 | `POST /api/v0/export` with `workbook: security` gives the rows as tables ([export](export.md)). An index without these facts is refused (409), so that no empty table reads as "none seen" |
| SV-8 | a `graphvein.yaml` that does not load stops nothing: its folders of tests and documentation are not applied, and `config_error` gives the error without what it quotes of the file |
| SV-9 | every row of `passwords` and every entry of `first` about one has `provenance: inferred`, its `confidence` and the id of its `assumption`. The kind's `assumptions` state each once with its text, the confidence, the judged claims it comes from (`right` of `judged`) and the number of listed rows it covers. An exported file states each once, with an id the rows name. Rows of `ports` are facts and have none of these |
| SV-10 | the first kind is `login_checks`: `login` has the counts of `GET /api/v0/access` (rows LC-*), with the user's marks of `graphvein.yaml` applied. `writes`, `open_on_purpose` and `only_behind_checks` are parts of `none_seen`; `writes_complete` is false when the code of some route without a check was not read to its end, so that more may write. The kind has no `rows` and no `groups`: `GET /api/v0/access` lists the routes, and the keys of its entries in `first` are their identities. Without a route outside tests the text says so with the number of files read |
| SV-11 | the kind `outside_systems`: `count` is the number of hosts called from code, deployment files and CI, `not_known` the number of calls of SO-11 there. A host has one row for them and one for each other group that calls it. `rows` are the hosts, those not encrypted first; `calls_not_known` the calls. The line says how many are not encrypted or "none seen unencrypted", and beside it what is not known and not read. `read.left_out` names the client code that is not read (`clients_not_read`: UC-C2 and UC-C6 to UC-C17 and requests of UC-C1 to UC-C5 without a host, but not a request to a path of its own server) and the addresses of SO-27 (`base_class`), and the SDKs of outside systems whose requests are not read (`sdks`, the line of row FN-S11 of frameworks-not-read.md: "Found, not read: Stripe (6 files). Its requests are not listed.") |
| SV-12 | a host's `routes` are the production routes whose handler, or a step before it, leads to one of its calls through stored `calls` edges. No route found says nothing: calls are not all followed. `routes_known` is false when the host is called by a class of SO-26 or a client that is not read, or when some route's handler is written in place (`inline_handlers` in `read.left_out`) or is no function that was found in the repository, such as `pprof.Index` (`handlers_not_found`): its calls are not stored |
| SV-13 | the kind `uncalled_routes`: `count` is the number of routes of SO-15, `not_known` that of every other verdict; `rows` hold both. The sentence of each verdict is a note |
