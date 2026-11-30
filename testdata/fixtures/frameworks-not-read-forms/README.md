# frameworks-not-read-forms fixture

T096 (`docs/extract/frameworks-not-read.md`, rows FN-M2, FN-M3 and FN-M5
widened). Manifests only; a separate fixture so the server and MCP views of
`frameworks-not-read` stay as they are.

- `py/requirements.txt` (FN-M3): pip's line joining (`falcon` continued by
  a `--hash` line; `--index-url ... \` joined with `tornado`, an option
  line; `qua\` joined with `rt`; `litestar # ... \` swallowing `peewee`
  into its comment; an indented comment line that ends in `\` and joins
  nothing, so `tortoise-orm` is read), a `bottle @ url` line, and a bare
  URL with `#egg=pyramid` (not read).
- `uv/pyproject.toml` (FN-M2): `grpcio` and `MongoEngine` in the
  `[tool.uv]` `dev-dependencies` list.
- `rs-alias/Cargo.toml` (FN-M5, edition 2021): `poem` in
  `[dev_dependencies]`, `warp` in a target's `dev_dependencies`, `salvo`
  in `[build_dependencies]` ignored next to `[build-dependencies]`
  (`sea-orm`).
- `rs-2024/Cargo.toml` (FN-M5): `rocket` only in `[dev_dependencies]`
  under edition 2024, which Cargo refuses: no record.

`scripts/oracle/notread_manifests.sh` compares the requirements files and
Cargo manifests of this fixture and of `frameworks-not-read` with pip
26.1.2 and Cargo 1.97.0. No file uses an inert name: none of these names
is ignored.
