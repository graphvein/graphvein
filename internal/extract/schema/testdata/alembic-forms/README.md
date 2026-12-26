# Alembic forms fixture (T101 unit ALB)

Forms of docs/extract/schema-alembic.md that the oracle cannot run or that
make records unknown: `op.bulk_insert` (AL-O9), a `for` loop (AL-C1), an
index created by literal SQL (AL-O8), a plug-in operation (AL-U1),
`create_table_comment` (AL-D), an env.py `version_table` (AL-K3); `fail/` is a second set whose revision drops a
table no revision created (AL-P1). Never run: it imports a module that does not
exist.

`r3/` (T101 unit ALD, Revision 3) holds one set per form that makes its
set or table partial: `codeddl/` (a function whose body runs DDL, then a
data statement), `trigger/` (a trigger on a function the set does not
define, then `bulk_insert`), `owned/` (a sequence `OWNED BY` a column),
`rundefault/` (a column default that runs such a function), `helperdefault/`
and `helpertwo/` (helpers AL-C6 does not follow), and `tables/` (a loop
with `break`, a loop over a list constant, a unique-constraint name guard
on a table whose constraint name the dialect generates, and a primary key
written `nullable=True`, whose nullability the shared Column reader leaves
unknown).

`r4/` (T101 unit ALE, Revision 4): `scoped/` (a session setting without
effect, an f-string with a format specification and an f-string module
constant as index names, a `try` handler calling the module's imported
logger from `formslog.py`, an Enum's `create`, `ALTER TABLE` adding a
foreign key `ON DELETE CASCADE`, a tuple assignment, and `alter_column` on
a computed table name); `setrole/`, `resetall/` and `setconfig/` (session
statements that change where later names land); `renameto/` and
`dropcascade/` (literal SQL that moves a table or reaches other tables);
`appcall/` (a condition calling the application's own code in
`formsapp/`, AL-A3).
