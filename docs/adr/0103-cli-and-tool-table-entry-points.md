# ADR 0103 - CLI commands and MCP tools as entry points

**Status:** Accepted (delegated review, 2026-12-13), as amended by Revision 4 and released in v0.4.0 (export pull request graphvein/graphvein#47, CI green); Revisions 1-3 stay Proposed: their Python and Rust parts are the design until those families are read. Revisions 7 and 8 accepted (delegated review, 2026-12-21; see their status lines). Revision 9 accepted (delegated review, 2026-12-26; v0.4.3).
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

## Revision 4 (2026-12-07): two tiers, audits, and the Go family read

**Status of this revision:** Accepted (delegated review, 2026-12-13; released in v0.4.0)

The work resumed under two developer decisions (2026-12-03): the merge
bar is zero known *confident* wrong facts, and claims that hold only
under a named assumption are allowed when they are shown as such. Each
language is closed by three finite audits before code, and Go, the
family with the closest-to-closed surface, is the first to be read. The
Python and Rust families stay as Revision 3 left them; TypeScript is read without a fact tier (below).

### Two tiers

- **Fact** (confidence 1): what the audited forms alone prove. A record
  without a `tier` attribute is a fact, so every record written before
  this revision reads as one.
- **Inferred**: a `cli_command` or `mcp_tool` record with `tier:
  inferred`, `assumes` (the assumption ids it needs, in id order) and,
  for EA-2, `version_read` (`<module>@<release>`, the audited release
  whose behaviour it states). A record is inferred when the fact tier
  does not claim the registration at all (its existence holds only under
  an assumption, as for library code the repository holds: EA-2); a fact
  record never carries an attribute that needs an assumption (it is left
  out with its `_unknown` marker instead). Its `exposes_cli_command`,
  `exposes_tool` and `has_subcommand` edges are `provenance: inferred`
  at the family's confidence (for `has_subcommand` the lower of the
  inferred ends'); an edge is never more certain than its weaker end.
  The `contains` edge stays a fact. Optional attributes on extensible
  kinds: contract v1 is unchanged (`docs/contract/v1.md`).
- **Confidence and evidence bands (design rule D3; bands by developer
  decision 2026-12-08, shared by every family).** Per family and
  assumption set, all adjudicated claims correct (every changed claim
  plus a seeded sample over the corpora): 30 or more adjudicated claims,
  band `checked`, the lower bound of the 95% Wilson interval of the
  correct share capped at 0.9; 5 to 29, band `limited` ("limited
  evidence: checked on N claims"), the bound capped at 0.6; 0 to 4, band
  `unchecked` ("not yet checked on real code", or "checked on N claims"
  for 1 to 4), a fixed 0.3; rounded to one decimal. For an assumption about
  one named thing (a variable, a setting, a file, a package, a router) the
  count is that of the different things for which the assumption itself was
  confirmed, not of the results that rest on it; for a general pattern every
  judged result counts. A record naming
  several sets takes the lowest confidence and the weakest band
  (`evidence`, `adjudicated`); a set with an adjudicated wrong claim whose
  assumption held emits no inferred records until fixed. (Before the
  bands, fewer than 30 adjudicated claims emitted nothing.) The Decision's "all facts at confidence 1" is
  amended for the inferred tier only. The Go table (`entry.GoInferred`)
  has one row per family and admitted assumption set: a record is
  inferred only when every set it names is admitted for its family, at
  the lowest confidence of those sets; a part of a record resting on a
  set not admitted stays as the fact tier states it (counted per family:
  the checks, middleware and registration patterns the sets cover are
  library specific). A test override switches every set on for fixtures
  and round 0.
- **Fact records with inferred details (developer decision 2026-12-08,
  shared by every family; row EF-18).** Before, a command or tool one of
  whose parts needed an assumption was one inferred record, so its
  proven parts (existence, name, path, aliases, hidden, deprecated,
  runnable, framework, program, title, hints, conditional as the fact
  tier states it) left every fact answer (cli/cli: 1 fact command, 109
  inferred). Now each pass runs twice when it made an inferred record:
  as shipped and as the fact tier (no set admitted). A registration the
  fact tier claims is one fact record with exactly the fact tier's
  attributes and edges; what the inferred tier states beyond it (an
  unconditional registration, a handler, `handler: none`, the implicit
  commands of a root, an attribute) is the record's refinement, the
  attribute `refinement` (`tier`, `assumes`, `version_read`,
  `confidence`, `evidence`, `adjudicated`, `adds`, `removes`); a part is
  never in both. The inferred tier's edges the fact tier does not hold
  (a handler edge) keep `provenance: inferred` and attach to the same
  identity; an edge the fact tier holds (a `has_subcommand` edge between
  two fact records) stays a fact. Options considered: a second node with
  its own identity and a `refines` attribute naming the fact record
  (every node consumer, the component kinds, search, the explorer and
  change items, would see two records of one registration and need to
  skip one), an edge `refines` between two nodes (the same, plus a new
  edge kind), and the refinement as an attribute of the fact record
  (chosen: one node per registration as before, its identity rule
  unchanged, the views read the refinement where they show inferred
  details). The API presents a refinement as a row of its own only in
  an inferred answer, marked by `refines`; an answer of both tiers
  attaches it to its fact row. A refinement never turns a fact answer
  or count into an inferred one; an inferred step through its handler
  edge stays "may" with the refinement's assumptions.
- Forms the audits prove wrong refuse in both tiers; a form whose
  violation is visible in the repository's code is never covered by an
  assumption; nothing is promoted silently.

### Assumptions

Each inferred record names only the assumptions it needs, and every view
shows each with its text (`entry.Assumptions`):

| id | text |
|---|---|
| EA-1 | "The program does not change its commands, tools or the library's objects through reflection or code built at run time." |
| EA-2 | "The library code the program is built with (installed, vendored or replaced) behaves like release <x.y.z> that was read." (each record's view names its release, `version_read`; a list of records reads "the release that was read") |
| EA-3 | "The committed program starts: its own startup code and the library's checks at startup run without error." |
| EA-4 | "Middleware and hooks on the server pass calls to the registered handler, apart from calls they reject (for example failed authentication), and do not hide, rename or replace tools." |
| EA-5 | "Calls Graphvein cannot follow (into dependencies, or through function values and interface methods) return normally and do not register, rename or replace commands, tools or handlers." |
| EA-6 | "Nothing outside the repository changes the program's arguments before it parses them." |
| EA-7 | "The program runs as its source reads: its build steps, module loading and launchers do not change which code runs or in what order." |

#### The standing premise EP-1

Every record, fact and inferred, in every language (Go and TypeScript
now, Python and Rust when their families are read), rests on one
standing premise (developer decision 2026-12-09, Proposed text):

| id | text |
|---|---|
| EP-1 | "Assumes the committed program is valid for the runtime that starts it: it parses, its modules resolve and load, and its build and launch options are valid." |

The premise is not an assumption of the inferred tier: no record names
it in `assumes`, it never makes a record inferred and it is not counted
in an evidence band. It is shown once, not per record: on the CLI and
MCP tabs a line under the tab's strip (as the Schema page states its
assumptions), in the API's endpoints answers for the `cli` and `mcp`
transports and in `/endpoint` and `/flow` of one record (`premise`,
`{id, text}`: entry-points row EF-38), and in the envelope assumptions
of Graphvein's MCP tools whose answers include a CLI command or MCP tool
(mcp-server row MC-44). Its id cannot collide with an EA-n id.

Why: the TypeScript verification of 2026-12-09 (review TV2) found wrong
facts whose only cause was a program its runtime rejects before any of
its code runs: an early error the grammar accepts (a redeclared `let`,
a legacy octal literal in an ES module), syntax Node's type stripping
refuses, a module that does not resolve or load as written, an invalid
value of a launcher option, a build that writes nothing. Each is a
property of the program's validity, not of what a valid program does;
deciding them all would mean reimplementing each runtime's parser,
loader and option checks. Under the premise a claim on such a program
breaks only the premise, and the claim files list, per language, what
Graphvein leaves to it (section "Standing premise": what is not
checked). The premise adds no refusal and removes none: what a pass
proves (a program it proves never loads claims nothing) stays as it
was, and a program that does run but differently from what the pass
reads (module resolution conditions, the module format Node picks, code
a bundler drops) is not covered by it: those are read exactly or
refused.

EA-7 was added on 2026-12-09 (developer decision, Proposed text). A
program whose bin names output that a build step the rows do not read
writes (a repository build script, a bundler or a bundler configuration
the toolchain audit does not read), or that a way of starting it the
rows do not read (an unread runner, an unread runner option, several
runners) may run in another order or format, was refused in both tiers;
it is now read as its source reads, every claim of it inferred under
EA-7. What a build or runner the rows do read proves stays as it is
(a read build that does not write the target, read runners that
disagree, a compilation ts-node would refuse); a repository preload
keeps its own treatment (EA-3, dispatch unproven). The TypeScript claim
file gives the forms (closed lists 3d and 3e); the Go family has no
claim that rests on it (its claim file, "Assumptions").

EA-7 was widened on 2026-12-10 (developer decision, Proposed text, all
languages): it read "The program runs as its source reads: build steps
and launchers Graphvein did not read compile and start it without
changing the order or meaning of its code." and now also covers module
loading, whether or not the rows read the build or launcher: "The program
runs as its source reads: its build steps, module loading and launchers
do not change which code runs or in what order." (chip label "build and
loading change nothing"). Why: the TypeScript verification of 2026-12-10
(review TV3) found wrong facts where a program that loads and runs takes
other code than its source reads: a build or runner eliding an import
used only as a type, a bundle dropping a module whose binding only dead
code reads, a loader preferring a `.js` file beside a `.ts` file, a
dependency a bundler leaves external, Node's directory and URL rules for
specifiers, the module format of compiled output.

**TypeScript has no fact tier in v0.4.0** (developer decision 2026-12-10).
Every TypeScript `cli_command` and `mcp_tool` record and its edges are
inferred: each names EA-3 and EA-7, plus every other assumption the pass
names for it (EA-1, EA-2, EA-5, EA-6). What the pass refuses still
refuses (forms proven wrong, the built-in refusals of row TSS-B, link
errors, re-export cycles); what it read as a fact is inferred with the
same content, and a fact record's refinement (row EF-18) is folded into
its record, so no TypeScript record carries one. The evidence bands are
recomputed from the adjudicated claims with their widened sets (every
claim names EA-3 and EA-7; each was correct with its assumptions held):
EA-3 and EA-7 are `checked` at 0.9 for commander (118 claims), yargs
(82) and mcp-typescript (75); the other sets keep their bands. A fact
tier for TypeScript is not offered: the fact tier's code stays in place
behind a switch (`entry.SetTypeScriptFactTier`, off as shipped), and
round 0 and the behaviour-line oracle check still run it, beside a check
that no TypeScript record is a fact as shipped. Options considered:
keeping the fact tier and fixing each finding of review TV3 (each class
needs another runtime's rules reimplemented, and the review rounds kept
finding new ones), and refusing the families (losing every claim the
adjudication found correct). The views need no new rule: the CLI and MCP
tabs of a TypeScript repository show the empty fact state of row EF-126
("no fact" with the inferred count), the Overview "M inferred ...
(assumptions shown)", and the architecture view its inferred-only
component boxes. The TypeScript claim file ("Tiers and assumptions")
gives the detail.

EA-3 was reworded on 2026-12-09 (developer decision, Proposed text):
it read "The committed program starts: the library's checks at startup
pass." and now also covers the program's own startup code: the fact
tier claims a command or tool only when everything that runs before it
is a form of a closed list of audited startup forms (the TypeScript
claim file's rows TSS-*); a command or tool after any other step rests
on EA-3. Go's and TypeScript's existing uses of EA-3 (startup checks the
pass cannot decide) are covered by the new text unchanged.

EA-2 and EA-4 were reworded on 2026-12-08 (developer decision): EA-2
read "The installed version of the library behaves like the release that
was read; the repository does not lock the exact version." and now also
covers library code the repository holds or names (a vendor directory, a
`replace`), whose claims leave the fact tier; EA-4 read "Middleware and
hooks on the server pass each call to the registered handler and do not
hide tools." and now names the calls middleware rejects (the
adjudication read that meaning, so its counts stand).

EA-5 was widened on 2026-12-07 (developer decision): it covered
dependencies outside the repository only ("Dependencies the repository
does not contain return normally and do not register, rename or replace
commands, tools or handlers on objects they receive."); it now also
covers calls through function values and interface methods that the
pass cannot resolve to repository code. The fact tier is unchanged by
the widening. The per-language detail of each assumption is in the
language's claim file (`docs/contract/claims/entry-go.md`, "Assumptions").

### Audits and round 0

Every language is implemented against three audits, each a table in the
code that a test keeps equal to its public summary; a form no audit row
covers is refused, never claimed, and a review finding that maps to no
row stops the round for a rethink instead of a patch.

- **Grammar audit**: every named node kind of the bundled tree-sitter
  grammar classified read, refuse or inert; the capture walks the syntax
  tree with exact lexing and sends any kind the table does not list to
  its refuse handler. Go (tree-sitter-go v0.25.0): 94 read, 4 refuse, 14
  inert, with the body's control-flow graph (labels, `goto`, `break`,
  `continue`, `fallthrough`, `switch`, `select`).
- **Library API audit**: every public symbol of the libraries at every
  admitted release, classified read, refuse or no effect, generated from
  the release archives (read, never run). Admitted releases are exactly
  the audited set; a release inside an audited behaviour line that was
  not read is EA-2. Go: cobra v1.0.0 to v1.10.2, go-sdk v1.8.0-pre.1 to
  v1.9.1, mark3labs/mcp-go v0.44.0 to v1.8.0, every release in those
  ranges (go-sdk v1.9.1 and mcp-go v1.8.0 joined after the review RG:
  their diffs change nothing the rows read); a dependency audit adds the calls a program makes before a
  registration (the go1.27.4 standard library, pflag v1.0.3 to v1.1.0,
  the read packages): returns, exits, blocks, or runs a startup check.
- **Toolchain audit**: the build tool's rules that decide which files and
  which library version make the program, each handled, refused or an
  environment row (Go: rows GT-1..GT-24: build constraints, file name
  suffixes, cgo, test files, module boundaries, `go.mod` directives with
  module graph pruning, `go.work` by MVS, vendor agreement, the checksum
  database, GOFLAGS/GOWORK as a standing environment row).
- **Round 0**: the run-confirmed probes of every earlier review are
  committed fixtures with their run-time truth, checked in both tiers
  before any review: a fact claim equals the truth, an inferred claim
  equals it or names the assumption the probe breaks (only probes tagged
  so), everything else refuses. Go: 107 probes (the 59 of the shelved
  reviews and CF1-CF48 of the fix rounds, CF38-CF48 for the independent
  review RG), confirmed by the Go oracle at every admitted release it
  builds (CF48, a `replace` with a directory, by a direct run).

### Presentation

- **API** (`/api/v0/api/endpoints?transport=cli|mcp`): parameter `tier`
  (`fact` by default, `inferred`, `all`). A fact answer holds fact
  records and fact counts only; `all` rows carry `tier`, `assumes` and
  `version_read`, the summary `fact_count` and `inferred_count`, and the
  envelope `assumptions` (`{id, text}`) for every id shown. `/endpoint`
  and `/flow` of an inferred record show the tier and the assumption
  texts first. A fact record with inferred details (row EF-37) is a fact
  row in every answer, its `refinement` attached in `all` (never a row of
  its own), a row with `refines` in `inferred`; the summary adds
  `refined_count`, and `inferred_count` counts the inferred records
  only. Its `/endpoint` keeps the fact handler and adds
  `inferred_handler` and the `refinement` with its texts.
- **Graphvein MCP server**: `endpoints` takes the same `tier` (default
  `fact`); every inferred record carries its assumption texts and its
  evidence band; `impact` (and the CLI's `graphvein impact`), `chain` and
  `endpoint` follow inferred edges only as inferred steps ("may") with
  their assumption ids and texts, never inside a fact answer.
- **UI**: the API page gets the "CLI" and "MCP tools" tabs, with fact
  counts and "+M inferred"; "Facts" and "Inferred" sub-tabs (inferred rows
  grouped by assumption, each with a chip in plain words and the full
  text in its tooltip and details), or one combined list (fact rows, then
  a separate "Inferred: holds if ..." group) chosen with a switch and
  remembered per browser. The detail of a command or tool states the
  tier first. Commands and tools are named as the user types or sees
  them (program and path, tool name), never by the node's internal name.
  The All tab counts and lists CLI and MCP fact records beside the other
  transports (inferred records only as "+M"); an empty CLI or MCP tab says
  why (none found, none in the languages read, or no fact; row EF-126).
  The Overview's Interfaces card reads "program gh with N commands
  (cobra)" (the root command is the program, not one of N; the API's
  `program_count`), ", R with inferred details" when fact records have a
  refinement and, when there are any, "+ M inferred". The Inferred
  sub-tab groups the inferred records by evidence band, the weakest last,
  and the detail states the band in words. Facts lists every fact
  record; a refined row keeps its fact text with a small "inferred
  details" marker; each band of the Inferred sub-tab has two parts,
  "Inferred details of fact records" (what is added, such as "always
  registered" or "handler X", with the assumption chip) and "Inferred
  only"; the combined list shows a fact row's details beneath it; the
  detail shows the fact parts first, then an "Inferred details" box with
  what is added, the assumption texts, the band and the confidence.
- **Architecture** (developer decision 2026-12-09; rows CK10 and CK11 of
  `docs/contract/claims/architecture-graph.md`): a component whose
  non-test CLI commands (or MCP tools) are all inferred has the kind
  `cli` (or `mcp_server`) as inferred, in `inferred_kinds` apart from its
  fact `kinds` and `counts`: the union of the records' assumptions with
  their texts, the weakest evidence band among them and the count in words
  ("2 commands, all inferred"); the map draws it dashed with the
  assumption chip (the whole card when no fact kind but `package` holds).
  A component with any fact record keeps the fact kind (CK8, CK9)
  unchanged. Options considered: the kind in `kinds` with a tier per kind
  (every reader of `kinds` would have to skip it to stay fact only), and a
  separate list (chosen).
- **What else exists** (developer decision 2026-12-09; rows MC-41 to MC-43
  of `docs/contract/claims/mcp-server.md`): a fact answer of the MCP
  `endpoints` tool names in `omitted` how many inferred records and
  refinements it left out and how to get them; the server instructions
  name the layers of an answer, one line each with its selector, so a
  later layer adds one line; the tools that answer both tiers say in their
  descriptions that an inferred answer names what to verify.
- **Chain** (row CH14): CLI commands and MCP tools are chain starts and
  steps (handler, subcommands, parent; up from a handler beside its
  routes); inferred steps say "may" and carry their assumptions.
- **"Shares code with"** on the detail of commands, tools, routes, Tauri
  commands and server actions: the entry points whose handlers reach the
  same functions within the chain depth (configurable: this browser's
  choice, else `ui.chain_depth`; "Show more" raises it to 10 for one
  view); a pair resting on anything inferred "may share", with the
  endpoint's own and the entry's own assumptions kept apart.
- **Change impact** (row G9): every entry point a change reaches in one
  list ordered by kind (routes, Tauri commands, server actions, CLI
  commands, MCP tools); inferred records and edges are followed with
  "may" wording and their assumptions, as ADR 0056 I8 does for inferred
  table access. Changes C19 and C21 compare `tier`, `assumes`,
  `version_read` and `refinement`, fold their `contains` edges, and start
  an impact traversal.

### The Go family as read

Claimed (claim table `docs/contract/claims/entry-go.md`, rows ECB- and
EMG-): cobra commands of proven command objects (literals and factories)
reached from a root whose `Execute*` serves, with their names, paths,
literal aliases, `hidden`, `deprecated`, runnable state, handler (a
function with its edge, inline, none or unproven), the implicit `help`
and `completion` as the root's `default_commands` per release line,
duplicates, prefix and case matching, and conditional registration
(branches, early exits, build constraints, cgo); tools of go-sdk and
mark3labs/mcp-go servers (`AddTool`, `AddTools`, `AddTaskTool(s)`) with
their names, titles, literal hints, task tools, handlers, the run-time
changes of the tool set (`runtime_changed`) and conditional registration;
registration-time and startup checks evaluated from literal syntax
(proven passing: fact; proven failing: refused in both tiers; not
evaluated: unproven in the fact tier, EA-3 in the inferred tier); the
selected library version per the toolchain rows (library code the
repository holds or names, `vendor/` or a `replace` with a directory or
another module: every claim under EA-2, none as a fact). The Go family declares
both transports read (`entry.MarkTransportRead("go", "cli", "mcp")`), so
a repository with Go code gets counts instead of `not_extracted`; a
repository with no Go code keeps the `not_extracted` answers of Revision
3; a repository with Go beside TypeScript, JavaScript, Python or Rust
code lists its Go records and names the languages its list leaves out
(`languages_not_read`, `partial`), never a bare "none". Cobra, the MCP Go
SDK and mcp-go leave the frameworks found, not read table (rows
FN-F80..FN-F82 retired) and join the read list.

Known gaps (Go): commands and tools registered through wrappers,
inventories or generated tables (github-mcp-server's registry, gh's
`RunE` wrappers) are not claimed or keep `handler: unproven`; a check or
call the audits do not cover leaves registrations conditional in the
fact tier (cli/cli's commands follow calls of `heredoc` and module
interfaces); a flag definition in a helper called once is not evaluated;
a panic a caller might recover keeps what follows conditional
(xiaohongshu-mcp); the unproven-check guard is per module, not per
program; mcp-go `/v2`, urfave/cli and other Go CLI libraries are not
read; flags, arguments and input schemas are not part of the nodes. The
inferred tier is shown in evidence bands: sets with few adjudicated
claims appear as "limited evidence" or "not yet checked on real code",
apart from the fact answers.

### Corrections to the design record

- rmcp's default router changed at rmcp-macros 1.4.0, not at 1.0 (the
  Context's and Revision 1's version notes on rmcp's default router).
- The Go SDKs (go-sdk and mark3labs/mcp-go) keep the last registration
  of a duplicate tool name (the later registration replaces the earlier
  one); Revision 1's duplicate rule already says so, and the Go claim
  table's EMG-P1 states it with its source line.
- The dead arm of a declared dispatch (Decision, "a later unguarded
  duplicate is a dead arm") is reported with the shared info diagnostic
  code `cli_dispatch_dead_arm` (row EF-10 of
  `docs/contract/claims/entry-points.md`).

## Revision 5 (2026-12-13): the Python family read, inferred-only

**Status of this revision:** Proposed

Developer decision 2026-12-10: Python follows TypeScript's path from the
start. The Python family (click, typer and typer-slim, the MCP Python SDK
`mcp` 1.x `FastMCP` and 2.x `MCPServer`, fastmcp and fastmcp-slim) is
read for v0.4.1 with **no fact tier**: every `cli_command` and `mcp_tool`
record of the family and its edges are inferred, each naming EA-3 and
EA-7 (`entry.PythonStanding`) besides every assumption the pass names for
it (EA-1, EA-2, EA-5, EA-6). A Python fact tier is a backlog item, not
part of any v0.4.x release.

Why: Go converged on a fact tier because its tooling is exact and its
compiler strict; Python's module loading, packaging and launchers vary as
TypeScript's do (`.pth` files, `sitecustomize`, import hooks, editable
installs, launchers outside the closed list of console scripts, `python
-m` and `uv run`), so what runs is the source's reading only under EA-7.
The rows for library behaviour stay on the three audits (grammar, API,
runtime), which held in every review.

Rows and assumptions (the claim file
`docs/contract/claims/entry-python.md` gives each form):

- Programs: console and gui scripts of installed projects, files run as
  `__main__` (a package's `__main__.py`, a main guard in either operand
  order or as the `else` of `!=`, a PEP 723 script). Startup code before
  a registration is read in evaluation order; what the pass cannot
  decide rests on EA-3, and a startup check the accepted shapes leave
  undecided still leaves the program's handlers unproven.
- Versions from `pyproject.toml` and a fresh `uv.lock` (toolchain rows
  GPY-22..GPY-31); a range inside one behaviour line names EA-2 with the
  release read.
- Reflective forms refuse in both tiers (visible: never under EA-1),
  except three reach rows that bound what the form can reach: a
  membership test of `sys.modules`; `importlib.import_module` (and
  `import_module`, `__import__`) of a literal absolute name the resolver
  proves outside the repository and that is no admitted library, read as
  the plain import; the `__dict__` of a fresh standard-library object
  (`logging.makeLogRecord`, `logging.LogRecord`, `types.SimpleNamespace`,
  `argparse.Namespace`) built from literals. Startup reflection on targets
  the pass cannot identify moves to EA-1 instead (rows EPY-R1 to EPY-R4,
  as TypeScript's TSS-B3 and TSS-B4): reads and writes of `sys.modules`,
  meta-path finders and path hooks, `exec`/`eval` with a namespace and
  `globals()`, `vars()`, `locals()` put every record of the program on
  EA-1, unless the form provably reaches what the claims depend on (a key
  or literal naming the main module, a library's module, a module that
  binds a library object, holds a registration, handler or callback, or
  led to one by its import, or a package above one; a namespace write in
  such a module): then the program claims nothing, as before.
- The API audit's no-effect members of the read objects (a generated
  table equal to the audit) leave the claims as they are, what follows
  them conditional; typer's `Annotated[T, typer.Option(...)]`, optional
  annotations (`T | None`, `Optional[T]` with a `None` default) and exit
  callbacks (`--version`) are accepted shapes, and so are typer
  parameters annotated `pathlib.Path`, a repository Enum class of string
  members and (typer 0.19.0 and later) `typing.Literal`, and boolean
  options declared with their off switch (`--x/--no-x`, typer and click;
  rows EPY-P1 to EPY-P4).
- The inlined-helper row EPY-W1: a repository decorator of the function's
  own module written with `functools.wraps`, whose wrapper calls the
  function once with its own arguments, keeps the function's name,
  parameters and handler (the libraries read the signature through
  `__wrapped__`): plainly for `return f(*args, **kwargs)`, its `await` or
  `asyncio.run` form, under EA-5 when the wrapper runs other code around
  the call; a wrapper that does not run the function as the library calls
  it (a coroutine function under click or typer without `asyncio.run`)
  leaves the handler unproven, as a coroutine function registered
  directly does.

What is not read: other CLI libraries (argparse, Flask's `AppGroup`,
cyclopts, fire), the low-level MCP `Server`, commands or tools built in
functions no program runs, plugin entry points, commands loaded through
`importlib` by file location, decorators that wrap a handler outside row
EPY-W1 (another module's decorator, a wrapper that changes the arguments
or calls the function twice), `poetry.lock`, `pdm.lock`,
`pylock.toml` and requirement files, and launchers outside the closed
list.

Evidence bands: `PythonInferred` has a row per family (`click`, `typer`,
`mcp-python`, `fastmcp`) and set (EA-1, EA-2, EA-3, EA-5, EA-6, EA-7),
filled by the adjudication of the claims of langflow, polar, fastapi and
six further public repositories (266 claims, all correct with their
assumptions held; claim file section "Inferred tier adjudication"):
typer EA-3, EA-5, EA-6 and EA-7 and mcp-python EA-1, EA-3 and EA-7 are
`checked` (0.9); every other set, click's and fastmcp's included, stays
`unchecked` (0.3) with fewer than 5 claims; no set is withheld.

Presentation needs no new rule: Python records show under the CLI and
MCP tabs as TypeScript's do (`languages_read` names `python`, the empty
fact state of row EF-126 with the inferred count, the standing premise
EP-1 once per view, assumption chips), and the inferred-only note names
Python among the languages without a fact tier.

Performance is built in: the pass declares its view for the shared
re-index cache (ADR 0006 Revision 1), so an unchanged re-index replays
its output and leaves the files' entry payloads undecoded; the
per-program evaluator state is dropped as each program is emitted and the
per-file scope tables are built at a file's first use.

The fact tier's code stays behind a switch (`entry.SetPythonFactTier`,
off as shipped); round 0 (137 oracle-confirmed probes) runs it in a
fact-tier mode and checks as shipped that no Python record is a fact.
Options considered: a Python fact tier now (rejected for the reasons
above, as for TypeScript), and refusing the family (losing every claim
the inferred tier makes).

Review of the family: typer reads a parameter's annotation
when it builds the command, with the module's bindings after the whole
module ran (PEP 649/749 under CPython 3.14; `typing.get_type_hints`
under `from __future__ import annotations`; grammar row PYG-264), not
where the `def` runs. Two inferred claims of the review rested on the
def-time binding of a name the module bound again later (an Enum class
redefined, `Path = int`, `int = Mode`): every run of those commands
failed at the parse. The parameter shapes now leave out a typer
parameter whose annotation names a name the module binds again after
the `def` (a later binding of the module body or of the def's enclosing
record, a later `from m import *`, or a `global` declaration of the
name in any function of the file): its handler is unproven, whatever the
later value is. EA-3 needs no new text for this: the honest fix is the
row (the command builds and the parse rejects the default; no startup
code fails).
## Revision 6 (2026-12-13): the Rust family read

**Status of this revision:** Proposed

Context: Rust follows Go's path (developer decision 2026-12-10): Cargo is
one build tool, the compiler is strict, clap's derive and rmcp's macros
are declarative, and the Cargo lockfile rules (T109) already converged.
A fact tier is offered; accepted shapes cover the code before the parse.

Decision:

- Claimed (claim table `docs/contract/claims/entry-rust.md`, rows ECL-
  and EMR-): clap commands of a Parser type a binary target's walk from
  `main` parses (`parse`, `try_parse` and the `_from` forms with
  `std::env::args()`), built in clap_derive's emission order (fields,
  subcommand enums, flattened parts, variant names with heck casing,
  literal aliases and `hide`, the settings that decide `runnable`), and
  commands of a builder chain from `Command::new` that a matches call
  parses; handlers from the dispatch match on the parse's value, followed
  through one immutable binding, one hand-over to a function named once,
  and arm bindings, each closed by occurrence; rmcp tools of
  `#[tool_router]` impls, claimed per server type and only when a
  `#[tool_handler]` (or `#[tool_router(server_handler)]`) of the type
  serves the router by `Self::r()` (the rmcp-macros line's default from
  1.4.0, or an explicit `+` chain), or through a field of the server
  type (the rmcp-macros 1.0.0..1.3.0 default `self.tool_router`, or
  `router = self.f`) whose every occurrence in the type's crate is read:
  the field is not `pub`, so only that crate writes it, and each write is
  a struct-literal initialiser with a router chain (directly or through
  one router function of the type, which may remove literal names before
  returning it); a tool some initialisers do not serve is `conditional`,
  and a literal run-time removal marks `runtime_changed` (rows EMR-C1,
  EMR-U1).
