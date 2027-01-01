# A Next.js basePath that comes from a setting

Row NX-L4 of docs/extract/routes.md (`TestNextBaseSetting`). One project per
folder, each with the routes `/api/health` and `/api/files/[...path]`; nothing
needs installing.

- The setting is taken to be empty, so `/api/health` is linked with confidence
  0.3: `setting-alone`, `empty-default`, `undefined-default`,
  `checked-setting` (whose `.env.example` holds a path in a line that is
  commented out). There, the call with the same setting in front has the
  link it always had, and its text names the setting.
- `written-by-test` is the same: a test writes the settings object, which the
  configuration never sees. In `written-by-config` the configuration writes it:
  no link.
- A path is written, so `/shop/api/health` is linked: `path-in-file`,
  `path-default`.
- No link: `conditional`, `two-settings`, `function-value`, `set-again` (the
  value is not one setting) and `rewritten` (a rewrite takes the address first).
- Never linked: the catch-all route (named as a possible one), and an address that is longer than a route.
