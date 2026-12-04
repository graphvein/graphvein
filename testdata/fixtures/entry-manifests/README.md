# entry-manifests

T104 EF (ADR 0103): the plumbing fixture of CLI commands and MCP tools.

No language pass reads CLI or MCP syntax yet, so the server, MCP server and
change-impact tests index this directory as it is and then add synthetic
`cli_command` and `mcp_tool` records made through the
`internal/extract/entry` builders (`internal/server/entry_points_test.go`,
`internal/mcp` and `internal/changes` tests). The handler functions named
here are real nodes of the index.

The manifests also carry one entry target of each form of row EF-12
(`docs/contract/claims/entry-points.md`): an npm `bin` path, a Cargo
`[[bin]] path` and a `[project.scripts]` reference.

| directory | manifest | used for |
|---|---|---|
| `go` | `go.mod` | cobra-like commands `CLI`, `CLI serve`, `CLI serve api` (component kind `cli`) |
| `py` | `pyproject.toml` | MCP tools `search`, `delete` (component kind `mcp_server`) |
| `js` | `package.json` | npm `bin` target |
| `rs` | `Cargo.toml` | `[[bin]] path` target |
