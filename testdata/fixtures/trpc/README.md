# trpc fixture (ADR 0104)

Projects that use tRPC in every form of the claim contract
(`docs/extract/trpc.md`). `TestTRPCFixture` checks that every row is reached;
`TestTRPCOracle` runs the projects with the real packages. No file needs an
inert name.

- `app/`: tRPC 11.32. Routers written in place, imported, merged, mounted
  twice, loaded lazily and returned by a function; every client form (hooks,
  utils, options, the vanilla client, server helpers, callers), and calls
  with a wrong type, a missing path, a computed path and an unknown router.
  A wrong hook call carries `@ts-expect-error`, so the compiler confirms it.
- `edge/`: refusals (spreads, computed keys, unread values, a builder that is
  not followed) and routers tRPC itself refuses (repeated paths, reserved
  keys, the path separator).
- `forms/`: tRPC 11.36 with the version in a Bun lockfile: builders behind a
  condition and in an object, a router named by the return type of a function
  or by `routerType`, a lazy router in a lazy router, a package exported again,
  and the refusals of each.
- `old/`: tRPC 11.10, which drops a lazy router below another router.
- `v10/`: tRPC 10.45, which accepts no plain object as a level.
- `prerelease/`: a prerelease of tRPC 11 (assumption `trpc_version`).
- `declared/`: a workspace whose client imports the router type from a
  declaration file that only a build writes (assumption
  `trpc_declaration_output`).
