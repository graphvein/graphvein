# ADR 0121 - Links from named folders

**Status:** Accepted (delegated review, 2026-12-26; released in v0.4.3)
**Date:** 2026-12-23

## Context

"Name this service" (ADR 0116) says which service runs the code of a folder
that no deployment file names. It creates no link: other services' calls to
that service stay without one, because nothing says which host and port reach
the folder. In a shop of three Node services with one of them taken out of
the Compose file, six calls lose their link: two name its host in a code
default, four go through the page's nginx gateway.

"Help Graphvein read more" (ADR 0108) can place such calls, one base
expression at a time. A call with the host in a literal, and a call behind a
gateway, have no expression to answer for.

## Options considered

**What the user states**

- **Nothing more: link by the name.** `billing` in `http://billing:8080`
  equals the service's name. A name is not an address: another service may
  have the host, and a name given for reading would silently make links.
  Rejected; ADR 0116 promised that a name links nothing.
- **An answer per call or per expression**, as Help does. Precise, but six
  calls to one address are six answers. Kept beside this decision for a
  single base, and it wins there.
- **The addresses that reach the service** (selected): host and port, as the
  code or the deployment writes them.

**Where the address is looked up**

- **In each language pass.** Four copies of one rule, and none for the
  gateway hop. Rejected.
- **In the identity layer** (selected), at the points where a host is read
  and nothing says which code it reaches: a literal, a deployment value, a
  default, a gateway's upstream. Every pass, the page's requests included,
  asks that layer already.

**How a preview knows the calls**

- **Resolve them again on the server.** The stored call lacks what some
  forms need (the page a request comes from, the path a gateway sends), so
  the preview could differ from the index run. Rejected.
- **The index names the address of a call it can't place** (selected):
  `service_identity.address`, with the path a gateway sends there. The
  preview runs the index run's own linker on it.

## Decision

1. An entry of `services.folders` may list `addresses`, each `host:port`.
   Row SI-D5 of the [outbound claim contract](../contract/claims/outbound-http.md)
   links a call by the host and port it goes to, to the routes of the folders
   the service has, by method and path. It applies only where no other row
   places the call: a link the files prove never changes.
2. Links are inferred under `user_declared_service_address`: "billing:8080 is
   the address of billing, as you declared in graphvein.yaml", beside the
   assumption of the reading that gave the host (a default, a Compose value,
   an env file). A link that rests on the address alone is at 0.6 (limited
   evidence: 9 addresses in 2 public projects, their 58 links all right), one
   with another assumption at 0.3.
3. An address stands for one service. It is refused, with the reason and the
   place, when another service whose folder is known has it, when it is a
   gateway, an example host, a port that every deployment file of the host
   leaves out, or listed in another entry. A public host is refused as an outside system's only when
   no deployment file of the repository names it; when only the value of a
   variable does, it is accepted with a note, because outside systems are
   configured the same way. The index run applies the
   same rules to an entry written by hand and reports what it does not use.
   Who sends the request decides whether the address reaches the service: the
   Compose project of the caller, the namespace of its workload, and for
   `localhost` whether its code runs in a container. `localhost:3000` is
   allowed: it stands for the machine the calling code runs on, so calls from
   containers are left out and the preview counts them.
   `host.docker.internal` and its like mean that machine from inside a
   container too.
4. An answer in Help for a call's own base wins over an address, also when
   it places nothing. The panel and the preview say which calls keep one.
   Help offers the named services: `named:<name>` in `clients.service_bases`,
   and a Compose or Kubernetes service on the folder given here, under
   `user_declared_service_folder` (0.3).
5. The panel offers the addresses of calls that go to no known service, best
   match for the folder first, none ticked. Only the addresses the picked
   Compose or Kubernetes file states are ticked with it. Typed text that was
   not added is read by Preview. One preview shows names, links and the
   change to `graphvein.yaml`; one save writes it.
6. Of a typed or pasted text only the host and the port leave the function
   that reads it. Every message names the parts left out, or the line of the
   file, never the text. Text whose host is not certain (an `@` behind the
   first `/`) is refused.
7. The entries that decide links are an index input (`services.folders`, row
   ST-52): the index is stale after an address is added, changed or removed.
   A name alone still is not one.
8. "Try it" never uses such an address (row TI-61): it says who receives
   other code's calls, not where a user's request may go. The button for the
   other kind reads "Set Try it address".
9. Links by an address have their own line in Architecture and Flow (dash and
   dot) and an icon with the words "declared by you" there and in the callers
   list, so that they differ without colour. "Change or remove" opens the
   service's panel. The Flow legend names the match rules without a number:
   each line shows its own.
10. A one-word host is kept from a deployment value also when, under a key
    that names an address, it is the name of an application folder of the
    repository (`USER_HOST=user` beside `user/`). Before, only a service's
    name was kept, so the address of exactly the services this decision is
    for could not be shown.

11. A code default is used only when nothing that may run the caller sets the
    variable: also the env files beside the code, a Compose service or a
    workload whose code is not known, the Dockerfile of the caller's folder,
    a Helm chart, and a deployment of the caller's name whose environment is
    not fully read. Otherwise the address, and the public host of the default,
    would rest on an assumption the repository's files contradict. This
    changes calls without an address too: such a default to a public host
    names no external system, because no row states a mere possibility.
12. `S.ns` of a Kubernetes Service in the manifests is no external system.

## Consequences

- Additive attributes `address`, `address_path`, `address_from` and
  `endpoints` in
  `service_identity`, and the diagnostic `declared_address_not_used`. A
  repository whose services are all known is stored byte for byte as before.
  The content hash of a call that is not placed changes with its new
  `address`; its links do not.
- `graphvein.yaml` gains `services.folders[].addresses` and
  `clients.service_bases` the value `named:<name>`. An older version refuses
  a file that uses them, as for every new key.
- `GET /api/v0/services/name` reads the repository's client calls and routes.

## Known gaps

- In a project an address links the calls of its own repository only. A call
  of another member needs `member:<repository>` or a `consumes` entry.
- A call whose host comes from a deployment value that is one word, no
  service and no folder's name keeps no host: it is not offered and an
  address does not link it.
- A Kubernetes value naming a host that is no Service of the manifests is
  not linked.
- A Compose `container_name` or network alias is not read as a name of its
  service: a call to one is offered as an address nobody has.
- A service only Compose names has no panel, so another address of it can be
  listed only in the file.
- A call to the bare address (`/`) or to a route without a literal segment
  stays without a link, as for every placed call (link precision row LF-1).
- The check behind 0.6 took its addresses from Compose files: it says that
  calls are linked right to a right address, not that users state right ones.
  Links behind a gateway, by a deployment value or a default stay at 0.3.
