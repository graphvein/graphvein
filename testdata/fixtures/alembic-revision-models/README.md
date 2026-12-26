# Models inside an Alembic revision (row SA-R1)

`app/models.py` holds today's schema: `users` and `orders`.
`migrations/versions/a1.py` defines its own base, a class for `users` and a
Core table, as a revision that moves data does: none of them is a table of
the schema, one notice names them. `migrations/versions/helpers.py` assigns
no `revision`, so it is no revision file: its model is read as any other.

`packaged/alembic.ini` names the script directory as `package:path`,
`settings/pyproject.toml` names it (and a second revision directory) under
`[tool.alembic]`, and `split/alembic.ini` names a revision directory outside
the script directory with `version_locations`: the models of their revisions
are left out too. No settings file names `split/other`: its model is read.
