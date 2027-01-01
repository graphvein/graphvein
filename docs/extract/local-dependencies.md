# Dependencies from a folder of the repository

A manifest can take a dependency from a folder: `path = "vendor/es"` in
`Cargo.toml`, `file:vendor/thing` in `package.json`, `replace x => ./x` in
`go.mod`. Where Graphvein reads the folder and the linker follows the import,
the import leads to its file. Otherwise the linker names the package
(`external:.#cargo:es`), which reads as a package from outside. It is none, so
the link pass (`internal/extract/localdeps`) removes that edge, and the
`external` node when no other file leads to it. The importing file gets the
info diagnostic `local_dependency_not_followed`, which "Couldn't read" counts
among the files with unresolved imports. No edge is added.

The pass runs after every other one: a reader that asks which library a file
imports (Axum, sea-orm) still sees the name, which a local copy keeps.

`localdeps.Rows` is this table (`TestContract`); fixture
`testdata/fixtures/local-dependencies`.

| Row | Form | Holds for |
|---|---|---|
| LD-1 | `Cargo.toml`: `path` of an entry in a dependency table (also under `[target.*]`), or of the `[workspace.dependencies]` entry that it inherits with `workspace = true`; the key and its `package` | the files whose nearest `Cargo.toml` it is |
| LD-2 | `Cargo.toml`: `path` of an entry of `[patch.*]` or `[replace]` | every file below |
| LD-3 | `package.json`: a value `file:`, `link:` or `portal:` with a folder, a relative path, or `workspace:`, in `dependencies`, `devDependencies`, `optionalDependencies` and `peerDependencies`; the same in `overrides`, `resolutions` and `pnpm.overrides` for a key that is a plain name | the files for which this is the nearest `package.json` that declares the name; an override: every file below |
| LD-4 | `replace <module> => ./<folder>` in `go.mod` or `go.work`, for the required version when it names one; the longest module path that is required has an import | the files whose nearest `go.mod` it is; `go.work`: every file below |
| LD-5 | the modules that a `go.work` uses, by the name in their `go.mod` | every file below |
| LD-6 | `pyproject.toml`: `path` or `workspace = true` in `[tool.uv.sources]`, `path` in a Poetry dependency; `requirements*.txt`: a folder (`-e ./libs/x`, known by its last part) and `x @ file:libs/x` | every file below |
| LD-U | everything else: a manifest that can't be parsed, an absolute path or one that leaves the repository, an archive (`.tgz`, `.whl`) | nothing: the edge stays |

Names compare as the import writes them: `-` as `_` for Cargo, `-` and `.` as
`_` in lower case for Python, a Go import by its module path.

Known gaps: a Python package whose folder or requirement has another name than
the module it installs, npm workspaces in a folder that is not read and that a
dependency names by a version, `[patch]` in `.cargo/config.toml`, `Pipfile`, and
the `path` of Maven and Gradle builds still give a package from outside.
