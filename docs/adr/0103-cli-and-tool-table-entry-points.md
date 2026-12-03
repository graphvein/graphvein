# ADR 0103 - CLI commands and MCP tools as entry points

**Status:** Proposed
**Date:** 2026-11-29

## Context

Graphvein reads three kinds of entry point: HTTP routes (`route`), Tauri
commands (`ipc_command`, ADR 0038) and Next.js server actions
(`server_action`, ADR 0077). Many repositories have none of these and are
still entered from outside: command-line programs built with cobra (Go),
clap (Rust), click or typer (Python), and MCP servers whose tools an agent
calls by name. pdfcraft is one: no HTTP server or client, but a CLI with a
hand-written `match` over 15 command words and an MCP server whose
`tools/call` goes through a table of 217 tools and a `match` with 210
string arms. Today the API views show nothing for such a repository.

The question is whether these reuse the `ipc_command` kind (a named command
with a handler, like a Tauri command) or get kinds of their own. Existing
claims read `ipc_command` as Tauri: a component with a non-test
`ipc_command` is kind `tauri_core` (architecture graph, row CK2); the change
impact rows for commands and invokes name Tauri call statuses; the API
view's `tauri_ipc` transport pairs it with `ipc_call` and a Tauri status
set.

The frameworks' own source, read at cobra v1.10.2, clap 4.6.10
(clap_builder 4.6.10, clap_derive 4.6.9), click 8.5.1 (and 8.1.8, 8.2.0),
typer 0.29.3 and the Python MCP SDK 2.3.0 (and 1.30.0), fixes what a command
or tool name is:

- Names are matched exactly; prefix matching and case folding are opt-in
  (`cobra.EnablePrefixMatching`, `EnableCaseInsensitive`, clap
  `infer_subcommands`, a click `token_normalize_func`).
- Duplicate names resolve differently: cobra takes the first child of a list
  it sorts in place with an unstable sort; clap takes the first registered;
  click and typer keep the last (dictionary assignment); the MCP SDK keeps
  the first.
- Default names are derived: cobra from the first word of `Use`; clap derive
  from the variant ident in kebab case (the root from `CARGO_PKG_NAME`);
  click from the function name with `_` replaced by `-`, and from 8.2.0 a
  trailing `-command`, `-cmd`, `-group` or `-grp` removed; typer the same
  without the removal; the MCP SDK from `__name__`.
- Some commands are implicit: cobra adds `help` and `completion` at
  execution, clap adds `help`; a typer app with a single command and no
  callback is that command, with no command word.
- `ArgMatches::subcommand()` reports the canonical name even when an alias
  was typed, so a dispatch arm on an alias never runs.

## Options considered

- **Reuse `ipc_command` with a transport attribute.** Fewest new kinds, but
  every reader of `ipc_command` (component kinds, change impact, the API
  transport and its status set) would have to branch on the attribute, and
  existing records would change meaning: a CLI repository would read as a
  Tauri core to any consumer that does not know the attribute. Rejected.
- **One new kind `entry_command` with a `surface` attribute.** Shares one
  view for CLIs and MCP tools, but their invokers, attributes (command
  tree, aliases and program name against tool hints) and UI differ, so
  every consumer would branch on `surface`. Not selected.
