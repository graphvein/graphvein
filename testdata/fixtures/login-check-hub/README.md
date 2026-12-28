# login-check-hub

An orchestrator that calls two services which never call each other. It is the
smallest case of a login check that asks another service (row LC-29 of
`docs/contract/claims/login-checks.md`): `/b-remote` asks `users` and refuses
unless it answers 200, `/c-remote-guarded` tests for a token before it asks,
`/d-open` calls `orders` without a login check. Only `orchestrator` publishes a
port. `TestLoginHub` compares the answer of the API with
`login-check-hub.golden.json`.
