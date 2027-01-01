# route-shape-fastapi-scopes fixture

Row SH-F33 of `docs/contract/claims/route-shape-fastapi.md`: the scopes that
`Security(..., scopes=[...])` asks for, in a parameter, below a dependency and
in a `dependencies=` list of a route or a router. `/named`, `/unpacked` and
`/bearer` have scopes that are not stated.

The golden is `route-shape-fastapi-scopes.golden.json`.
`scripts/oracle/fastapi_shape.sh` compares the routes with FastAPI's spec. No
ignore files or renamed ignored paths are needed.
