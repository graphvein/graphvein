# ADR 0116 - The service of a route

**Status:** Accepted (delegated review, 2026-12-26; released in v0.4.3)
**Date:** 2026-12-23

## Context

A repository of several services lists all its routes in one place. In a
shop of three Node services, `GET /health` appears three times, the
generated OpenAPI document has no operation for it (one document cannot
hold a path twice, and Graphvein never picks one), and "try it" has one
address for services that listen on three. The identity layer (ADR 0107)
already stores which folder each Compose service is built from.

## Options considered

What names a service:

- **The folder's name or its manifest's name.** Always available, and
  often right, but nothing says that a folder is deployed as a service or
  under that name. Rejected as a fact; offered as an answer when the user
  names a service.
- **The build folder of a Compose service** (selected). Stored, with file
  and line. Services sharing a build context are told apart by their
  Dockerfiles' folders, under the assumption the identity layer already
  names (SI-V7).
- **Kubernetes manifests and workspace manifests.** A Kubernetes Service
  names no folder without a chain through images. Left for a follow-up.
- **A statement by the user** (selected, as an addition): `services.folders`
  in `graphvein.yaml`.

Where a build folder does not decide: two names for one folder, or a
service built from the repository root (every file is in its build
context, which does not say that it runs them). Picking the first name, or
giving the root's service every remaining file, would be a confident
guess. Both read "service not known".

What an address belongs to:

- **The service's name.** Short to write, but a name moves: a Compose
  service added later, or a declaration given to another folder, takes the
  name, and with it the address, the configured secret and "don't ask
  again". A review showed a DELETE of one service sent to the other's
  address with its secret. Rejected.
- **The reference and the folders** (selected): `compose:cart@cart`. Longer
  in the file, and an address must be confirmed again when the service is
  renamed, moved or gets a folder; the page offers that with one click.

The documents:

- **One merged document with a prefix per service.** Complete to look at,
  but the prefix is invented: clients of the services do not use it.
  Rejected.
- **One document per service, and per folder whose service is not known**
  (selected), and a `.zip` of them for a download of everything.

The addresses:

- **One selected address per service in the page.** Then the page decides
  where a request goes. Rejected: the server derives the service from the
  stored route.
- **An address per service on one environment** (`base_urls`, as the
  project manifest has per member; selected). Auth for the whole
  environment beside it would send one service's credential to the
  others, so with `base_urls` it is given per service (`auths`).

Where the rule lives: in each view (four rules that would drift), stored at
index time (a re-index for each new name, and a contract change), or **one
function over the stored records, at request time** (selected).

## Decision

1. `internal/routeservice` answers the service of a file, under the claim
   contract [route services](../contract/claims/route-services.md). The API
   list, the Explorer, the documents, try-it, Couldn't read, Changes and
   the MCP tools use it; no view has a rule of its own.
2. Names, the column and the filter appear only when two or more known
   services own listed routes. Otherwise nothing changes, bytes of the
   document included.
3. A route whose service is not known is listed on its own, by its
   application folder, always labelled as a folder. Equal routes inside one
   folder stay a conflict, with their places.
4. `graphvein openapi --service` and `--out-dir`, and `service=` and
   `bundle=zip` of `GET /api/v0/openapi`, write one document per service
   (rows OG-53..OG-55).
5. Try-it takes the address and the auth of the route's service (rows
   TI-49..TI-56, see the revision of [ADR 0081](0081-openapi-explorer-try-it.md)).
6. The chosen service is one choice for the API list, the Explorer,
   Couldn't read and Changes, kept for the browser tab and written in the
   page's address. The Architecture and Schema sections do not use it.
   While it is chosen the API summary shows its routes only: the linked
   percentage and the unmatched calls are the whole repository's (a call no
   route matches has no known service).
7. "Name this service" writes `services.folders` through the Settings edit
   of `graphvein.yaml`, after a preview of the routes that move. The entry
   records what was chosen (`compose:<service>`,
   `kubernetes:<namespace>/<name>`, the references of
   `clients.service_bases`, or a free name). It is read at request time.
   A name creates and changes no link; the addresses an entry may list do,
   at the next index run ([ADR 0121](0121-links-from-named-folders.md)).
8. A name you give that contradicts Compose is shown beside Compose's name,
   and neither is used. Of several services with one name every one is
   shown and selected as `name@folder`; the bare name selects none.
9. **The server sends exactly what the page showed, or nothing.** The
   listing of the environments states each destination: environment, label,
   service identity, base URL, and the login with its source. `prepare` and
   `send` carry back the one the page shows; the server works all of it out
   again from the current index and `graphvein.yaml`, and refuses with 409
   when anything differs (row TI-57). It is a rule of the server, for every
   method, with and without services and in project mode, not a habit of the
   page. After a refusal the page reads everything again, shows it and
   waits for a new press; it never selects an environment or sends again by
   itself.
10. Addresses, auth, typed values and grants belong to a service's identity:
   its reference and the code its folders cover (rows RS-16, TI-55). For a
   service that is what was taken out of its folders too; for a folder
   whose service is not known, every folder that directly holds its routes.
   An application that joins, leaves or is taken out makes another
   identity. An address in
   `graphvein.yaml` whose identity is no service's is not used until the
   user confirms it, and a changed or confirmed address keeps its auth
   header only when that is confirmed too (TI-56). Any change of the
   Compose services, the declarations or the folders the routes lie in ends
   the session's selection and everything given in it.
11. "Don't ask again" is for the operations that existed when it was given
   (TI-60), and is not offered for a folder whose service is not known,
   since several programs may answer for it (TI-59). Naming the folder makes
   it a known service: its address is confirmed for it once, and "don't ask
   again" becomes available, starting empty.
12. Naming a service does not make the index stale: a run records the hash
   of `graphvein.yaml` without its `services` section (row ST-51).

## Consequences

- New endpoints `GET /api/v0/services` and `GET`/`POST
  /api/v0/services/name`; additive fields on the endpoint, change and
  try-it answers, absent without several services. No storage, extractor
  or indexer contract change.
- `graphvein.yaml` gains `services.folders`, `tryit.environments[].base_urls`
  and `auths`. An older version refuses a file that uses them, as for every
  new key.
- A repository with at least two service folders reads its Compose records
  and file list with each answer that names services.
- Adding or changing an address of an environment ends its selection and a
  production acknowledgement, since the warning listed other addresses.

## Known gaps

- What a Compose service inherits through `extends` is not read; the
  folders of the service it extends name no single service then.
- Compose is the only source read. Kubernetes-only and Procfile
  repositories need `services.folders`.
- While fewer than two services are known, "Name this service" is offered
  only in a route's details, where the routes lie in several application
  folders; the lists change once two services own routes.
- A route added later to a service's own folder is the same service's: its
  address and login apply to it. A grant does not.
- A service built from the repository root owns no file until you say so.
- A folder of shared code that registers routes for several services is
  listed as its own folder.
- One environment has one CA file and one set of limits for all its
  addresses.
