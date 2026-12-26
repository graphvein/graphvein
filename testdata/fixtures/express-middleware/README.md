# Middleware before an Express route

Fixture of rows SH-E37..SH-E43 of the
[Express route shape claim contract](../../../docs/contract/claims/route-shape-express.md):
sections in which nothing is used, the closed table of library middleware,
and repository middleware whose names and responses belong to the routes it
runs before. Every file is written for this repository.

- `src/app.js`: the application, its mounts and one router per topic.
- `src/auth.js`, `src/effects.js`: middleware exported with CommonJS.
- `src/libs.js`: one route per entry of the library table.
- `v5/src/server.js`: the forms that depend on the Express major.

`scripts/oracle/express_shape/middleware` serves it with the real packages
under Express 4.21.1 and 5.1.0.
