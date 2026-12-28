# ADR 0113 - AngularJS `$http` calls through the gateway that serves their page

**Status:** Accepted (delegated review, 2026-12-26; released in v0.4.3)
**Date:** 2026-12-22

## Context

An AngularJS 1.x page calls its own origin: `$http({url: '/api/cart/add/1'})`
goes to the server the browser loaded the page from. In a repository of
several services that server is often an nginx container that serves the
page's files and forwards `/api/...` to the services behind it. The path in
the code is then not the path any route declares (`/api/cart/add/1` reaches
the cart service as `/add/1`), and several services may declare the same
path. Graphvein recorded no `$http` call at all, so the routes behind such a
gateway looked uncalled.

The public test repository is instana/robot-shop (commit 55292e21): 20
`$http` calls in one file, AngularJS from a CDN, and an nginx image whose
entrypoint script renders the configuration with `envsubst`, edits a page
with `sed`, and patches `nginx.conf` or the rendered file depending on two
files.

## Options considered

1. **Link by path**, with the first segments dropped until a route matches.
   Rejected: it guesses the gateway's rewriting, and two services with one
   path give a wrong link.
2. **Let the user declare the base.** It works today for other clients, but
   the repository already holds the whole answer.
3. **Follow the page to its server.** Prove that the call is `$http`'s, that
   one nginx service serves the page and the script as committed, read that
   service's routing as the container loads it, and take its `location`
   rules. Chosen.

## Decision

- **Which calls** (rows AJ-1 to AJ-8 of
  [AngularJS `$http` calls](../extract/angularjs-http.md)): `$http` as the
  injected parameter of a function registered on an `angular.module(...)`
  chain, by implicit names, array annotation or `$inject`; `$http({...})`
  with an object literal and the short methods; a path-absolute URL of
  literals, concatenations and variables with one assignment. The script
  reader stores them in a payload of its own with its own version.
- **Which page and server** (rows AJ-P1 to AJ-P3): exactly one Compose nginx
  service that publishes its port and serves the script and a page loading
  it as committed; the page's `ng-app` application holds the call's module.
  Anything in the served files that can change a request (interceptors, a
  replaced, decorated or changed `$http`, a patched `XMLHttpRequest`, a
  service worker, another base URL, a controller or service registered
  twice) refuses the link and is named on the call.
- **What the page's scripts share.** They run in one scope, so a script's
  top-level `var` or `let` proves no URL. A call whose module another script
  holds, or that stands in an inline script, is listed and not linked.
- **What a proxied location may hold** (row NG-18): only directives of a
  closed list, checked against nginx, that let the request reach the
  upstream with its method and path. This and the refusal of configs,
  secrets and tmpfs mounts over a gateway's configuration also apply to the
  server-side calls through a gateway.
- **Login checks** (row NG-19): a location under `auth_basic` or a literal
  `auth_request` is followed, under assumption SI-V22 (the request passes
  the check at that line, text approved by the developer on 2026-12-23), for
  page calls and server-side calls. A check that can change the upstream
  request stays unread.
- **What nginx serves** (rows NG-S1 to NG-S4 of
  [service identity](../extract/service-identity.md)): the static locations
  of a configuration with one server, and the image's `COPY` instructions
  and bind mounts, both by closed lists.
- **Entrypoint scripts** (rows EP-1 to EP-11): a closed list of shell
  statements. A condition the repository does not decide takes both ways,
  and the script counts as read only when every way leaves nginx the same
  routing and static files. Any other statement keeps the gateway unread,
  with its line. This also reads the gateway for the server-side calls that
  name it (row SI-G1).
- **The link** (row SI-P1): the page's gateway is the caller of the existing
  gateway row SI-G1. The link is inferred, starts at confidence 0.3 and
  names assumption SI-V21 (the browser loads the page from this gateway, and
  no script outside the repository changes its requests), SI-V9, SI-V20 for
  a rendered template, and the sets of the service behind the gateway. The
  developer approved the text of SI-V21 on 2026-12-22.
- A call without the proof is recorded `unplaced` with its reason and is
  never linked by its path, inside the repository or across a project.

## Consequences

- The routes of the services behind such a gateway show their page callers.
  Calls to services Graphvein does not read are shown with the service the
  gateway sends them to, unmatched.
- Scripts loaded from another origin cannot be read; SI-V21 says so on every
  link.
- `fetch` and axios calls of a page behind the same kind of gateway do not
  use the row yet; they keep the browser client rules.
- Pages served by another program (Express `static`, Apache, an object
  store), and gateways defined only by Kubernetes manifests, prove no page
  server.
