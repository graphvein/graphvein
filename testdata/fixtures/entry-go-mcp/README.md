# entry-go-mcp

T104 (ADR 0103), rows EMG-* of `docs/contract/claims/entry-go.md`: tools
registered on `github.com/modelcontextprotocol/go-sdk` (v1.9.0, `gosdk/`)
and `github.com/mark3labs/mcp-go` (v1.7.0, `m3/`) servers. The golden is
`entry-go-mcp.golden.json` (`internal/index/entrygo/entry_go_test.go`,
`TestEntryGoFixtures`).

`NewServer` in each package builds the server a scratch oracle driver lists
and calls (`TestGoMCPOracle`, `GRAPHVEIN_GO_MCP_ORACLE`); every handler
answers with its own qualified name, and the task handler `job` reports on
`m3.Ran`. `NewBroken` panics at startup in both SDKs (EMG-P2). The test
file registers a tool with `scope: test`.

Revision 1 cases: `gosdk/panics.go` (a nil and a typeless input schema, a
string input of the generic `AddTool`, a nil `Implementation`: each server
panics, R8), `gosdk/apps.go` (one tool name on two servers held in struct
fields, R9), `m3/options.go` (`NewOptions`: option order, `WithToolTitle`,
`WithoutDefaultAnnotations`, an option in a variable and an own option,
R10, R13; `NewCondClash`: a task-tool clash in a branch that does not
run, R11; `NewDeferred`: a deferred earlier registration, R14) and
`oldsdk/` (own module requiring go-sdk v0.2.0, where a missing schema only
logs, R12; the driver does not build it).

Revision 2 cases: `gosdk.NewLooped` (a registration whose name is not read
may replace `loop_peer`), `gosdk.NewWrapped` (a handler from a call: the
generic schema check is not proven), `m3.NewCustom` (options the rows do
not read may add an `x-mcp-header` annotation), `m3.NewSpread` (an unread
`AddTools` spread), `m3.NewIndexed` (the server put in a slice). They live
in their own server functions, because each makes every handler of its
server unproven. The Revision 2 probes are in `entry-go-closed`.
