# A description whose one match is a route for every method (row OA-R1)

`server.js` answers every method on `/metrics` (`app.all`) and `GET /orders`.
`engine/openapi.json` describes another program; only its `PUT /metrics`
and `GET /metrics` match, both that one route: no link. `docs/shop.json` describes this server: its `GET /orders`
matches too, so its `GET /metrics` keeps the link to the route for every
method.
`partner/openapi.json` matches only a route of `tests/stub.js`: no link, and
the operation stays test only.
