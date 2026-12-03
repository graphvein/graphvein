# Entry points: CLI commands and MCP tools (shared rows)

T104 (ADR 0103 and its Revisions 1 to 3); extractors-66; contract v1
unchanged: `cli_command` and `mcp_tool` are extensible node kinds and
`exposes_cli_command`, `has_subcommand` and `exposes_tool` extensible edge
kinds ([v1.md](../v1.md)), identities in
[docs/lang/identity.md](../../lang/identity.md) ("CLI commands and MCP
tools").

The language families are not part of the release (ADR 0103 Revision
3): no pass claims a command or tool yet; the foundation below stays. The
libraries the families were designed to read are listed as frameworks
found, not read (rows FN-F70..FN-F88 of
[frameworks-not-read.md](../../extract/frameworks-not-read.md)) until a
family merges, which then removes its rows.

This file holds the rows every family shares: the record shapes the
builders of `internal/extract/entry` make, the manifest targets, the API
transports, the server and web rows. Each language family, when it
merges, keeps its own claim table (`entry-typescript.md`,
`entry-python.md`, `entry-go.md`,
`entry-rust.md`, `entry-declared.md`, row prefixes `ECM-`, `EYA-`, `EMT-`,
`ECK-`, `ETY-`, `EMC-`, `EMF-`, `ECB-`, `EMG-`, `ECL-`, `EMR-`, `EDD-`),
and claims only through the builders. Rows elsewhere that belong to this
change: component kinds CK8 and CK9
([architecture-graph.md](architecture-graph.md)), change rows C19..C22 and
impact relations I17..I20 ([change-impact.md](change-impact.md)), MCP
server rows MC-34..MC-37 ([mcp-server.md](mcp-server.md)) and the
frameworks found, not read rows FN-F46..FN-F88 with the areas `cli` and
`mcp` ([frameworks-not-read.md](../../extract/frameworks-not-read.md)).
Row ids EF-100..EF-149 are reserved for the API page's CLI and MCP tabs.

Callers are not modelled: shells, scripts and MCP clients invoke these
entry points from outside the repository, so no call node or call edge is
ever made for them, and no view reports one as "never called" or "no
caller".

Tests: `TestEntryTables` keeps the code tables (`entry.Tables`) and every
family's document section 1:1 and checks that no row id is in two tables;
`TestBuilder` reaches every index row; `TestEntryTargetRows` (packages),
`TestEntryServerRows` (server) and the web tests cited in the web rows keep
the other sections 1:1. The plumbing fixture
`testdata/fixtures/entry-manifests` adds synthetic records through the
builders to a real index (`entrytest.WithFixtureRecords`), so the server,
MCP and change-impact rows are tested end to end before any family pass
claims anything.

## Claim contract

### Index rows

The builders of `internal/extract/entry` (`builder.go`); `Foundation` in
`contract.go`.

| id | form | claim | refusal / unknown |
|---|---|---|---|
| EF-1 | `Builder.Command`: one proven command of a command-line program at one command path (a command object registered under two parents is two calls) | a level-4 `cli_command` node: identity `cli_command:<file>#<owner>.CLI <path>` (`<owner>` the enclosing emitted owner's qualified name, none at file level; `<path>` the space-joined command names below the program, the root `CLI` alone); `name` "CLI <path>"; span and hash of the registration; attributes `transport` (`cli`), `framework` (`cobra`, `clap`, `click`, `typer`, `commander`, `yargs`, `declared`), `name` (the last path element, null for the root), `path` (list), `program` (null when not proven), `aliases` (list), `hidden`, `deprecated`, `runnable`, `conditional`, `handler` (the kind: `function`, `inline`, `none`, `unproven`, `executable`), `handler_identity` (the handler's identity for `function`, else null), and the family's own attributes from its table (`shadowed`, `default_commands`, ...) | a value outside the vocabularies: EF-11 |
| EF-2 | `Builder.Tool`: one proven tool name of an MCP server | a level-4 `mcp_tool` node: identity `mcp_tool:<file>#<owner>.TOOL <name>` at the registration; `name` "TOOL <name>"; attributes `transport` (`mcp`), `library` (`mcp_python`, `fastmcp`, `mcp_typescript`, `mcp_go`, `mcp_go_mark3labs`, `rmcp`, `declared`), `name`, `title` (null when none), `read_only` and `destructive` (only when proven from literals; absent otherwise), `conditional`, `runtime_changed`, `task`, `served_names` (only when a composition is proven), `served` (only when proven either way), `tags` (only when nonempty), `handler`, `handler_identity`, and the family's own attributes | as EF-1 |
| EF-3 | a second record of the same qualified name in one file | `@2`, `@3` appended to the qualified name and the node name, in the order the pass calls the builder (source order) | - |
| EF-4 | a command with handler kind `function` | an `exposes_cli_command` edge from the handler to the command, fact, confidence 1, evidence the registration | no edge for any other kind |
| EF-5 | `Builder.Subcommand(parent, child)` with both commands made by the same builder | a `has_subcommand` edge from parent to child, fact, evidence the child's registration | either end not such a command, or the same command: nothing |
| EF-6 | a tool with handler kind `function` | an `exposes_tool` edge from the handler to the tool, fact, confidence 1 | no edge for any other kind |
| EF-7 | every command and tool | a `contains` edge from the enclosing owner (or the file node at file level) | - |
| EF-8 | a record in a file the test rules of `graphvein.yaml` classify as test | attribute `scope: test` | - |
| EF-9 | a record whose claim depends on the library version (Q5, Q15) | attribute `version_basis`: `lockfile` (Cargo.lock), `manifest_range` (npm, Python and Go manifests) or `unknown` (a range spanning a behaviour change: the differing part is not claimed) | absent on rows that hold at every version |
| EF-10 | `Builder.Diagnose` with a shared code | one diagnostic of the codes `cli_command_duplicate`, `mcp_tool_duplicate`, `cli_name_dynamic`, `mcp_tool_name_dynamic`, `cli_child_unproven`, `entry_registration_error` (a provable startup throw or panic), `mcp_tools_unread` (a hand-written tools/call handler) | another code is refused: a family that needs one reports a contract change |
| EF-11 | a record with no row, an invalid file, no hash or span, a framework, library, handler kind or version basis outside the vocabulary, a handler identity on a non-function handler (or none on a function handler), or a family attribute that is one of the builder's own | no record; a warning `entry_record_refused` naming the record and the problem (a failing or panicking pass: an error of the same code, and that pass's records are dropped, the others kept) | - |
| EF-D | anything else (a form no family pass claims) | nothing; each family's own default row decides its forms | always |

