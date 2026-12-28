# Supabase projects with limits

Synthetic fixture of the forms of `docs/extract/supabase.md` where a link must
stay open, each beside a form that keeps its link. It is indexed whole;
`TestSupabaseCallsLimits` checks the golden.

- `apps/dropped/`: code of a migration drops functions and a bucket with
  `EXECUTE`, so what stood before it is uncertain.
- `apps/policies/`: code that is not read either, but whose words and `EXECUTE`
  constants change no function and no bucket: the links stay.
- `apps/rollback/`: a migration that ends in `ROLLBACK`.
- `apps/config/`: a `config.toml` with a syntax error.
- `apps/names/`: a migrations directory with a file whose name is no
  migration's, and no `config.toml`.
- `apps/elsewhere/`: a package without a project; `examples/todo/` has one.
