# ADR 0154: A table of permissions that the user names

**Status:** Accepted (delegated review, 2027-01-01)

## Context

Some servers check the login in one place for every call: a constant object maps
each procedure to the permission its caller needs, and one middleware looks the
call up. T3 Code has 222 entries of this kind. A reader that looks for a check on
the way to each handler finds none it can prove, so every procedure is "not
known", although the answer stands in one file.

## Options

1. Read the middleware, and prove that it refuses a call without the permission.
   Every project writes it in its own way, and a wrong proof says "protected"
   about an open procedure.
2. Guess the table by its name or form. A table of labels, limits or page titles
   has the same form.
3. The index records which objects have procedures or routes as keys. The user
   says which one holds the permissions (chosen).

## Decision

- The index stores, on the `file` node, the constant objects of production code
  with at least three entries whose key is a procedure (its path) or a route
  (`GET /api/users`): attribute `entry_point_tables`, with the text of each value
  and its place. Keys may be texts, constants, or come from an object that is
  spread. It is no claim about permissions.
- `graphvein.yaml` names the table under `access.tables`: `table`, `file` and,
  optional, `open`, the values that need no login, as the table writes them.
- A procedure or route with an entry gets the state "declared by you", with the
  table as the name, the place of the entry and, in the API, what it needs
  (`needs`). A check found in the code wins.
- Only a value that certainly names something counts: a text that is not empty, a
  constant or a member (one that `open` lists doesn't), a list with such an
  element, a call. Any other value, however it is written, changes nothing, and
  neither does a procedure that the table does not have. The list says what
  counts, not what doesn't: a form nobody thought of then claims nothing.
- An entry before a part of the object that is not read, such as a spread of a
  call, may be replaced by that part and changes nothing.
- What is not used is said: a file or table the index doesn't have, entries that
  name no listed procedure or route, entries before an unread part. The parameters
  of a route may be written `:id` or `{id}`.
- The declaration applies when a request reads the routes, like the other
  `access` declarations. It needs no new index run once the index holds the table.

## Consequences

- One entry of three lines answers for all procedures of a project, in any
  framework whose procedures or routes Graphvein lists.
- Graphvein does not check that the server uses the table. The state says that
  the user declared it.

## Known gaps

- A `Map`, a `switch`, a function that returns the permission, and a table that
  code changes are not read.
- A table is offered nowhere in the app: the user has to know its name.
