# sql-files-not-read fixture

Rows FN-Q1 to FN-Q4 and FN-QU of `docs/extract/frameworks-not-read.md`, and the
written path of `sqlx::migrate!` (`docs/extract/schema.md`):

- `api`: sqlx; `db/changes` is named by `migrate!` and read, `ops/steps` by
  `Migrator::new` and found, not read.
- `goose`: files with goose's comment, without a manifest that declares it.
- `migrate`: golang-migrate, declared, with its file names.
- `flyway`: Flyway, declared, with its file names.
- `pg`: node-pg-migrate, declared.
- `plain`: a folder of migrations of no known tool, a script that creates a
  table, a query, and a folder of seeds.

No ignore files or renamed ignored paths are needed.
