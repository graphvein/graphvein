# Express apps and routers made by the project's own functions

Rows CJ-E5, CJ-E6 and EF-1 to EF-5 of docs/extract/routes.md
(`TestExpressOwnFactories`). Every folder is a program of its own, written by
hand; no test installs or runs anything.

- `wrapper/`: the project's own `express()` and `express.Router()`, functions
  given straight to `module.exports`, called by functions that are factories
  themselves. `late.js` is mounted by a method of the project's own: no path.
- `twice/`: a factory called by two programs. `/a` is only in `a.js`, `/b` only
  in `b.js`, `/both` in both.
- `nested/`: a factory that calls a factory that calls a factory; what is
  registered on one call's router holds for that one only.
- `unread-mount/`: an app of a factory below `vhost`: no path.
- `inline/`: `require('express')()` and `require('express').Router()`.
- `login/`: the factory's body checks the login; routes added to its app are
  never "none seen".
- `by-path/`: three calls of one function, one of them mounted below a login
  check: each path of the route has its own login state (row LC-53).
- `one-app/`: a function that hands out one app of its module.
- `checks/`: two tests call the factory, the program mounts it in a form that is
  not read: the program's route gets no path from the tests.
- `members/`: a member written onto the function.
