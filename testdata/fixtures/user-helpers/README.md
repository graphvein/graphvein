# Declared helpers fixture (ADR 0136)

Synthetic TypeScript for rows UD-I5, UD-P1, UD-P2, UD-E1 and UD-E2 of the
user-declared wrapper claim contract (docs/extract/clients.md).
`TestUserHelpers` (internal/index) checks each call of `web/calls.tsx` by its
line, the diagnostics and the golden `../user-helpers.golden.json`.

- `backend.ts`: Express routes under `/t163`, a segment no other fixture has.
- `web/api.ts`: `useQueryApi` unpacks its options in the parameter list and
  keeps them in `useMemo`; `call` takes the path from the rest of its pattern;
  `useOpen` has two arguments and no text in front; `rewriting` writes the name
  it unpacks and `other` has no such property (both refused).
- `web/usePages.ts`: a default export around `useSWRInfinite`.
- `web/Field.tsx`: components with the path in an attribute; `Plain` takes none
  (refused); `Kept`, a `memo` of another component, is not found.
- `web/calls.tsx`: the callers, among them those whose path is not read behind
  a text: a name, a base address, a whole address, a path that holds the text
  already, an empty one, none.
- `graphvein.yaml`: the declarations and two invalid entries.
