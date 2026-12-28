# login-checks

Fixture of the login check claim contract
(`docs/contract/claims/login-checks.md`): one small app per framework. The
first part of every route's path says what a request without a login gets, and
so the state the route must have: `/seen/...`, `/none/...` or `/unknown/...`.
`TestLoginCheckFixture` compares each stored state with its path and the whole
answer with `login-checks.golden.json`.

- `ginapp/`: a check, an optional check that answers 401 to a wrong key only,
  one factory with two meanings, a check that asks for what an earlier step
  stored, a machine's secret, a CSRF check, a condition and a check after a
  write.
- `chiapp/`: middleware of the form `func(http.Handler) http.Handler`, a
  router under a prefix that is not read, a check under a condition.
- `express/`: `next(err)`, an error class with a status, an optional check, a
  configured key beside a session, a
  callback of `jsonwebtoken`, the login route itself.
- `nextapp/`: a helper called first in the handler, the same helper turned off
  by an argument, a session read without a refusal, a check after a write, a middleware file that
  leaves the API out.
- `nextreturn/`: helpers that give their refusal back to the route, in each form,
  a token that is decrypted before it is tested, and routes that look alike and
  let a visitor through: a refusal nobody returns, `null` compared with `false`,
  a `Response` that is no `NextResponse`, an object that is changed on the way.
- `goreturn/`, `pyreturn/`: the same in Go and Python, with a pointer, a map and a
  dictionary that a called function changes.
- `nextlate/`: a middleware file that makes the answer that lets a request on before
  it looks for the login. `nextpages/`: a helper that answers itself, behind an
  Express middleware that is called by hand.
- `trpcfront/`: tRPC behind code that is not read, with a context made from the header
  alone and one that holds a user an earlier step may have stored.
- `nextglobal/`: an object of better-auth in a global variable that one place sets,
  that two set, and that is handed to a function which changes it.
- `pyapp/`: a scheme used by a dependency, an optional scheme, a scheme that
  nobody tests, a dependency factory, a global middleware.
  `classes.py` has class-based routes and a router with its own class, with the
  forms that must stay not known.
- `asgiapp/`, `asgiraw/`: a plain ASGI middleware that refuses by a header it
  asks for, and one that goes through the raw headers.
- `echoapp/`: `Use` before and after a route, on a group and under a condition,
  an error with and without a status, `BasicAuth` and `KeyAuth`.
- `pyforms/`: errors that a base class catches, calls of code that is not read,
  a token that is only logged, a dependency the program replaces.
- `pytwo/`: several applications in one folder: a middleware counts for its own
  application and those mounted into it.
- `pyhub/`, `expresshub/`: checks that ask another service.
- `expressall/`: `catch` and `then`, a guard registered with `app.all`, routers
  that share a path, `app.param`, a router handed to a function.
- `nextedge/`, `nextmaybe/`: a middleware file whose matcher takes every route,
  and one that a header can switch off.
- `muxapp/`: wrappers around a mux that is mounted elsewhere, an answer built in
  steps, a mux that is handed out beside its wrapper, a check for some methods.
- `rustapp/`: an extractor whose rejection answers 401 through its error type, an
  optional one, `Option<T>`, a middleware function, a check in the handler.

No file here is an ignore file or an ignored path.
