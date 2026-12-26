# client-page-addresses

Calls for the rows of "Page addresses, build constants, class fields and
interceptor writes (T137)" in `docs/extract/clients.md`. Five frontends of one
Express server:

- `web`: a Vite page with `<base href="/shop/">`, constants from `define`,
  joined segments and axios interceptors;
- `ng`: Angular services whose addresses are class fields; `angular.json`
  names the page and a constant;
- `old`: a webpack configuration with `DefinePlugin`;
- `two`: a package with two pages, so none is the calling code's page;
- `bare`: a package whose page has no `<base>`.

`TestPageAddressContract` checks every call against its row;
`TestPageAddressOracle` builds `web`, `ng` and `old` with the real bundlers and
compares what the code sends.
