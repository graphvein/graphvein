# client-classes

Calls for the rows of "Client classes and SWR fetchers (T151)" in
`docs/extract/clients.md`. One frontend (`web`) of an Express server
(`server.js`):

- `field.ts`: axios clients held in class fields;
- `methods.ts`: methods that hand their address to the client, and options
  from constants;
- `inherited.ts`: a fetch client below which other classes stand;
- `hooks.tsx`: `useSWR` calls, one component each, with their fetchers in
  `fetcher.ts`, in place, or from the provider in `App.tsx`;
- `calls.ts`: the calls by name, for the oracle.

`TestClientClassContract` checks every call against its row;
`TestClientClassOracle` runs the fixture with axios, React and SWR and compares
what the code sends.
