# client-class-cases

Calls beside the ones of `client-classes`: forms whose first reading was
wrong. Rows of "Client classes and SWR fetchers (T151)" in
`docs/extract/clients.md`.

- `web/src/paths.ts`: a method that is handed whole paths;
- `web/src/defaults.ts`: constructor parameters inside an expression;
- `web/src/options.ts`, `changed.ts`: options objects with spreads, and options
  that other code writes;
- `web/src/replaced.ts`: a method that a class below declares again, and one
  that an unrelated class has too;
- `web/src/loaded.ts`, `loading.ts`: a class constructed from `import()`;
- `web/src/hooks.tsx`: middlewares and guards of `useSWR`;
- `apps/*`: one application each, with an SWR provider.

`TestClientClassCases` checks every call; `TestClientClassCasesOracle` sends
them with axios, React and SWR.
