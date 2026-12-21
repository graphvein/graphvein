# FastAPI registrations inside functions fixture (T127)

Hand-written FastAPI code; nothing is installed or executed by the tests.
No inert-name mapping is needed. Rows FP-1..FP-3 of
`docs/extract/routes.md` ("Registrations inside functions and websocket
routes (T127)"):

- P1 `setup(app)` at module level, the helper's only bound call: `GET
  /helper` composes on `app` (unconditional); `GET /debug`, under an `if`
  in the helper's body, is conditional.
- P2 `setup_twice` bound by two calls: `route_registration_unread` ("2
  calls bind it").
- P3 `never`, no call: `route_registration_unread` ("no call binds it").
- P4 a receiver bound to another call's result: `route_registration_unread`
  ("not a read FastAPI app or router").
- P5 `@router.websocket` and `app.add_api_websocket_route`:
  `route_registration_unread` (a websocket route).
- P6 `add_extra(inner)` in `start()`, started by `served = start()` (row
  FS-3): `POST /extra` composes on `inner` (unconditional).
