# local-dependencies fixture

Rows LD-1 to LD-6 of `docs/extract/local-dependencies.md`: dependencies that a
manifest takes from a folder of the repository, in Rust, TypeScript, Go and
Python. Those in `vendor` and `vendored` are not read, `libs` and `crates` are.
No import of one leads to a package from outside; `serde`, `react`,
`example.com/z` and `requests` are from outside.

`_vendor` and `_vendored` get their real names in the test's copy.
