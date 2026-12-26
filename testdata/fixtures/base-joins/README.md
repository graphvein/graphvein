# Bases that end in a slash

Row OB-A11 of the outbound HTTP contract. Compose gives every caller
`BILLING_URL=http://billing:8080/` (and `API_URL=http://billing:8080/api/`,
`GATEWAY_URL=http://gateway/`). Text put side by side sends `//charge`, so
the call is unplaced (`path_double_slash`); a library that joins the two
itself sends `/charge`, so the call links. `internal/index/base_joins_test.go`
checks every call against `base-joins.golden.json`.

`page` runs in a browser: `axios.create({ baseURL: "." })` and
`fetch("./api/refund")` name paths below the page, read as `charge` and
`api/refund` would be; `../charge` stays unplaced.
