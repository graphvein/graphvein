# Addresses read from an object of settings

Rows ES-1 to ES-3 and ES-D of docs/extract/clients.md (`TestSettingsObjects`).
Written by hand; nothing needs installing. Every call in `src/calls.ts` whose
path starts with `es` is read and linked to the one route of `server.ts`; those
that start with `no-` have an address that is not read.

- `src/env.ts`: objects made by `createEnv` of `@t3-oss/env-core` and
  `@t3-oss/env-nextjs`.
- `src/own.ts`: a function of the project's own with that name.
