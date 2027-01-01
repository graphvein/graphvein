# Addresses without a link that a route may still answer

Row PR-1 of docs/extract/clients.md (`TestPossibleRoutes`). Nothing needs
installing. `src` holds two Express applications and one router whose mount
path is not read; `web/calls.ts` calls them.

- A route fits the part of the address that is read: `daily` (one route),
  `session` (two), `teams` (the start of the route's path is not read either)
  and `projects` and `local` (only the start of the route's path is not read).
- No route fits: `removed`, `posted` (another method), `nothing`, and `outside`,
  which names another host.
