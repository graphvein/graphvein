# Supabase functions, edge functions and storage buckets

Synthetic fixture of the rows of `docs/extract/supabase.md` (ADR 0130). It is
indexed whole; `TestSupabaseCallsFixture` checks the golden and
`TestSupabaseCallTags` that every row and form is reached.

- `supabase/`: a project with migrations, edge functions and `config.toml`.
  The migrations also run on PostgreSQL 17 (`TestSupabaseRPCOracle`), so
  they must stay valid.
- `src/`: calls of the root package; one call per line of a contract row.
- `apps/gaps/`: a package whose project runs code the pass cannot read, so
  its lists of functions and buckets are incomplete.
- `apps/web/`: a package without a project of its own; the one above answers.
- `several/`: a package with two projects, so its calls have no single one.
- `../supabase-calls-none/`: a repository without a Supabase project.
- `../supabase-calls-edge/`: a Supabase project without an npm package.

`supabase/functions/no-index` holds no `index.ts`: the Supabase CLI does not
deploy it.
