# Supabase clients that are handed on

Synthetic fixture of rows SB-K4 to SB-K8 of `docs/extract/supabase.md`. It is
indexed whole; `TestSupabaseClientsFixture` checks the golden, and
`TestSupabaseClientNames` that a function or method whose name starts with `yes`
has a link for each of its calls and one whose name starts with `no` has none.

- `src/`: the application, one file per row, with the callers beside.
- `packages/published/`: a package others can install, so SB-V10 applies.
- `apps/other/`: an application with a Supabase project of its own.
