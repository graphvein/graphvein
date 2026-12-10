# Entry points sharing code

One Go program whose HTTP route (`GET /docs/search`, net/http), and the
synthetic CLI commands and MCP tool that `entrytest.SharedFixtureRecords`
adds over its functions, all reach the service function `search`:

- route `/docs/search` → `handleSearch` → `search` → `load`
- command `docs search` (fact) → `runSearch` → `search`
- tool `search_docs` (fact) → `toolSearch` → `search`
- command `docs find` (inferred, EA-3) → `runFind` → `search`

Tests: the architecture chain from a command and a tool (rows CH14,
`internal/server`), "shares code with" on the endpoint view (rows EF-34,
EF-35) and the change impact of `search` reaching every entry point in one
list ordered by kind (`internal/changes`, `TestEntryReachedGolden`).
