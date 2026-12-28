# tRPC oracle

`oracle.cjs` runs one project of `testdata/fixtures/trpc` with a real tRPC
release and writes what the runtime and the TypeScript compiler say: the
procedures each router registers with their types, the errors tRPC throws,
the paths and types each exported function really requests (a terminating link
records them instead of sending, and every procedure a caller runs records
itself), and the compiler's errors. `TestTRPCOracle` (`internal/index`)
compares it with the reader. It runs our fixtures only, never the code of
another repository.

Install four releases outside the repository (every package MIT, TypeScript
Apache-2.0), then name the folder:

```bash
mkdir -p "$SCRATCH/trpc" && cd "$SCRATCH/trpc"
install() { mkdir -p "$1"; (cd "$1" && echo '{"private":true}' > package.json && shift && npm install --ignore-scripts --no-package-lock --no-audit --no-fund "$@"); }
install v11 @trpc/{server,client,react-query,next,tanstack-react-query}@11.32.2 typescript@5.9.3 @tanstack/react-query@5.108.7 react@19.2.9 react-dom@19.2.9 @types/react@19.2.0 next@15.5.4
install v1136 @trpc/{server,client,react-query,next,tanstack-react-query}@11.36.14 typescript@5.9.3 @tanstack/react-query@5.108.7 react@19.2.9 react-dom@19.2.9 @types/react@19.2.0 next@15.5.4
install v1110 @trpc/{server,client,react-query,next,tanstack-react-query}@11.10.0 typescript@5.9.3 @tanstack/react-query@5.108.7 react@19.2.9 react-dom@19.2.9 @types/react@19.2.0 next@15.5.4
install v10 @trpc/{server,client,react-query,next}@10.45.4 typescript@5.9.3 @tanstack/react-query@4.36.1 react@18.3.1 react-dom@18.3.1 @types/react@18.3.12 next@14.2.33
cd - && GRAPHVEIN_TRPC_ORACLE="$SCRATCH/trpc" go test ./internal/index -run TestTRPCOracle -v
```

`GRAPHVEIN_NODE` names another Node.js than the one on `PATH`.
