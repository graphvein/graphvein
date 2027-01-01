# login-check-awaits

Fixture of rows LC-51 and LC-52 of `docs/contract/claims/login-checks.md`: login
checks that are not awaited, and errors that `finally` or a deferred function
takes. `answers.json` holds what each route answers without a login, by a run of the
program with express 5.1.0, @trpc/server 11.4.3, fastapi 0.115.12 and Go 1.27
(`/f6` of `go` by reading: the goroutine and the route race). `TestLoginAwaits`
compares the states with it: no route that answers 200 is "seen", none that answers
401 is "none seen".

- `x1`, `x3`, `p1`, `p2`, `q1`: further forms for Express, FastAPI and tRPC, with stored
  answers; 0 stands for a request that got none.
- `callbacks`, `callbackspy`, `callbacksgo`: checks inside a callback that code which is
  not read runs (a transaction, a trace, a retry), judged by reading.
- `n1`, `n2`, `n3`: Next.js route handlers, judged by reading: a name that ends in `y`
  needs a login. `i2n` reads `cookies()` without waiting: Next.js 15 still allows that,
  so it refuses too.
- `express/`: `a` a call that throws, `b` a value, `c` `then`, `catch` and
  `Promise`, `d` a helper that answers itself, `e` `finally`.
- `trpc/`, `python/`, `go/`: the same forms there.
