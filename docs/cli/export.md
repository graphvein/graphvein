# graphvein export

Saves a table for people who have neither Graphvein nor the repository, as an
Excel workbook, CSV or JSON.

```
graphvein export <workbook> [path] [--format xlsx|csv|json] [--sheet KEY] [--tests] [--docs] [--out file|-] [--repository ID]
graphvein export <workbook> --project DIR --repository MEMBER [the same flags]
```

| Workbook | Sheets (their keys) |
|---|---|
| `security` | login checks (`login_checks`), places of passwords and tokens (`passwords`), calls to outside systems (`outside_systems`), published ports (`ports`), routes without a caller (`uncalled_routes`) |
| `routes` | routes with their login check (`routes`), the calls that reach them (`callers`) |
| `tables` | database tables (`tables`), their columns (`columns`), the functions that read and write them (`used_by`) |
| `decisions` | decision records (`records`), the files, routes and services they name (`names`) |
| `links` | the links between the parts of the project and to its databases, with the role of each part (`links`) |

The first sheet of every workbook is "About" (`about`). It names the project, the
commit and the time of the index, explains the words the rows use, states each
assumption once with the number of rows that rest on it, and says what was not
read. A missing entry proves nothing: "none seen" doesn't say that a route is open.

| Flag | Meaning |
|---|---|
| `--format` | `xlsx` (default), `csv` (a zip with one file per sheet; an `--out` that ends in `.csv` is saved as `.zip`) or `json` |
| `--sheet` | with `--format csv`: this sheet alone, as one CSV file |
| `--tests` | adds what stands in tests |
| `--docs` | adds the calls in documentation examples |
| `--out` | the file to write, replaced if it is there; `-` is standard output |
| `--project` | the folder of a `graphvein-project.yaml`: one member, with its links to the others |
| `--repository` | the repository's name in the store |

Without `--out` the file is saved in the current folder under the name the web UI
gives it, such as `shop-security.xlsx`. A file with that name is not replaced.

```
graphvein export security .
graphvein export routes . --format json --out routes.json
graphvein export tables . --format csv --sheet used_by --out -
```

A file never holds the value of a password or token, a folder of your computer or a
link that opens your editor. The security workbook lists where passwords stand, and
the command says how many. Paths are relative to the repository.

A CSV file starts with a UTF-8 byte order mark, so that Excel on Windows shows every
letter; `--out -` writes none.
In CSV a text that starts with `=`, `+`, `-`, `@`, a tab or a line end gets a
leading `'`, so that a spreadsheet doesn't run it.

The command reads the index and `graphvein.yaml` only. [`graphvein access`](access.md)
writes the login checks with fixed columns for scripts, for example to compare two
runs.
