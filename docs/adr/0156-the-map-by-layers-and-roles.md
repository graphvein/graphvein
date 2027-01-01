# ADR 0156 - The architecture map stands in layers, by the role of each component

**Status:** Accepted (delegated review, 2027-01-01)
**Date:** 2026-12-30

## Context

The architecture map placed its cards with a general graph layout (ADR 0046,
ADR 0079). The result had no fixed reading order: an app could stand below its
database, and one more link moved every card. The card's kind came from what was
found in the code, so a component with one outgoing HTTP call was a "client",
although it was a library or a build tool. A procedure declared in a shared
package belonged to that package, not to the server that handles it. A project
of several repositories had one map per member and none of the whole.

## Options considered

**Where a card stands.**
1. The general layout, tuned. Seven attempts per map were already compared;
   positions still changed with every new link.
2. Fixed layers from top to bottom (chosen): apps, client packages, backend,
   packages, databases and queues, external systems, command-line programs and
   infrastructure, native modules, tooling. Rows inside the backend follow the
   order of the calls.

**What a component is.**
1. The kinds found in its code, as before. They say what it holds, not what it
   is.
2. Folder names. Names are used differently in every repository.
3. A role from what the component starts, deploys, handles and declares, in one
   ordered table (chosen, rows CR). Each role carries its facts. Without a fact
   the role is not known, and one outgoing call never makes a client.

**A repository with one component.**
1. One card. It says nothing.
2. Its folders with the stored calls between them (chosen, row CL-F). A link
   against the main direction is drawn as a reverse dependency.

**A project.**
1. The members side by side, each with its own map. Shared databases stand
   several times.
2. One answer for all members in one set of layers (chosen, rows PW). A shared
   service stands once only where a file proves it; the same name in two
   repositories stays two.

## Decision

- **A role is inferred unless a proof holds.** The rows CR say what a component
  most likely is; the list below says when that is a fact. It is closed, and the
  same in the server and in the contract. Everything else, a published package,
  a declared dependency, a container, an installed command, a page or the name of
  a folder, makes an inferred role with its assumption, or none.
- A role rests on something found, never on something missing. Each sentence of
  the evidence says one thing that was found.
- A command starts a program only in an accepted shape: a runtime with a file, a
  framework's own command, or a program the component installs. A list of tools
  that start nothing was tried first and never ended.
- The server gives each component a `role`, a `layer` and the evidence, and the
  map, the MCP `overview` tool, the exports and the pages use the same words.
- A procedure counts for the component of its handler. A link to it carries the
  handler's assumptions.
- Databases, queues and gateways that a Compose file starts from an image are
  cards of their own. `depends_on` and declared packages are declared
  dependencies: dotted lines without a count, never calls.
- `GET /api/v0/project/architecture` answers for a whole project.
- The map uses its own fixed layout. A card moves for no selection, zoom or
  panel. The general layout stays only for a chain of functions.
- The extractor keeps the commands that start a component. Values of environment
  variables are left out and credentials are masked.

### The proofs

| Role | A fact only when |
|---|---|
| Desktop app | `tauri.conf.json` with the Rust program beside it; or the start command runs Electron and the file it starts is stored outside folders of examples |
| Mobile app | the Android application plugin; or the start command is Expo's or React Native's own |
| Web app | the start command is a page framework's own command, the framework is declared, the component creates no server of its own, and nobody declares it |
| Website | the start command is the site generator's own |
| Server | stored routes, procedures or a gRPC service in production code outside folders of tests, tools, examples, fixtures and plugins; the component's own program starts to listen, not on the same machine only; and it installs and defines no command, holds one program at most and offers no code; a manifest or a Compose service covers it |
| CLI | the code defines commands (stored `cli_command`) and nothing in the component serves requests |
| Package | another component imports or calls its code (a stored link), its manifest offers that code or the other one declares it, and it has no program, no start command and no container |
| Tests | every file but the manifests is test code |
| Tooling | the top folder: a workspace file lists its packages, it holds no program code of its own, it can't be imported and nobody declares it |
| Worker | a Wrangler file with `main` and no page folder |
| Database | the image itself is started, without an `ENTRYPOINT`, `CMD` or `command` of its own; a gateway by the same proof |
| Queue | the image itself is started, without an `ENTRYPOINT`, `CMD` or `command` of its own; a gateway by the same proof |
| Infrastructure | a file of the tool itself (`cdk.json`, `Pulumi.yaml`, `alchemy.run.ts`, or Terraform files only) and no other program |

No proof counts for a component below a folder of examples or of copies for others
(`examples`, `templates`, `starters`, ...). It is an inferred "Example", unless
something outside that folder starts, deploys, imports or declares it; then the
other rows decide, and the role is inferred too.

## Consequences

- The kinds stay in the answer for readers that use them.
- Roles rest on closed lists of frameworks, tools and images. A program that is
  in no list and has no route, port or page is an inferred "Service".
- A store indexed before this version has no start commands. No row reads that
  as a fact: a component that nothing else explains is "Role not known", and
  the map says once to index again.
- Better rows alone did not make the roles reliable. On eight repositories nobody
  had read before, 16 of 125 components got a wrong role stated as a fact; after
  the rows were rewritten, 10 of 97 on eight others. A heuristic stays one, so it
  no longer speaks as a fact.
- Most roles are inferred now. The map shows a muted mark on a card or an entry,
  one mark at the title of a layer whose roles are all inferred, and one number in
  the bar with the explanation. The component's own details have the assumption.
