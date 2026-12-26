# client-handed-paths

A path that one function hands to another, which sends the request. Rows HP-1
to HP-U of "Paths handed to a function, a hook or a component" in
`docs/extract/clients.md`.

- `web/src/request.ts`: functions that are handed a path;
- `web/src/fields.tsx`: hooks and components that are handed one;
- `web/src/kept.ts`: objects that other names write or only read, and forms
  that are easily read wrong;
- `web/src/bound.ts`: names of a constant pattern, a `var`, a function and a
  base address that code writes again;
- `web/src/refused.ts`: forms whose path is not the caller's as written;
- `web/src/calls.ts`, `pages.tsx`: the callers.

`TestHandedPathContract` checks every call; `TestHandedPathOracle` sends them
with axios, React and SWR.
