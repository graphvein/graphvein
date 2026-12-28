# Functions a user can declare (ADR 0136)

Synthetic TypeScript for the questions about a project's own request functions
(rows HR-24 to HR-26 and HR-48 to HR-50 of
docs/contract/claims/help-read-more.md). `TestQuestionsHelpers`
(internal/server) indexes a copy, reads the questions and the list of
functions, answers them and indexes again.

- `web/http.ts`: `get` hands its argument to `request`, which builds the
  address with a package: the question is about `get`, the exported one.
  `load` puts `/api/v1` in front of a path a package cleans: the text is
  suggested. `idle` is called without a path: no question. `version`
  and `again` return the function that is given the path: neither a question nor
  in the list.
- `web/useQuery.ts`: a default export whose request goes through a context: no
  question can start from it, the list has it.
- `web/Field.tsx`: a component with the path in an attribute.
- `web/pages.tsx`: the callers.
- `backend.ts`: the routes the declared calls link to.
