# service-address-cases

Who an address of `services.folders` reaches (row SI-D5 of
`docs/contract/claims/outbound-http.md`) and when a code default is used
(rows SI-15, SI-E1, SI-E2). `base/` is a small repository: `shop/server.js`
calls `user:8080` by the default of the variable `U`, `svc/user` holds the
program, `graphvein.yaml` gives it the address. Each `*.case` file adds or
replaces files (`-- path --`) and starts with what the index must say:

- `link FILE:LINE FOLDER TEXT`: the call has a route of FOLDER, and one
  assumption contains TEXT;
- `none FILE:LINE REASON`: no link and no external system;
- `external FILE:LINE HOST`;
- `diagnostic TEXT`.