### Manifest rows

`internal/extract/packages` (`readers.go`), on the `package` nodes of rows
CM-M1..CM-M3 of [architecture-graph.md](architecture-graph.md). The row is
reserved while no language family is merged.

| id | form | claim | refusal / unknown |
|---|---|---|---|
| EF-12 | reserved: not emitted until a language family reads it (an independent review found that the targets as first written disagreed with npm, Cargo and the Python build backends on names, drops and which table counts) | none: no package node carries `entry_targets` | every manifest form: no attribute; the attribute name stays reserved for the family that first reads manifest targets, which must implement each tool's rules |

### Server rows

`internal/server` (`apidata.go`, `api.go`, `precision.go`);
`entryServerRows` in `apidata.go`.

| id | form | claim | refusal / unknown |
|---|---|---|---|
| EF-20 | `GET /api/v0/api/endpoints` transport `cli` | endpoint kind `cli_command`, handler edge `exposes_cli_command`, no call kind; listed after `server_action` | - |
| EF-21 | transport `mcp` | endpoint kind `mcp_tool`, handler edge `exposes_tool`, no call kind; listed after `cli` | - |
| EF-22 | the summary of `cli` and `mcp` | `calls_modelled: false`, `never_called: null`, zero calls, no roots; every other transport `calls_modelled: true`; `/api/v0/api/calls` refuses `cli` and `mcp` (400) | never a caller count, never "never called" |
| EF-23 | a `cli_command` row | `id`, `name`, `command`, `path`, `program`, `aliases`, `handler` (kind), `handler_id`, `framework`, `version_basis`, `file`, `line`, `scope`, `flags`; no `caller_count`; ordered by program (null last), path element by element, file, id | - |
| EF-24 | a `cli_command`'s stored facts | flags `hidden`, `deprecated`, `not_runnable` (`runnable: false`), `handler_inline`, `handler_unproven`, `handler_executable`, `version_unknown`, `registered_conditionally`, `registration_shadowed` | other attributes: no flag |
| EF-25 | an `mcp_tool` row | `id`, `name`, `tool`, `title`, `read_only`, `destructive` (null when not stored), `served_names` (null when not stored), `handler`, `handler_id`, `library`, `version_basis`, `file`, `line`, `scope`, `flags`; no `caller_count`; ordered by file, line, id | - |
| EF-26 | an `mcp_tool`'s stored facts | flags `runtime_changed`, `task`, `served_names_unknown`, `not_served` (`served: false`) and EF-24's handler, version and registration flags | other attributes: no flag |
| EF-27 | `GET /api/v0/api/endpoint` (and `/flow`) of a `cli_command` or `mcp_tool` | handler from `handler_identity` and the stored exposes edge (`resolved`, `missing`), or from the kind (`inline`, `none`, `executable`; else `unresolved`); `calls_modelled: false`; `callers` and `near_misses` empty because callers are not modelled | - |
| EF-28 | precision labels | families `cli_commands` and `mcp_tools` (no rule row: `best_effort`, `default_branch`), for the endpoints and the transport's callers label; counted in `/api/v0/precision` and on change items | - |
| EF-29 | the summary's `frameworks` | the distinct `framework` values of the CLI rows, the distinct `library` values of the MCP rows | - |
| EF-30 | `cli` or `mcp` while no language family that reads it is merged (`entrypoint.TransportRead` false; every family is shelved in this release) | `transport=all` (and no transport) leaves the transport out; `transport=cli` or `mcp` answers its summary with `endpoint_count: null`, `endpoints: []`, `frameworks: []` and `not_extracted` naming why ("no CLI framework is read by this version", "no MCP SDK is read by this version"), even when records are stored | never a count of 0 and never "none": the absence is not a fact about the repository |
| EF-SD | any other stored form of the two kinds | passed through as stored attributes of the presented node, no row field | always |

### Web rows

`web/src` (`api/endpoints.ts`, `api/categories.ts`,
`sections/overview/OverviewSection.tsx`); the tests are in
`sections/overview/OverviewSection.test.tsx`.

| id | form | claim | refusal / unknown |
|---|---|---|---|
| EF-40 | the transport labels (a closed map) | `cli` "CLI", `mcp` "MCP tools"; the CLI and MCP summaries parsed apart from the call transports (`entry_transports`), with `calls_modelled` required false | an unknown transport name is a format error, as before |
| EF-41 | the Overview's Interfaces card | one line per transport with commands or tools: "N command-line commands (cobra)", "N MCP tools (fastmcp, mcp_python)" (`declared` is named "declared dispatch"), then one line "Invoked from outside the repository (shell, MCP client); callers not modelled."; no linked or never-called number for them; frameworks found, not read of the areas `cli` and `mcp` as quiet lines | a transport with no command or tool adds no line |
| EF-42 | the API page | the CLI and MCP transports are not shown until its "CLI" and "MCP tools" tabs (EF-100..EF-149); the call transports' strips, lists and "none found" line are unchanged | - |
