# The Prisma client of another package

Row CT-R4 of docs/extract/table-access.md (`TestPrismaPackages`). Written by
hand; nothing needs installing.

- `shared/`, `billing/`: packages with a schema that make a client.
- `web/`: imports the client of `shared` (`notes.ts`), hands it on
  (`handed.ts`: assumption TA-V6, confidence 0.6) and calls objects that are no
  client (`other.ts`, `own.ts`: nothing). `values.ts`: each way in which a value
  of `shared` is a client.
- `api/`: values of `shared` that only get a client, or have methods of the
  same names: nothing. The note about its missing schema stays, because these
  calls are not read.
- `jobs/`: imports both clients. A client that is handed on may be either:
  nothing.
