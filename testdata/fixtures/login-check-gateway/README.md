# login-check-gateway

An nginx in front of two services (row LC-42 of
`docs/contract/claims/login-checks.md`). Each route of `orders` stands behind one
location of `edge/nginx.conf`: with `auth_request`, with `auth_basic`, without a
login check, and with the forms that stay not known (an `error_page` for the
refusal, a login of the gateway itself, a route without a login check that is
asked, `satisfy any`). `TestLoginBehindNginx` compares the sentences in front of
each route with `login-check-gateway.golden.json`; the state of the routes never
changes.
