# How a Next.js configuration is reached

Rows NX-P2 and assumption NX-V4 of docs/extract/routes.md
(`TestNextConfigForms`). One project per folder, each with one route file
`pages/api/health.ts`; nothing needs installing.

- Read to the object: `sentry-name-options`, `sentry-options`,
  `sentry-require`, `name-call`, `plugin-options`.
- Not read, so the base path is unknown and the default page extensions are
  an assumption: `options-first`, `two-configs`, `unknown-options` and
  `own-sentry` (nothing shows which argument is the configuration),
  `function-config`, `changed`.
- A setting that the file names outside the object, or that the object does not
  give a text, so it is not read: `own-plugin`, `own-plugin-writes`,
  `options-written`, `other-name`, `merged`, `export-written`, `computed-key`,
  `getter`, `from-environment`. `other-text` names it in a comment, a list and
  another key's text only: absent.
- `call.ts` in `function-config` links with confidence 0.3 (NX-V4), the one in
  `sentry-options` with 0.9.
- No route: `extensions-named` sets `pageExtensions` to a value that is not
  read, and the plugin of `extensions-own-plugin` sets it.
