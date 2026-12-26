# Express forms

Fixture of rows SH-E23..SH-E51 and SH-V1 of the
[Express route shape claim contract](../../../docs/contract/claims/route-shape-express.md):
one form per route, 695 routes. Every file is written for this repository.
`express-forms.golden.json` holds one line per route.

- `main/src/reads.js`, `helpers.js`, `wrap.js`, `ctrl.js`: ways a handler
  reads the request, and answers with what it read.
- `main/src/mw.js`, `mwh.js`: middleware, each before three handlers:
  `sync` answers at once, `late` after 60 ms, `st` with a status of its own.
- `main/src/mount/`: how middleware is registered, one application per file.
- `main/src/library.js`: library middleware with options that end or change
  a request.
- `main/src/assumed.js`: middleware of a package outside the repository
  (`express-unlisted`, a stand-in the oracle provides).
- `main/src/bodies.js`: bodies from a const and from a string.
- `main/src/factories.js`, `factory.js`: handlers a factory makes.
- `main/src/wrappers.js`, `wrapper.js` (row SH-E51): wrappers around a
  handler or a middleware, accepted and refused.
- `main/src/begun.js`, `old.js`: a response written in parts, a status set
  in another form, and the forms Express 4 reads a status from.
- `main/src/thisparam.ts`: TypeScript's `this` parameter.
- `tested/` (row SH-E42): sends under a test of the request's method, address
  or path parameters; `main/src/rewritten.js`: the same where the repository
  writes `req.url`.
- `spec/` (row DA-E7): an app and a router, with tests that register on them.
- `replacer/`, `onepatched/`: an app with a `json replacer`, and one patched
  app beside another that is not.
- `patched/`: applications whose response the code patches; `called/`: an
  application a function calls itself. Both concern every route of a
  repository, so each is a root of its own.
- `built/`: handlers and middleware of a workspace package whose build
  output is not in the checkout. The oracle provides the entry its build
  would write.

`scripts/oracle/express_shape/forms` serves it under Express 4.21.1 and
5.1.0.
