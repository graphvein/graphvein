# Express forms oracle

    bash scripts/oracle/express_shape/forms/run.sh --scratch DIR [--graphvein BINARY] [--random COUNT] [--seed SEED]

Checks rows SH-E23..SH-E51 and SH-V1 of
`docs/contract/claims/route-shape-express.md` on
`testdata/fixtures/express-forms`. Opt-in, never run by CI, writes only
under `--scratch`. It indexes the roots of the fixture, serves each
route under Express 4.21.1 and 5.1.0 (the pinned packages of
`../middleware`) and sends it eight requests: with and without query names,
a header, a cookie, a body and an API key.

- Every response stored for a route must be observed with its status,
  content type and body fields; one of a middleware that may not run only
  when its status is seen.
- A section stored as `none_found` or `provably_none` must not come back in
  an answer: the handlers answer with what they read.

Then `random.cjs` writes 750 middleware from a seed (branches, loops, `try`,
`switch`, callbacks and `await` around `next`, a status, a Content-Type and
sends), half of them through a wrapper, each before a handler without and
with a status. `random-check.cjs` requests every route: an answer with the
handler's body must have a status and content type shown for the handler.
Routes whose handler never answers are counted, not refused.

Not checked: middleware that answers after `next()` is seen only on the
route whose handler answers late. Under Express 5 the two applications with
an unnamed `*` do not load and two handlers use a removed API; they are
skipped and counted. `express-unlisted.js` stands for a package that leaves
the response as it is: a claim under SH-V1 is checked under that assumption.
