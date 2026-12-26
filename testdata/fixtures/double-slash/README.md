# Calls sent with `//`

Row CR-45 of the "couldn't read" contract and row OB-A10 of the outbound
HTTP contract. `caller` is a Compose service that calls three others with
paths that hold `//` or a dot segment; no call is linked. The page names
the route a call misses only where the audited frameworks agree (ADR 0123):

| Call | Route named |
|---|---|
| `//charge` to Express | `POST /charge` |
| `//users/7` to FastAPI | `GET /users/{user_id}` |
| `/api//refunds` to Express | none: Express 4 answers it, Express 5 does not |
| `//acme/plans` to Express | none: the route starts with a parameter |
| `//nothing` to Express | none: no such route |
| `//stock` to chi | none: a chi option can clean the path |
| `//api/../charge` to Express | none: the path also holds a dot segment |
