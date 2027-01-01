# Modules that write their exports in a function that runs at once

Row CJ-E7 of docs/extract/routes.md (`TestExpressModuleBodies`). Each folder is a
small Express program, written by hand; nothing needs installing. `answers.json`
lists the fixed GET paths that Node 24 with Express 4.21.1 or 5.1.0 answers (both
the same).

- Read: `call-inside`, `call-outside`, `arrow`, `not`, `void`, `named`, `async`
  (what stands before the first `await`), `own-arguments`, `module-argument`,
  `member`, `object`, `factory`, `chain`, `whole-program`, `apps`,
  `same-name-outside`.
- Not read, so no path: a parameter or a variable that hides the module's own object
  (`other-exports`, `other-module`, `other-require`), a write under a condition or
  after one that may return or wait (`under-if`, `after-return`, `after-await`),
  writes in two functions (`two-functions`), a function that is called later
  (`later-call`), `.call(this)` (`called-with-this`), the module handed on
  (`handed-on`). What Express answers there is in
  `../express-module-bodies.golden.json`.
- `callers/`: calls through such exports and through a `require` in such a function.
