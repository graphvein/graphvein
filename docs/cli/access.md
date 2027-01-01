# graphvein access

Writes the login check of every stored route.

```
graphvein access [path] [--format csv|json] [--state STATE] [--without-open] [--only-behind-checks] [--out file] [--repository ID]
graphvein access --project DIR --repository MEMBER [the same flags]
```

| Flag | Meaning |
|---|---|
| `--format` | `csv` (default) or `json` |
| `--state` | only routes of this state: `seen`, `declared`, `none-seen` or `not-known`; may be repeated |
| `--without-open` | leaves out the routes opened on purpose |
| `--only-behind-checks` | only routes without a login check that nothing but routes with one were found to call |
| `--project` | the folder of a `graphvein-project.yaml`: login checks and callers are followed to the project's other members |
| `--out` | writes to a file instead of standard output |
| `--repository` | the repository's name in the store |

It reads the store and `graphvein.yaml` only. Entries of `access` that match
nothing are printed to standard error.

Example: the routes without a login check.

```
graphvein access . --state none-seen --without-open --out open-routes.csv
```

Columns: `method`, `path`, `login_check`, `check_name`, `check_place`,
`check_line`, `answers`, `further_checks`, `opened_at`, `tables_written`,
`tables_written_by_check`, `tables_read_complete`, `reasons`, `handler`, `file`,
`line`, `index_run`, `extractor`, `assumptions`, `reason_ids`, `asks` (what the
route's checks ask other services), `in_front` (who calls the route, and what an
nginx asks before it), `published_port`, `kind` (`route`, `server_action` or
`rpc_procedure`), `tables_unread` (why it is not known which tables the code
writes to, for example because the project uses GORM; `tables_read_complete` is `false`
then) and `check_stands_for`.

A route can have several checks. `check_name`, `check_place`, `check_line` and
`check_stands_for` then have one value per check, in the order they run.
`check_stands_for` says for which routes a check stands: `all routes`, `all routes
under /api/v1/request`, `only this route`, `in the handler` or `not known`.
`further_checks` says what a check asks beyond a login, such as `also asks for
Permission.MANAGE_REQUESTS (server/routes/request.ts:754)`. An assumption is
written out with its number of routes in the first row that rests on it (what a login
check rests on, and what the known part of a path that starts with `…` rests on); the
rows after it give its id. Routes with the same id in `reason_ids` are not known
for the same reason. Several values are joined with `; `. In CSV a
value that starts with `=`, `+`, `-` or `@` gets a leading `'`, so that a
spreadsheet doesn't run it.

The states are explained in [login checks](../extract/login-checks.md).
