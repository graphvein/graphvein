# Express router factories fixture (T127)

Hand-written Express code in CommonJS; no external source, nothing is
installed or executed by the tests. No inert-name mapping is needed.
`web/app.js` exports the app and the promise of its start function so an
oracle can serve it; `web/refused/app.js` exports an app and a start
function that mounts every refused call.

A function that builds a router, registers routes on it and returns it is
a router factory; a call of it is the router (`docs/extract/routes.md`,
Express "Router factories (T127)", rows EF-1..EF-5):

- F1 LibreChat's files router: `const initialize = async () => { const
  router = express.Router(); await ...; router.post(...); return router; }`
  exported in an object literal, the module object required inside the
  async start function, mounted with `app.use("/f1", await
  routes.files.initialize())`: `/f1/images`, `/f1/images/avatar`, and the
  router mounted inside the factory, `/f1/speech/tts`.
- F2 an async function declaration awaited into a const first:
  `/f2/items/{id}`.
- F3 a factory that is not async, awaited: `/f3/ping`.
- F4 a registration under an `if` in the body: `/f4/admin` conditional;
  `/f4/always` unconditional.
- F5 registrations in a callback in the body: `/f4/each` conditional (the
  other one's pattern is built at run time: `route_dynamic_pattern`).
- F6 a registration after an early `return`: `/f6/after` conditional,
  `/f6/before` unconditional.
- F7 a registration outside the body on one call's router
  (`const f7 = makeSync("f7"); f7.get("/extra", ...)`): `/f7/extra`, beside
  the body's `/f7/ping`.
- F8 one factory mounted twice: `/f8a/ping` and `/f8b/ping`; neither has
  `/extra`.

Refused (`web/refused/`), each a `route_mount_unresolved` and no path:

- R1 an async factory called without `await` (a promise).
- R2 a generator factory (a generator object).
- R3 an async generator, awaited (a generator object).
- R4 a body that does not end with a `return`.
- R5 a body returning one of two routers.
- R6 a body that replaces the router's `get`.
