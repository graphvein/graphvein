# login-check-refusals

Second fixture of the login check claim contract
(`docs/contract/claims/login-checks.md`, rows LC-47 to LC-50), in the form of
`login-checks`: the path of a route or procedure says the state it must have.
`TestLoginRefusalFixture` checks it and `login-check-refusals.golden.json`.

- `trpcways/`: helpers that get the builder of a procedure and its function from
  their caller, a helper that looks for the login itself, one line that makes a
  procedure for users and an open one, a builder chosen by a condition.
- `trpctrace/`: middleware that reads the login for a label and passes every
  request on, and an error that a function without parameters makes.
- `rustown/`: an error that answers through a method of its own, a method and
  functions of code that is not in the repository, headers that such code gets.
- `rusttwice/`, `gotwice/`: a function that makes a router, called twice; what one
  caller adds is not on the other's router.
- `echoown/`, `ginown/`, `httpown/`, `chirender/`: answers and errors made by a
  package outside the repository, an error handed to gin, the status that
  go-chi/render keeps.
- `expressown/`, `nextown/`, `pyown/`: the same, a constant answer, and the headers
  of the request in the hands of code that is not read.

The package `example.com/other/problems` and the others that are imported and not
listed do not exist. No file here is an ignore file or an ignored path.