- **One kind per entry-point family.** `cli_command` and `mcp_tool`, each a
  transport of its own in the API view. Selected. The same rule decides
  later families (tRPC and gRPC procedures are ADR 0104's question).

For the handler side of a hand-written tool table, which no library
describes, the options were a heuristic (any `match` on a string parameter
near the text `tools/call`) or a declaration. A heuristic would claim
handlers from guesses; a declaration in `graphvein.yaml`, as ADR 0097 does
for client wrappers, names the dispatch function and lets the source prove
the rest. Selected.

## Decision

- **Kinds.** Level-4 node kinds `cli_command` (one proven command of a
  command-line program at one command path; a command object registered
  under two parents is two nodes) and `mcp_tool` (one proven tool name of an
  MCP server). Edge kinds `exposes_cli_command` (handler function or method
  to `cli_command`), `has_subcommand` (parent to child `cli_command`) and
  `exposes_tool` (handler to `mcp_tool`), all facts at confidence 1, only
  when every part is proven.
- **Identity.** `cli_command:<file>#<owner>.CLI <path>`, the declaration's
  file, the enclosing symbol as for `ipc_command`, and the space-joined
  command names below the program (the root is `CLI` alone);
  `mcp_tool:<file>#<owner>.TOOL <name>` at the registration. Repeats in one
  file get `@2`, `@3`.
- **Attributes.** `cli_command`: `framework` (`cobra`, `clap`, `click`,
  `typer`, `declared`), `name`, `path`, `program` (when proven), `aliases`,
  `hidden`, `deprecated`, `runnable`, `handler` (`function`, `inline`,
  `none`, `unproven`), `conditional`, `scope`. `mcp_tool`: `library`
  (`mcp_python`, `declared`), `name`, `title`, `read_only` and
  `destructive` (only from literals), `handler`, `conditional`, `scope`.
  Flags and arguments are not modelled.
- **Recognition.** Each framework gets a claim contract table (draft rows
  CB for cobra, CL for clap derive and builder, CK for click, TY for typer,
  MC for the Python MCP SDK), objects proven only through imports that
  resolve to the framework, every other form in the table's unknown default.
  Duplicate names follow the framework: where the winner is not fixed by the
  source (cobra) neither duplicate gets a handler edge; where it is (click,
  typer, MCP SDK) the losing registration is `shadowed`. Implicit commands
  are not nodes; the root lists them in `default_commands`. Opt-in prefix or
  case matching marks the root `matching_unread`.
- **Declared dispatch.** `graphvein.yaml` `entry_points.dispatch` entries
  (`file`, `function`, `parameter`, `surface` `mcp` or `cli`, an optional
  `table` with a `constructor` whose first argument is the name) make every
  string-literal arm of a `match` on that parameter a node; an arm whose
  body is one call to a resolved function gives the handler edge, other
  bodies are `handler: inline`; a guarded arm before an unguarded one of
  the same name makes the node conditional; a later unguarded duplicate is
  a dead arm (diagnostic); the fallback arm claims nothing. The optional
  table is cross-checked against the arms by name. An unresolvable
  declaration is a warning and unused.
- **Contract.** The kinds are extensible kinds within contract v1 (no
  `contract_version` change), listed in `docs/contract/v1.md` with the
  other kinds Graphvein's indexer adds; identities in
  `docs/lang/identity.md`; claim tables under `docs/contract/claims/`.
- **Views.** The API view gains transports `cli` and `mcp` with no call
  kind (`calls_modelled: false`, rows without `caller_count`). The
  Overview's Interfaces card names their counts and frameworks with
  "invoked from outside the repository; callers not modelled" instead of
  linked and never-called numbers. The API page gets "CLI" (the command
  tree) and "MCP tools" tabs. Component kinds gain `cli` and `mcp_server`.
  Change impact gains rows for the new nodes and edges. Graphvein's MCP
  server accepts the new transports in `endpoints`, resolves the nodes by
  identity or name as today, and leaves them out of "endpoints without a
  stored caller", saying why.

## Consequences

- A repository whose only entry points are a CLI or an MCP server shows
  them, with handler links, instead of an empty API view.
- No existing record changes: `ipc_command`, `route` and their readers keep
  their meaning. Consumers that list transports must accept the two new
  ones; the web client's transport labels are a closed map today and are
  widened in the same change.
- Each framework needs its cached syntax to keep the forms its table
  reads (Go composite literal fields, Rust derive attributes and string
  `match` arms, Python decorator calls on non-route receivers); each
  widening is an extractor version change of its own task.
- Oracles run the frameworks' own listings on fixtures only (cobra
  `Commands()` and `Find`, clap `CommandFactory::command()` and
  `get_subcommands()`, click and typer `list_commands` / `get_command`, the
  MCP SDK's `list_tools()`); any disagreement is a precision stop.

## Known gaps

- Callers are not modelled: scripts, CI files and other repositories that
  run a command or call a tool are not linked.
- cobra handlers written as function literals (common in large CLIs) get no
  handler edge (`handler: inline`).
- clap builder dispatch links only when the `ArgMatches` come from
  `get_matches*` in the same function; matches carried in a struct field or
  passed from another function are unproven.
- Lazy-loading click groups (`get_command` overrides), custom `cls=` group
  classes, plugin entry points and Flask's `FlaskGroup` app commands are
  not read.
- Other MCP SDKs (the separate `fastmcp` package, the TypeScript SDK,
  Rust `rmcp`), urfave/cli and hand-written argument parsers without a
  declaration are not read; there is no "found, not read" area for them yet
  (ADR 0095's areas are `http_routes`, `rpc` and `orm`).
- Flags, arguments and tool input schemas are not part of the nodes.

## Revision 1 (2026-12-02): four languages and their MCP SDKs

**Status of this revision:** Proposed

The scope widened to CLI frameworks and MCP SDKs in TypeScript, Python, Go
and Rust: commander and yargs; click and typer; cobra; clap; the TypeScript
MCP SDK (`@modelcontextprotocol/sdk` 1.x and `@modelcontextprotocol/server`
2.x), the Python `mcp` SDK and the separate `fastmcp` package, the Go
`modelcontextprotocol/go-sdk` and `mark3labs/mcp-go`, and Rust `rmcp`. The
design record (the T104 design record (internal)) was revised against each
library's own source at commander 15.1.0 (duplicates also 11.1.0 to
14.0.3), yargs 18.2.0 and 17.7.2, `@modelcontextprotocol/sdk` 1.32.2,
`@modelcontextprotocol/server` 2.4.0, fastmcp 4.2.6, 3.4.12 and 2.14.7, mcp
2.3.0 and 1.30.0, go-sdk v1.9.0, mark3labs/mcp-go v1.7.0, rmcp 3.12.0 and
rmcp-macros 3.12.0 (default router also at 2.2.0, 1.8.0 and 0.8.5).

What holds: the two node kinds, the three edge kinds, both identities, the
rule that objects are proven only through imports resolving to the library,
callers not modelled, implicit commands as `default_commands`, the declared
dispatch, the views and the fixture-only oracles. No new kind is needed.

What changes:

- **Duplicates.** The libraries differ more than the Decision states. The
  TypeScript SDK throws on a second registration of a name, as commander
  does from 12.0.0 (up to 11.x the first wins); go-sdk, mark3labs and rmcp
  keep the last registration; yargs keeps the last; fastmcp follows its
  `on_duplicate` setting (default: keep the last, with a warning); the
  Python SDK keeps the first through `add_tool` and the decorator but the
  last within its constructor's `tools=` list. The rule becomes: where the
  source fixes the winner, the losing registration is `shadowed`; where
  registration throws or panics, both are kept without handler edges and a
  warning names the startup error; where the winner depends on a version or
  setting that is not proven, neither gets a handler edge.
- **Served names.** fastmcp serves a mounted server's tool under
  `<namespace>_<name>`. A tool stays one node at its registration; a new
  attribute `served_names` lists the names under each proven root (literal
  namespaces only). Proposed default, pending review.
- **Attributes.** `cli_command.framework` adds `commander` and `yargs`;
  `handler` adds `executable` (a commander executable subcommand, run as a
  separate program). `mcp_tool.library` becomes `mcp_python`, `fastmcp`,
  `mcp_typescript`, `mcp_go`, `mcp_go_mark3labs`, `rmcp` or `declared`; new
  `mcp_tool` attributes `served_names`, `served` (an rmcp router reaches a
  server handler), `runtime_changed` (the code changes the tool table at run
  time), `tags` and `task`; both kinds add `version_basis` where a claim
  depends on the library version.
- **Run-time changes.** Every SDK can disable, remove or rename tools at
  run time. A literal call marks the tool `runtime_changed`; other forms
  mark the server `tools_unread`. Neither is a claim that a tool is absent.
- **Hand-written handlers.** A low-level `tools/call` handler (TypeScript
  `Server.setRequestHandler`, Python low-level `Server`) gives no tool
  nodes and an info diagnostic; a declared dispatch can read it.
- **Version-dependent rules** (commander duplicates, rmcp's default router,
  fastmcp's mount parameter, TypeScript SDK v1 against v2) claim only what
  holds at every version the manifest range allows; Cargo.lock decides for
  Rust. npm and Python lockfiles are not read.
- **Claim table ids** get a prefix of their own in the public tables (the
  draft prefixes collide with existing public rows): `ECB-`, `ECL-`,
  `ECK-`, `ETY-`, `ECM-`, `EYA-`, `EMC-`, `EMT-`, `EMF-`, `EMG-`, `EMR-`,
  `EDD-`, and `EF-` for the shared rows. One public claims file per
  language family under `docs/contract/claims/`.
- **Frameworks found, not read.** Proposed: ADR 0095's areas gain `cli` and
  `mcp`, listing only libraries that are not read (for example urfave/cli,
  kong, oclif, `@mastra/mcp`, `rust-mcp-sdk`), so a repository built on one
  of them is not shown as having no CLI or MCP server. This widens an
  accepted ADR's closed list and needs the developer's decision; ADR 0095
  itself is not edited here.
- **Payloads.** The TypeScript cache already keeps every call chain with
  literal and object-literal arguments. Python needs decorator records for
  non-route receivers, Go a gate for cobra and MCP imports, Rust enum
  variants, field and method attributes, match arms and `+` chains, and the
  package reader the targets of `bin` and script entries. These share one
  extractor version.

The Known gaps change accordingly: "Other MCP SDKs ... are not read" is
replaced by "MCP SDKs other than the six listed above, and registrations
through wrapper or inventory layers, are not read"; tools hidden or added
at run time (tag filters, transforms, providers, session tools) are marked,
not listed.

## Revision 2 (2026-12-02): the shared foundation (T104)

**Status of this revision:** Proposed

The foundation every language family builds on is in place, with no
family pass claiming anything yet (extractors-66):

- **Builders.** `internal/extract/entry` makes every `cli_command` and
  `mcp_tool` record, its `contains` and handler edges and
  `has_subcommand`, applies the identity rule, the test scope and the
  vocabularies, and refuses (diagnostic `entry_record_refused`) a record
  outside them. Each family claims only through it, from its own pass
  file; the public rows are `docs/contract/claims/entry-points.md`
  (EF-1..EF-42).
- **Handler attribute.** `handler` keeps the Decision's meaning (the
  handler kind); the handler's identity is the new attribute
  `handler_identity`, so the API and MCP views read it without walking
  edges, as they do for routes.
- **Manifest targets.** `package` nodes gain `entry_targets` (npm `bin`
  paths, Cargo `[[bin]] path`, Python script references, as written),
  only on manifests that have one.
- **Views.** The API transports `cli` and `mcp` carry
  `calls_modelled: false` and `never_called: null` (every other transport
  `calls_modelled: true`); the endpoint view reports the handler states
  `none` and `executable` besides the existing ones. Change impact adds
  rows C19..C22 and relations I17..I19, and I20, which answers
  `not_extracted` with the reached commands and tools ("invoked from
  outside the repository: callers not modelled"). The MCP server rows are
  MC-34..MC-37; Graphvein's `impact` walk follows a handler forward to its
  command or tool as it does to its route. Component kinds `cli` and
  `mcp_server` are rows CK8 and CK9.
- **Overview.** A transport with no command or tool adds no line, and is
  not named in the Interfaces card's "none found" line: until a family's
  pass is merged, "CLI: none found" would read as a fact about the
  repository when nothing was read.
- **Frameworks found, not read.** The areas `cli` and `mcp` are added with
  rows FN-F46..FN-F69 (libraries no family reads); the list is known only
  from a run of extractors-66, since an extractors-65 run read three areas.

## Revision 3 (2026-12-03): language families shelved

**Status of this revision:** Proposed

The language families (the CLI and MCP readers for TypeScript, Python,
Go and Rust described in Revision 1) are not part of the release. No
Graphvein reader claims a `cli_command` or `mcp_tool` today.

What stays: the shared foundation of Revision 2 (node and edge kinds,
the builders, one pass per language that claims nothing, the hidden API
transports `cli` and `mcp`, the change
impact and MCP server rows, and the absence of any "CLI: none found"
line).

What changes: the libraries the families were designed to read are
listed as frameworks found, not read until a family merges; the change
that merges a family removes its rows and moves its packages to the read
list. Rows FN-F70..FN-F88 of `docs/extract/frameworks-not-read.md`:
`commander` and `@commander-js/extra-typings` (Commander.js), `yargs`,
`@modelcontextprotocol/sdk` and `@modelcontextprotocol/server` (MCP
TypeScript SDK); `click`, `typer`, `mcp` (MCP Python SDK), `fastmcp` and
`fastmcp-slim` (FastMCP); `github.com/spf13/cobra`,
`github.com/modelcontextprotocol/go-sdk` and `github.com/mark3labs/mcp-go`;
`clap`, `clap_derive` and `clap_builder` (clap), `rmcp` and `rmcp-macros`
(rmcp). A repository built on one of them shows "found, not read" with
the manifests that declare it, instead of nothing. The rows are added
under extractors-66 (no release carried extractors-66 before them), so
FN-S1 is unchanged.

`entry_targets` (row EF-12) is not emitted: the review of the
foundation as it ships found npm `bin` names npm does not
install, Poetry scripts no backend installs and entries of manifests the
tool refuses. No reader uses the attribute while the families are
shelved, so the row is reserved, and the family that first reads
manifest targets implements each tool's rules (npm's bin normalisation,
the Poetry table only under poetry-core and only without
`[project.scripts]`, no entries from a manifest the tool refuses).

The changes view and the API and MCP endpoint views treat `cli` and
`mcp` as not extracted until a family merges: `transport=all` leaves
them out, `transport=cli` and `transport=mcp` answer with the unknown
`not_extracted` instead of a count, and the changes summary lists
`cli_commands` and `mcp_tools` under `not_extracted`.

The Decision, Consequences and Revision 1 describe the families as
designed; until a family merges, read them as the design, not as what
Graphvein reads.
