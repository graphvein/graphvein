# express-unread-mounts

Fixture of row EX-R1 (`docs/extract/routes.md`): which Express apps are served at
their own root. Every folder is a program of its own with the route
`DELETE /db`; `TestExpressUnreadMounts` checks its paths and login check, and
`express-unread-mounts.golden.json` holds both.

- `read`: the app is mounted with `use`, below a login check: `/admin/db`. The check
  counts for that mount only, because the app may be served on its own too: not known.
- `inline-require`, `exported-function`: the app is mounted with `use` as the call of
  the function its module exports: `/admin/db`, none seen.
- `own-method`, `vhost`, `login-above`, `list`, `dynamic-import`: the app is mounted in a form that is not read. The
  route has no path and its login check is not known. In `login-above` every
  request is refused without a login before it gets there.
- `unread-prefix`: mounted at a path that is not read, below a login check.
- `given-mounted`, `given-both`: a function of the program mounts the app, or hands it on
  to code that may.
- `computed-folder`, `computed-template`, `computed-join`, `computed-name`: the module's
  path is put together, below a login check: no path, not known.
- `start-*`: a function, a package or a loop over a list only starts the app: `/db`.
- `serverless`, `server-file`, `setup-call`, `lone`, `late-start`: the app is served at its root,
  or nothing mounts it: `/db`, none seen.

No file here is an ignore file or an ignored path.