- `#[tokio::main]` is audited (row ECL-A1, the tokio-macros audit, an
  internal record): at tokio-macros 2.5.0..2.7.2 its expansion moves the
  body into an async block that the new runtime blocks on, so the body
  runs once, as written; with the attribute written `tokio::main`
  through the package's own tokio dependency and only runtime keys, it
  adds no assumption. `crate = ..`, `flavor = "local"` and other
  releases keep EA-1.
- Tiers: fact where the forms are proven; inferred where the startup
  code before the parse is outside the closed list of accepted shapes
  (EA-3; calls also EA-5; macros and attribute macros other than the
  audited `#[tokio::main]` EA-1), where clap's parse-time checks guard a handler
  (EA-3), where an rmcp route's schema check may panic (EA-3, rmcp 1.8.0
  on), and where the locked release is newer than the newest admitted
  release of its major version (EA-2, read as that release; a record on
  several crates lists each). An exit, a `return` or a refused kind
  before the parse claims nothing. `RustInferred` starts unadjudicated
  (band "not yet checked on real code").
- Versions: the admitted releases of the API audit (clap 4.5.28..4.6.9
  with the clap_builder and clap_derive releases they pin, rmcp and
  rmcp-macros 1.0.0..3.11.0) under the T109 lockfile rules; vendored,
  patched and replaced library code claims nothing (stricter than the
  toolchain audit's EA-2 rows).
- The family declares both transports read; clap, clap_derive,
  clap_builder, rmcp and rmcp-macros leave the frameworks found, not
  read table (rows FN-F83..FN-F87 retired). With the Go, TypeScript,
  Python and Rust families read, no family's language is left for
  `languages_not_read`.
- The pass declares its view of the entry pass cache (the Rust facts and
  sources, the Cargo manifests, lockfiles, cargo configurations and
  toolchain files, the cargo configurations read from disk), with
  per-input-class invalidation tests. The Rust entry payload of a parsed
  file is staged with its facts (ADR 0094 Revision 2) and stays in the
  fact cache until the pass reads it, as a replayed file's does.
- The parse proof leaves out what the program does not compile: an item
  macro in test code may not define the parse function, and a build
  script's crate holding the Parser types' file is no program (the
  derive feature proof reads the program's crates; DF-7 still refuses
  the build script's own crate). A Parser enum's own `name` is the root
  command's name (ECL-R1).

Consequences: Rust repositories get CLI and MCP counts; programs that
start with `#[tokio::main]` at an audited release keep facts, but most
real programs make startup calls before the parse, so their records are
inferred under EA-3 and EA-5 until the adjudication fills the bands.

Known gaps (Rust): `started_by` for rmcp servers is not set; field
routers are read only in the forms above (a `pub` field, a `Default`
server type, a field written through a borrow or a macro is not
claimed); the derive dispatch does not follow a value
through a method of the parser type, a second binding, a reference
passed to a helper, or `try_parse()?`; builder trees built through
`let mut` and reassignment, or handed to `subcommands(..)`, are unread;
dispatch through a struct field (bat) stays unproven; a parse through
`CommandFactory::command()` changed by `mut_subcommands` and read back
with `FromArgMatches` (rtk) is not read; tokio-macros, rmcp 0.x and
clap 4.6.10's own release are read only as described; a repository
runner leaves handlers unproven.

Review of the family: six confident wrong facts, one cause
shared by five. Repository code ran at points the pass read as inert:
the drop of a value whose type has a repository `Drop` impl (`let _ =
Guard;`), the arguments of a handler call (`takes(std::process::exit(0))`,
`takes(load()?)`), the key values of clap's derive attributes (`about =
side()`, `default_value_t = side()`), the arguments of builder methods
(`.about(side())`) and the statements of a tree function; and the
`block_on` of a `#[tokio::main]` function called inside a runtime panics
before its body runs. Following the Go and TypeScript precedent (a
failing area gets accepted shapes, a closed list of simple forms that
keep their tier; anything else moves to the inferred tier under the
assumption that names what could break; a visible failure refuses in
both tiers), the startup shapes now also read:

- calls before the parse (and before the dispatch) are followed into
  repository functions: an exit or a panic in a followed body's plain
  blocks, a declared `-> !`, or such a call in turn (to a depth of four
  functions) refuses; an unconditional panic of class `panics` before the
  parse refuses as an exit does;
- the values the startup code drops: a repository `Drop` impl that is not
  proven inert puts the claims on EA-3, one that visibly fails refuses;
- the code clap runs while it builds the command (key values of the
  helper attributes of every item, field and variant of a derive tree,
  builder method arguments, the statements of a tree function): plain
  values, std's compile-time macros, clap's value macros and clap's own
  value chains keep the tier; any other call puts every record of the
  tree on EA-3 and EA-5; a visibly failing repository call refuses the
  tree; `default_value_t` of a value that is not a literal, a primitive
  constant or a `value_enum` value (its Display runs) rests on EA-3 and
  EA-5;
- a handler call proves its handler only when every argument is a plain
  value (a literal, a binding or path, a field read, a reference of one);
- ECL-A1 holds only for the outermost runtime: a `#[tokio::main]`
  function reached from code inside a runtime refuses (the walk), or
  leaves the handler unproven (the dispatch); the tokio audit records
  tokio's re-entry panic at 1.45.1, 1.50.0 and 1.54.1;
- a Parser enum as a non-`Option` subcommand field's type makes the
  command need a subcommand whatever the enum's read gives, and its own
  `name` names no command there (clap reads the field through the enum's
  Subcommand impl); the variants of an enum whose keys are not read are
  not claimed.

EA-3's Rust detail names the repository code clap runs while it builds
the command, and EA-5's the calls made there. The approved EA-3 text
("The committed program starts: its own startup code and the library's
checks at startup run without error.") covers that code only if
"startup code" is read to include what runs inside the parse call; a
wording that says so is proposed to the developer, not applied: "The
committed program starts: its own startup code (including code the
library runs while it builds the commands, such as key values and
builder arguments) and the library's checks at startup run without
error." clap's `derive` enabled only through a feature of the package
itself (`default = ["cli"]`, `cli = ["clap/derive"]`) stays refused (row
DF-D of the Cargo rules); a build without the default features does not
compile the derive, so the standing premise EP-1 would cover it, but no
Cargo row proves it yet. Round 0 has 98 probes (5 new, oracle-confirmed).
Integration of v0.4.1 (developer decision, finding RV-C1): the feature
reached from the package's own `default` feature through its `[features]`
table (clap a normal, non-optional dependency named by its key) is read
by Cargo row DF-10 under EA-7, every record of the tree inferred: a build
with `--no-default-features` is a build option the index does not read
(checked with cargo 1.97 on the new probe `RS-S default feature`: the
default build serves its commands, the build without default features
does not compile). Round 0 has 99 probes.

## Revision 7 (2026-12-20): pointer stores that hold no command (T126)

**Status:** Accepted (delegated review, 2026-12-21)

The held-out sweep of 2026-12-14 found ollama's cobra root refused as
`cli_name_dynamic`. Diagnosis: no store renames it; the module-wide
proof rule "a write on an unproven target" (A1) read thirteen `*p = v`
stores elsewhere in the module (model loaders filling tables of
anonymous structs, `new(T)` locals, a `(*cgo.Handle)(...)` conversion,
`*p = T{...}` in `UnmarshalJSON` methods) as possible writes of a whole
command, which refuses every name of the module.

- A store `*p = v` is no write of a command when `p`'s static type is
  proven a pointer to a type that holds no command by value, or the
  stored value's type is proven such a type. Go's static types make the
  first proof flow-insensitive: a local bound to `new(T)`, `&T{..}` or
  `(*T)(v)` has type `*T` for its whole scope; a range variable bound once
  over a table literal written with its type (or a local bound once to
  one) has the table's element type, and a field of an anonymous struct
  element has its declared type (the Go payload keeps those fields since
  payload version 26, extractors-70). `(*pkg.T)(v)` with `pkg` a standard
  library import is a standard library type either way (conversion or a
  call through a package variable).
- "Holds no command by value" replaces the earlier `moduleOnly` test at
  this point: a reference type (pointer, slice, map, channel, function,
  interface), a predeclared or standard library type (the standard
  library never imports cobra), or an array or struct whose every field,
  embedded or not, is such a type. A third-party library field, a type
  parameter or an anonymous struct of unknown fields may hold a command:
  the store stays a module-wide write. The earlier test checked only
  embedded fields, so a struct with a named `cobra.Command` field passed;
  it no longer does.
- Fixtures `ca17` (kept) and `ca17n` (refused) of `entry-go-closed`.

Not changed (proposed for the developer, Revision 2's decision stands):
commands listed in a range table (`for _, c := range
[]*cobra.Command{a, b}`) and compared in a `switch` stay elements of a
composite, so ollama's eleven documented subcommands are still refused
(`cli_name_dynamic`, "used where the rows cannot follow it").

## Revision 8 (2026-12-20): command tables read element by element (T126)

**Status:** Accepted (delegated review, 2026-12-21)

Revision 2 refused a command listed in a composite literal (an element
of a composite), so a range over a table of commands, the form ollama
uses for eleven documented subcommands (`for _, cmd := range
[]*cobra.Command{...}` with a `switch cmd { case runCmd: ... }` adding
usage text), refused all of them as `cli_name_dynamic`. The developer
asked for the table to be read as a class (T126 class 3b).

Decision (row ECB-K4 of the Go claim table; section "Range tables and
switches" of `docs/contract/claims/entry-go.md`):

- A range over a slice or array composite literal of `*cobra.Command`,
  declared with `:=`, whose value variable has no other binding in its
  function (nor an assignment from a function literal), is read element
  by element. The literal is evaluated once before the loop and each
  iteration binds the variable to a copy of one element: a pointer to the
  element's command (Go specification, "For statements with range
  clause"). An element is then an audited occurrence when the variable is
  itself closed (every occurrence one the closed world lists).
- A write through the variable (a field store, `AddCommand` as parent or
  child, `RemoveCommand`, `ResetCommands`, `SetHelpCommand`, `SetArgs`,
  `GroupID`, `CompletionOptions`) applies to the elements it may run for:
  every element, narrowed by each enclosing expression switch on the
  variable whose case values are proven command objects to the elements
  whose clause holds the write (the first clause with a matching case
  value in source order, else `default` wherever written, then the
  clauses a `fallthrough` passes to; Go specification, "Expression
  switches"). The loop body is not the straight-line part, so such a
  write makes the attribute unknown or the registration conditional; no
  write is claimed as made.
- The tag of an expression switch and the case values of a switch with a
  tag are comparisons (`==`), which read no field: an occurrence the
  closed world lists, as `x == y` already was. A switch on the variable
  with an initializer, or with a case value that is no proven command,
  refuses the elements.
- Anything else keeps the Revision 2 refusal: a range over a name, a call
  or `append`; an indexed element; another element type; `for k, v =
  range`; the variable bound again, addressed or copied out.
- The method calls on the variable are calls of cobra's own methods (as
  on a local bound to a command literal), so they no longer read as calls
  the pass cannot follow.
- Payload version 27 (extractors-70) keeps the occurrences of such range
  variables, marks the literal's elements (`GoEntryUse.Range`), the
  switch tag (`Tag`) and case values (`Cmp`), and records switches on a
  name (`GoEntrySwitch`).

The audit of the forms is a finite list from the Go specification at Go
1.27.5, kept 1:1 with the code (`TestGoRangeSwitchAudit`); the switch
reading is checked against the Go runtime on every shape it reads
(`TestGoSwitchRunsOracle`). Fixtures `ca18` and `ca18n` of
`entry-go-closed`; the `ranged` program of `entry-go-cobra` now claims
its two commands with `hidden_unknown` and leaves its root's `Hidden`
known (the stores through the range variable were module-wide before).

Not changed: commands registered through a non-literal table, a method
value or an address of a field through the variable (module-wide, as on
an unproven target), `AddGroup` through the variable.

## Revision 9 (2026-12-24): library fields in whole-value stores (T147)

**Status:** Accepted (delegated review, 2026-12-26; released in v0.4.3)

Revision 7 read a struct field of a third-party library type as one that
may hold a command. protoc-gen-go gives every message a field of type
`protoimpl.MessageState` and a `Reset` method that stores `*x = T{}`, so
one generated message refused every command of its program: in v0.4.2
cli/cli went from 110 commands to none and usememos/memos from 7 to none.
No fixture held a third-party library field, and Revision 7 was measured
on two repositories that do not have the form.

- A library type other than cobra's `Command` holds no command by value,
  as a struct field exactly as it already was as the pointee itself or as
  the stored value. The rule needs no look inside the library: a command
  the rows prove is a whole literal held by names only (the closed world
  refuses a copy, an address and an element of a composite), so it is
  never a part of a library value that a store could overwrite.
- A generic library type holds none when every type argument is such a
  type (`atomic.Pointer[T]`); an anonymous struct holds none when no field
  does.
- One such store costs a whole program, and the earlier programs of the
  Go sample show it is often an ordinary one (`*list = keep(*list)`,
  `*limits[k].into = n`). The static type of the pointer or of the stored
  value is therefore read from the module's own declarations, a closed
  list of forms (`pass_go_types.go`, `docs/contract/claims/entry-go.md`).
  Go fixes a variable's type where it is declared, so no assignment needs
  to be followed.
- A pointer that is the address of a name, a field or an element points
  to no proven command whatever its type, for the same reason as above. A
  function's parameter is one when every use of the function in the
  repository is a call the pass reads that passes one: a generic
  `func set[T any](p *T, v T)` has no other proof, its type being the
  caller's.
- `SetHelpCommand` on a root refused the root and with it the program,
  although row ECB-R2 only leaves out its default commands. cobra removes
  and adds the custom command when the root runs, as its last child, so it
  hides no other command. The root is kept now; a help command with a
  `GroupID` still refuses it, because a failing group check ends every
  run (fixture `ca21`).
- Unchanged: a struct with a `cobra.Command` by value at any depth, a
  pointer whose declared type is a command (a cobra method's result, a
  function's `*cobra.Command` result) and a type no declaration of the
  module states (a type assertion, a library function's result) keep the
  module-wide refusal. Fixtures of `entry-go-closed`: kept `ca19`, `ca20`;
  refused `ca17n`, `ca19n`, `ca19g`, `ca19p`, `ca19v`, `ca19b`, `ca19s`,
  `ca20n`, `ca20a`, `ca20v`.
- After an independent review: a pointer whose own address is taken is not
  read as an address; a type parameter or a function's own type never means
  the package's type of the same name; a type of another module the
  repository holds is read where it is declared; a store in such a module
  refuses the programs that reach it, when it can name a command. Known
  gap: an alias of `cobra.Command` declared outside the repository.
  Fixtures `ca22a`, `ca22p`, `ca22s`, `ca22t`, `ca22n`, `ca22g`, `ca22m`,
  `ca22x`, `ca23*`, `ca24n`, `ca25`, `ca25a` (refused) and `ca22k`,
  `ca24`, `ca25k`, `ca26` (kept). What callers pass is read with one
  worklist, each parameter once, so the cost grows with the calls and not
  with the paths through them (`TestGoStoreStepsStayLinear`).
- A refused command says which file and line decide it, and an `Execute`
  on a command the rows cannot name says so (`ca22e`).
- The rules that follow a value or a call through the module (is every use
  of a command in view, does a function run, where does a server come from)
  read each name, function or field once per question, and a program whose
  groups share subcommands is listed up to 5,000 commands with a notice
  (row EF-20): every index run ends, whatever the code's shape.
- Before each release, a script indexes pinned public repositories and
  compares commands, tools, routes, tables and links with a recorded
  table: a loss that depends on the rest of a real program does not show
  in the fixtures.
