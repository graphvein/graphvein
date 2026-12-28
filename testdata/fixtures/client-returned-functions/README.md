# client-returned-functions

Functions that return a function, `(base) => (path) => fetch(path)`: rows RF-1
to RF-U of "Functions that return a function" in `docs/extract/clients.md`.

- `web/src/helpers.ts`: the functions, as arrow functions, function
  declarations, a method and a class field;
- `web/src/calls.ts`: calls of the outer function alone, of both, and the forms
  that are not read;
- `server.js`: the routes.

`TestReturnedFunctionContract` (internal/index) checks every call.
