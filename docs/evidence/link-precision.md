# Link precision of route <-> caller links

This page measures how often Graphvein's `calls_route` links (a client call
site linked to the HTTP route that serves it) are right, on three messy
open-source repositories. It also measures how many client calls that have
a serving route were left without a link. It gives the method, the corpus
pins, the results and the limitations. Every adjudicated link and every
adjudicated unlinked call is in the data files under [`data/`](data/), with
its evidence, so each verdict can be checked again.

## Headline

Current state: extractor version `extractors-71` (v0.4.3), the same three
corpora at the same pins. Every link was read against the source; no figure
for this state is sampled.

| corpus | links | correct | wrong | precision [Wilson 95%] | false-link rate [Wilson 95%] |
|---|---|---|---|---|---|
| langflow | 939 | 939 | 0 | 100.0% [99.6%, 100.0%] | 0.0% [0.0%, 0.4%] |
| owncast | 127 | 127 | 0 | 100.0% [97.1%, 100.0%] | 0.0% [0.0%, 2.9%] |
| seerr | 346 | 346 | 0 | 100.0% [98.9%, 100.0%] | 0.0% [0.0%, 1.1%] |
| all three, extractors-71 | 1,412 | 1,412 | 0 | 100.0% [99.7%, 100.0%] | 0.0% [0.0%, 0.3%] |

**v0.4.5 (`extractors-73`).** The index has the same 1,412 links, call by call and route by
route. owncast has two more, both in its tests. One is right: the HLS test requests
`/hls/...` from a running server. The other names the right route, `POST
/api/admin/config/name`, but its unit test replaces `fetch`, so no request is sent. The two are
not in the table.

One link is one pair of a call and the route that answers it. Of the 1,412
links, 647 are in production code (seerr 346, langflow 174, owncast 127), 760
in langflow's documentation examples and 5 in its tests.

Being right is one half. How many calls get a link at all is counted
separately. See [How many calls are linked](#how-many-calls-are-linked).

**What changed since v0.4.2.** The 1,181 links of v0.4.2 are still there, with
the same call and route. 231 are new: 134 of seerr's `useSWR` calls, and 97
(seerr 38, owncast 59) of calls whose path is handed to a function, a hook or
a component. Each was read against the call and the route. The 760 documentation examples of langflow have 0.8 (tier
`exact-setting-0.8`), because their address starts with `LANGFLOW_URL` or
`LANGFLOW_SERVER_URL`, settings the repository gives no single value. Every
other link has 0.9. See
[When the server's address is a setting](#when-the-servers-address-is-a-setting).

The links are in the data files under [`data/`](data/):
[seerr](data/link-precision-seerr-extractors-71.jsonl),
[owncast](data/link-precision-owncast-extractors-71.jsonl), and for langflow
the [TypeScript](data/link-precision-langflow-extractors-68.jsonl) (567) and the
[Python](data/link-precision-langflow-python-docs.jsonl) links (372).

The extractors-70 state (v0.4.2): langflow 939, owncast 68 and seerr 174
links, all 1,181 correct (100.0% [99.7%, 100.0%]; see "Re-measurement at
extractors-70"). 760 of langflow's links are documentation examples (388
TypeScript and 372 Python), which the default answers count apart from
production code, 174 are production links and 5 test links. owncast's 68 are
the 25 links of extractors-69 and 43 new links of its admin console.

The extractors-69 state: langflow 939, owncast 25 and seerr 174 links,
all 1,138 correct (100.0% [99.7%, 100.0%]; see "Re-measurement at
extractors-69").

| corpus | links | correct | wrong | precision [Wilson 95%] | false-link rate [Wilson 95%] |
|---|---|---|---|---|---|
| langflow | 939 | 939 | 0 | 100.0% [99.6%, 100.0%] | 0.0% [0.0%, 0.4%] |
| owncast | 25 | 25 | 0 | 100.0% [86.7%, 100.0%] | 0.0% [0.0%, 13.3%] |
| seerr | 174 | 174 | 0 | 100.0% [97.8%, 100.0%] | 0.0% [0.0%, 2.2%] |
| all three, extractors-69 | 1,138 | 1,138 | 0 | 100.0% [99.7%, 100.0%] | 0.0% [0.0%, 0.3%] |

The extractors-68 state, the TypeScript client links: extractor version
`extractors-68`, the same three corpora at the same pins (see
"Re-measurement at extractors-68" below; the method is that of
"Re-measurement at extractors-65"). Every link and every unlinked
production client call was adjudicated; no figure on this page for this
state is sampled.

| corpus | links | correct | wrong | precision [Wilson 95%] | false-link rate [Wilson 95%] |
|---|---|---|---|---|---|
| langflow | 567 | 567 | 0 | 100.0% [99.3%, 100.0%] | 0.0% [0.0%, 0.7%] |
| owncast | 25 | 25 | 0 | 100.0% [86.7%, 100.0%] | 0.0% [0.0%, 13.3%] |
| seerr | 174 | 174 | 0 | 100.0% [97.8%, 100.0%] | 0.0% [0.0%, 2.2%] |
| all three, extractors-68 | 766 | 766 | 0 | 100.0% [99.5%, 100.0%] | 0.0% [0.0%, 0.5%] |

All 766 links are in the `exact-0.9` tier. The extractors-68 state equals
the extractors-67 state link for link and call for call (see
"Re-measurement at extractors-68"). Since the extractors-65 state
(765 links, langflow 566) one langflow call lost its link and another got
its two links back; owncast and seerr are unchanged, link for link. Every
link was adjudicated correct, and the application-code recall of each
repository is unchanged (see "Re-measurement at extractors-67").

The extractors-65 state: langflow 566, owncast 25 and seerr 174 links, all
765 correct (100.0% [99.5%, 100.0%]). Since the state before it (363
links, below) 404 links were added (langflow 401, owncast 3), every new
link was adjudicated correct, and none of the 363 was removed or changed.
The `fetch` init member rows FI-5 to FI-14 of [client matching](../extract/clients.md)
then removed 2 of the new langflow links, both correct: their call
(`src/frontend/src/utils/buildUtils.ts:431`) was `dynamic` and counted
as a missed call at extractors-65 (see "Re-measurement at extractors-65").

### How many calls are linked

For v0.4.3 every call was counted again, this time from the source code and
before any output of v0.4.3 was read. The calls were searched by path, by
library and by helper function. Then each call was compared with the links.

Between 87% and 96% of the calls have a correct link:

<!-- site:bars -->
| project | v0.4.2 | v0.4.3 |
|---|---|---|
| langflow, browser code | 170 of 178 (96%) | 170 of 178 (96%) |
| seerr | 172 of 349 (49%) | 331 of 349 (95%) |
| owncast, `web/` | 68 of 146 (47%) | 127 of 146 (87%) |
<!-- /site:bars -->

The gain comes from `useSWR`, which is read now, and from paths handed to a
function, a hook or a component. Not in the bars: langflow's Python clients.
Most of them hand the path to a method of their own; with them, both versions
link 170 of the 242 calls in langflow's `src/` (70%). Both versions were compared with
the same list of calls.

**What counts as one call.** One place in the source that names the path of a
request to the repository's own server. When a helper, a hook or a component
receives the path, each place that hands it a path counts, and the helper
itself does not. Tests, requests to other services, images and page loads do
not count. Two calls of langflow's browser code ask for a route that its
source does not have; they are left out.

**What is not linked**, by reason:

| corpus | reason | calls |
|---|---|---|
| seerr | a variable part of the path decides which route is meant (`/api/v1/${type}/...`) | 11 |
| seerr | the request is made while the server renders the page, and a function returns its host | 5 |
| seerr | the path is looked up in a table (1), or a value is put into an address from a list (1) | 2 |
| owncast | the route is registered in two places, and Graphvein does not choose | 14 |
| owncast | one call each: a method that is not read, a constant object, a helper returned by a hook, a static class field, a `WebSocket` | 5 |
| langflow, browser code | `EventSource` (3) and `WebSocket` (1) are not read | 4 |
| langflow, browser code | an address put together under conditions, options that may get a body, a method that is not read, one value that holds two parts of the path | 4 |
| langflow, Python | the SDK (30) and the MCP client (26) hand the path to a method of their own | 56 |
| langflow, Python | the address is given at run time, or the client is a parameter | 8 |

One reader made the count, by text search and small scripts. The figures are
for these three projects.

Data files: the calls found in the source
([langflow](data/link-recall-langflow-census.jsonl),
[owncast](data/link-recall-owncast-census.jsonl),
[seerr](data/link-recall-seerr-census.jsonl)). Each call with its
link or the reason it has none:
[langflow](data/link-recall-langflow-extractors-71.jsonl),
[owncast](data/link-recall-owncast-extractors-71.jsonl),
[seerr](data/link-recall-seerr-extractors-71.jsonl).

### Correction of the earlier recall figures

Earlier versions of this page and the release notes of v0.3.0, v0.3.1 and
v0.4.0 gave a higher recall for all three projects. **All three figures left
out calls.** They were measured over the calls that Graphvein recognised as
calls, so what it did not recognise was missing from both sides.

| corpus | figure published before | what it left out |
|---|---|---|
| langflow `src/` | 98.8% (170 of 172) | 4 `EventSource` and `WebSocket` calls and 64 calls in Python code. 2 calls through `performStreamingRequest` were named, but not in the figure. |
| owncast `web/` | 92.6% (25 of 27) | nearly the whole admin console. 61 calls through helpers were named, but not in the figure. The 26 calls of `postConfigUpdateToAPI` counted as one, and the 31 uses of two components around it and one `WebSocket` were not named. |
| seerr | 93.5% (172 of 184) | 128 `useSWR` calls, and 38 calls through `useDiscover` and `<MediaSlider>`. None of them was named. |

v0.4.3 reads the `useSWR` calls and most of the paths handed to a helper.

### The earlier measurement (extractors-65 to extractors-68)

The figures of this section are the corrected ones' predecessors, kept as a
record. They cover only the calls Graphvein recognised at that time. By area:
langflow `src/`, owncast `web/`, seerr `src/`, `server/` and `public/`; left
out were documentation, tooling scripts and committed build output.

| corpus | areas | production calls with a correct link | estimated missed calls | recall estimate [conservative 95%] |
|---|---|---|---|---|
| langflow | `src/` | 170 | 2 | 98.8% (all adjudicated) |
| owncast | `web/` | 25 | 2 | 92.6% (all adjudicated) |
| seerr | `src/`, `server/`, `public/` | 172 | 12 | 93.5% (all adjudicated) |

**owncast with a user declaration (opt-in).** A repository can declare
its own client wrappers in `graphvein.yaml` (`clients.wrappers`, see
[client matching](../extract/clients.md)). The rows above use no
declaration. Indexed from a scratch copy of the pinned tree whose
`graphvein.yaml` declares `fetchData` (URL argument 0, method from
argument 1's `method` property, default `GET`; never committed to the
corpus), owncast has 57 more client calls and 3 more links (28, all
adjudicated correct; every link of the run without the file is
unchanged):

| corpus | areas | production calls with a correct link | estimated missed calls | recall estimate [conservative 95%] |
|---|---|---|---|---|
| owncast, with the `fetchData` declaration | `web/` | 28 | 53 | 34.6% (all adjudicated) |

The declaration makes 51 hidden misses visible rather than linking them:
38 build their URL as `${NEXT_PUBLIC_API_HOST}api/admin/...`, a base that
only the committed `web/.env.production` (`NEXT_PUBLIC_API_HOST=/`) fixes
and that Graphvein does not read, and 13 are `ambiguous` between the two
registrations of the plugin routes (`webserver/router/router.go` and
`pluginhost/pluginhost.go`). Three more are generic helpers whose URL is a
parameter (correctly unlinked). Four hidden calls remain (`fetchText`,
`getUnauthedData`, `removeServer`), so the application-code recall with
the declaration lies between 28 of 85 (32.9%) and 34.6%.

**All production calls.** Over every production call, including
documentation and tooling, the same estimator gives (every stratum
adjudicated in full, so each interval is its point):

| corpus | production calls with a correct link | estimated missed calls | recall estimate [conservative 95%] |
|---|---|---|---|
| langflow | 558 | 2 | 99.6% [99.6%, 99.6%] |
| owncast | 25 | 2 | 92.6% [92.6%, 92.6%] |
| seerr | 172 | 12 | 93.5% [93.5%, 93.5%] |

langflow's documentation examples were the gap before (27.8% over all
production calls at extractors-58). All 388 documentation call sites that
send a request a repository route serves are now linked: 81 in the current
docs (`docs/docs`) and 307 in the four versioned copies
(`docs/versioned_docs/version-1.9.0` to `1.12.0`); counted as distinct
examples (relative file and line), 85 of 85. The 21 documentation calls
left unlinked are correctly unlinked: one static file download and 20
broken requests (the URL is `http://${process.env.LANGFLOW_SERVER_URL}/api/v1/responses`
while the documentation sets `LANGFLOW_SERVER_URL` to a full origin such as
`http://localhost:7860`, so the request goes to `http://http://...` and
reaches no server). The earlier measurement sampled 4 of those 20 and
counted them as missed; this one re-adjudicates all 20 as correctly
unlinked, with that note in the data file. The versioned copies are linked
to the routes of the pinned server, though they document older releases;
no route they call differs at the pin.

The printout:

```bash
python3 scripts/linkprecision/link_precision.py stats \
  docs/evidence/data/link-precision-{langflow,owncast,seerr}-extractors-68.jsonl \
  --areas langflow=src --areas owncast=web --areas seerr=src,server,public
python3 scripts/linkprecision/link_precision.py stats \
  docs/evidence/data/link-precision-owncast-extractors-68-declared.jsonl --areas owncast=web
```

The pooled row of the extractors-68 table takes both intervals from the same
script's Wilson function:
`python3 -c 'import sys; sys.path.insert(0, "scripts/linkprecision"); import link_precision as lp; print(lp.interval(766, 766), lp.interval(0, 766))'`.
The hidden-call bounds are 170 / (172 + 2), 25 / (27 + 61) and
28 / (81 + 4).

## When the server's address is a setting

Many frontends write `${API_URL}/items`, and the repository does not say
which value `API_URL` has where the application runs. Graphvein then links
the call to the route `/items` and names what it assumes: "`API_URL` holds
no path, so `/items` is the whole address". This section measures how often
that holds in public projects. The number 0.8 comes from it.

**Method.** The rule for choosing cases was written down before any case was
judged. A case is one setting in one project: a request outside tests
whose address is a setting and then a written path, where the same
repository has a route at that path alone. All cases found were taken,
whatever the outcome. 741 public repositories were searched on 2026-12-24:
141 from earlier audits of axios clients and server gateways, and 600 from
GitHub code search, the first 60 repositories of each of ten queries such as
`"process.env.REACT_APP_API_URL}/"`. The 262 of the 600 whose manifests name
no server framework were not indexed. A few cases come from projects
measured before.

For each case the project's own files were read (environment files, Compose
files, Dockerfiles, workflows, documentation, defaults in the code): which
value does the setting have, and does the request reach the linked route? No
code of the projects was run. A setting used by hundreds of calls counts
once, and a second setting for the same server does not count.

**Result.** 73 independent settings:

| Case | settings | assumption right | assumption wrong, link right | link wrong | no file gives a value |
|---|---|---|---|---|---|
| the setting names a separate server | 61 | 40 | 2 | 1 | 18 |
| a Next.js application and one of its own routes | 8 | 3 | 0 | 3 | 2 |
| the code writes a path in place of the setting (`API_URL \|\| '/api'`) | 4 | 3 | 1 | 0 | 0 |

- **Separate server: 0.8.** Of the 43 settings whose value the files show, the
  assumption held for 40: 93.0% [81.4%, 97.6%]. The number is the lower
  bound, rounded down. In the two cases with a right link and a wrong
  assumption the setting holds a path that a proxy removes again.
- **The other two cases: 0.3**, the lowest number. In the second one three of
  the six decidable links were wrong, and the third has only four settings.

The rules were changed after this. Graphvein now reads the path a file
gives a setting, and the path a proxy in the repository removes. The four
links found wrong are no longer made. The figures above are those before
the change.

**Limits.** 20 of the 73 settings have no value in any file; for them
nothing is known, and they are not counted as right. The values that were
found are often for development or examples, so a deployment may use
another. Most projects found by code search are small.

Data file, one line for each of the 77 settings (four are not independent),
with the call, the route, the value found, the verdict and the lines it rests
on: [unread base addresses](data/unread-base-addresses.jsonl). The table can
be counted from it:

```bash
python3 - <<'EOF'
import collections, json
rows = [json.loads(line) for line in open("docs/evidence/data/unread-base-addresses.jsonl")]
print(collections.Counter((r["group"], r["verdict"]) for r in rows if r["independent"]))
EOF
```

The interval comes from the Wilson function of `scripts/linkprecision/link_precision.py`:
`python3 -c 'import sys; sys.path.insert(0, "scripts/linkprecision"); import link_precision as lp; print(lp.interval(40, 43))'`.

## Re-measurement at extractors-70

Method. The three corpora were indexed at their pins as before (fresh
store, `graphvein index --repository <corpus> .` from the corpus root, no
`graphvein.yaml`), with extractor version `extractors-70` (the v0.4.2
release build), and every stored `calls_route` edge exported with
`scripts/linkprecision/link_precision.py` and compared, on every exported
field, with the `-extractors-68` data files and the extractors-69 Python
links. Index exit 0 for all three; each corpus checkout was clean after
the runs; no corpus code was executed.

**langflow.** The same 939 links, each with the same call, route, tier,
template and every other exported field, except the new `scope` field:
388 TypeScript links and the 372 Python links are documentation examples
(`docs/docs` and the four versioned copies). Of langflow's 1,167 client
calls outside tests, 898 are documentation examples and 269 production
calls, 170 of them linked; the default API view and MCP answers count the
269 and say how many documentation callers they leave out, and 13 routes
are called only by documentation examples. An outside reviewer read 40
labelled calls, sampled by folder, against the source at the pin: all 40
are documentation examples.

**owncast.** The 25 links are unchanged. 43 links are new: the admin
console's calls through `fetchData`, now read as a wrapper whose fetch
init comes from a destructured options object, 40 of them on the base
`NEXT_PUBLIC_API_HOST`, which the committed `web/.env.production` sets to
`/` (row NE-1 of [client matching](../extract/clients.md), assumption
NE-V1). Client calls 213 to 274. An outside reviewer judged each new link
against owncast's public source at the pin, with file:line evidence and a
check that no production build sets the variable otherwise: 43 of 43
correct (two of the 25 earlier links were judged again in the same batch,
both correct). Data file, with the verdict and its file:line evidence for
each new link:
[owncast, new links](data/link-precision-owncast-extractors-70-new.jsonl).

**seerr.** The same 174 links, every exported field unchanged.

| corpus | links | correct | wrong | precision [Wilson 95%] |
|---|---|---|---|---|
| langflow | 939 | 939 | 0 | 100.0% [99.6%, 100.0%] |
| owncast, new links | 43 | 43 | 0 | 100.0% [91.8%, 100.0%] |
| owncast | 68 | 68 | 0 | 100.0% [94.7%, 100.0%] |
| seerr | 174 | 174 | 0 | 100.0% [97.8%, 100.0%] |
| all three | 1,181 | 1,181 | 0 | 100.0% [99.7%, 100.0%] |

The intervals come from the same script's Wilson function:
`python3 -c 'import sys; sys.path.insert(0, "scripts/linkprecision"); import link_precision as lp; print(lp.interval(1181, 1181), lp.interval(68, 68), lp.interval(43, 43))'`.
The link counts can be printed from the five data files; take only the first
table, because the unlinked calls in them are those of extractors-68:

```bash
python3 scripts/linkprecision/link_precision.py stats \
  docs/evidence/data/link-precision-{langflow,owncast,seerr}-extractors-68.jsonl \
  docs/evidence/data/link-precision-{langflow-python-docs,owncast-extractors-70-new}.jsonl
```

The two added files have the fields of the others, and `assumptions` and
`evidence` (file:line) besides.
Recall was not measured again: the owncast calls that are now read were
hidden behind `fetchData` before (see "The earlier measurement"), and
the unlinked calls the new reads make visible were not adjudicated, so
the recall figures stay those of the extractors-68 state.

## Re-measurement at extractors-69

Method. The three corpora were indexed at their pins as at extractors-68
(fresh store, `graphvein index --repository <corpus> .` from the corpus
root, no `graphvein.yaml`), with extractor version `extractors-69` (the
v0.4.1 integration), and every stored `calls_route` edge and every unlinked
production client call exported with `scripts/linkprecision/link_precision.py`
and compared with the `-extractors-68` data files. Index exit 0 for all
three; each corpus checkout was clean after the runs; no corpus code was
executed.

Result: the 766 adjudicated links (langflow 567, owncast 25, seerr 174) are
all present, each with the same call, route, tier, template and every
other exported field, so 766 of 766 stays correct. What is new lies
outside the extractors-68 sample, which counted the TypeScript client
links: langflow gains 372 Python `requests` links (documentation examples
linked by the in-repository documentation rules of the outbound HTTP
contract) and 205 unlinked Python calls; owncast 11 unlinked Go `net/http`
calls. Eight seerr server calls that were unlinked (anime-lists, Pushbullet,
Pushover, `www.google.com`) are now calls to external systems, their
files proven server-side through the import graph; every other unlinked
call keeps its status and templates.

The 372 Python links were then adjudicated, all 372 correct. Method: an
outside reviewer judged each link against the public source of langflow
at the pin, reading the call (the URL it builds, the environment base it
reads and the request it sends) and the route (its router prefix, mount,
method and path), and recorded file:line evidence for every verdict.
Data file, with the verdict, its evidence and the assumption of a versioned
copy for each link:
[langflow, Python documentation links](data/link-precision-langflow-python-docs.jsonl).
75 links are in the current documentation
(`docs/docs`) and 297 in the four versioned copies
(`docs/versioned_docs/version-1.9.0` to `1.12.0`), to 47 distinct routes
in 11 route files.

| corpus | links | correct | wrong | precision [Wilson 95%] |
|---|---|---|---|---|
| langflow, Python documentation links | 372 | 372 | 0 | 100.0% [99.0%, 100.0%] |
| langflow, all (567 TypeScript + 372 Python) | 939 | 939 | 0 | 100.0% [99.6%, 100.0%] |
| owncast | 25 | 25 | 0 | 100.0% [86.7%, 100.0%] |
| seerr | 174 | 174 | 0 | 100.0% [97.8%, 100.0%] |
| all three | 1,138 | 1,138 | 0 | 100.0% [99.7%, 100.0%] |

The intervals come from the same script's Wilson function:
`python3 -c 'import sys; sys.path.insert(0, "scripts/linkprecision"); import link_precision as lp; print(lp.interval(1138, 1138), lp.interval(939, 939), lp.interval(372, 372))'`.
The 205 unlinked Python calls of langflow and the 11 unlinked Go calls of
owncast were not adjudicated, so the recall figures stay those of the
TypeScript client calls.

## Re-measurement at extractors-68

Method. The three corpora were indexed at their pins the same way as at
extractors-65 and extractors-67 (`GRAPHVEIN_SQLITE_PATH=<scratch>/<corpus>.db
graphvein index --repository <corpus> .` from the corpus root, fresh store,
no `graphvein.yaml`), with extractor version `extractors-68`, built from
Graphvein commit `625b1609cef1a16323f03af80d3c99d728a81451`, and owncast once
more from a scratch copy whose `graphvein.yaml` declares `fetchData` as
before. Index exit 0 for all four runs; `git status --porcelain --ignored`
of each corpus checkout was empty after the runs; no corpus code was
executed. Every stored `calls_route` edge and every unlinked production
client call was exported again and compared with the `-extractors-67` data
files, link by link and call by call, on every exported field.

What changed in the product since extractors-67: command line commands and
MCP tools are read for Go, TypeScript and JavaScript (new node and edge
kinds of their own, apart from client calls and routes), and the garbage
collector's target is lower during index runs. Neither reaches client
calls, routes or their links.

Result: no difference. Every link keeps its id, call, route, tier,
template and every other exported field, every unlinked production call
keeps its identity, status and fields, and the status counts of every
corpus equal those of extractors-67, also in the run with the `fetchData`
declaration (28 links, 255 client calls). Every verdict is carried, so
every figure on this page is unchanged: 766 of 766 links correct, and
application-code recall langflow 98.8%, owncast 92.6% (34.6% with the
declaration), seerr 93.5%. The hidden helper invocations, counted again
from the stored `calls` edges, are the same: langflow 2
(`performStreamingRequest`), owncast 57 `fetchData`, 1 `fetchText`, 2
`getUnauthedData`, and `removeServer` used only as a value.

Data files: [langflow](data/link-precision-langflow-extractors-68.jsonl),
[owncast](data/link-precision-owncast-extractors-68.jsonl),
[seerr](data/link-precision-seerr-extractors-68.jsonl) and
[owncast, declared](data/link-precision-owncast-extractors-68-declared.jsonl),
in the format of the `-extractors-65` files; each carried verdict says so
in its `adjudication` field and keeps the earlier text after "there:". The
`-extractors-67` files stay as the record of that state.

## Re-measurement at extractors-67

Method. The three corpora were indexed at their pins the same way as at
extractors-65 (fresh store, no `graphvein.yaml`), with extractor version
`extractors-67`, built from Graphvein commit
`9f10f2ff9d0c3dffe3176b042a89fcbbf78d2e7b`, and owncast once more from a
scratch copy with the `fetchData` declaration (built from
`e814201c2c19369dbc6fa8ffacbba9dedf6171fe`, which changes documentation
only). Index exit 0 for all four
runs; `git status --porcelain --ignored` of each corpus checkout was empty
after the runs; no corpus code was executed. Every stored `calls_route`
edge and every unlinked production client call was exported again and
compared with the `-extractors-65` data files, link by link and call by
call.

What changed in the product since extractors-65 that reaches client
calls: the `fetch` init rows FI-15 to FI-19 of [client matching](../extract/clients.md)
(a block `let` read as a `const`, an HTTP client wrapper's own init
members evaluated, `FormData` and `URLSearchParams` bodies filled by their
own methods, such a body through an init object, and `GET` only for an
input proven to be no `Request` object) and row CP-1's guard on bound
bodies and headers (an object whose content a reference may change is not
read). No difference below comes from the Rust call precision changes.

The differences, all in calls the merged changes explain:

- langflow `src/frontend/src/utils/buildUtils.ts:431` (`GET eventsUrl`,
  through the wrappers `pollBuildEvents` and `customPollBuildEvents`) is
  linked again: the wrapper's init member `credentials:
  getFetchCredentials()` is now evaluated (row FI-16; the helper returns
  `"include"` or `undefined`). Its 2 links are the same links, to the same
  routes and tier, that the first extractors-65 run had and that were
  adjudicated correct; the source was read again, and they keep that
  verdict.
- langflow `src/frontend/src/controllers/API/agui/run-flow-bridge.ts:621`
  (`GET` of `/api/v2/workflows/{job_id}/events`) lost its link, which was
  correct: its `headers` object is a `const` that the function writes after
  its declaration (`headers["Last-Event-ID"] = lastEventId`), so row
  CP-1's guard leaves the method unknown and the call is `dynamic`. It is
  a new unlinked call in `src/`, adjudicated `missed`.
- Five unlinked calls whose `fetch` writes no method and whose input is
  not proven to be no `Request` object (row FI-19) are now shown without a
  method instead of `GET`, so their stored identity changed: langflow
  `docs/src/theme/DownloadableJsonFile.js:4` and
  `src/frontend/src/components/common/ImageViewer/index.tsx:72`, owncast
  `web/services/video-settings-service.ts:25` and its two
  `mockServiceWorker.js:238` copies, and seerr `public/sw.js:54`
  (`fetch(event.request)`). Each was `dynamic` before and is `dynamic`
  now; each keeps its verdict by call site.

No other link, call or status changed: every other link keeps its id,
route, tier and template and carries its verdict, and the status counts
of every corpus equal those of extractors-65. For langflow `src/` the two
changes cancel out (170 calls with a correct link, 2 missed), so every
recall figure on this page is unchanged. The run with the `fetchData`
declaration differs from its extractors-65 data file only in the three
owncast FI-19 calls above (28 links, all unchanged; recall 34.6%).

The hidden helper invocations were counted again from the stored `calls`
edges: the same helpers and sites (langflow 2, owncast 57 `fetchData`, 1
`fetchText`, 2 `getUnauthedData`, and `removeServer` used only as a
value).

Status counts (`extractors-67`), equal to those of extractors-65:

| corpus | client calls | linked | dynamic | unmatched | ambiguous | wrapper | test_only | generated |
|---|---|---|---|---|---|---|---|---|
| langflow | 596 | 563 | 26 | 5 | 0 | 2 | 0 | 0 |
| owncast | 198 | 25 | 10 | 2 | 0 | 15 | 0 | 146 |
| seerr | 220 | 172 | 20 | 22 | 3 | 3 | 0 | 0 |
| owncast, with the `fetchData` declaration | 255 | 28 | 51 | 2 | 13 | 15 | 0 | 146 |

Data files: [langflow](data/link-precision-langflow-extractors-67.jsonl),
[owncast](data/link-precision-owncast-extractors-67.jsonl),
[seerr](data/link-precision-seerr-extractors-67.jsonl) and
[owncast, declared](data/link-precision-owncast-extractors-67-declared.jsonl),
in the format of the `-extractors-65` files. Every carried verdict says
so in its `adjudication` field and keeps the earlier text after
"there:". The `-extractors-65` files stay as the record of that state.

## Re-measurement at extractors-65

Method. The three corpora were indexed at their pins the same way as
before (`GRAPHVEIN_SQLITE_PATH=<scratch>/<corpus>.db graphvein index
--repository <corpus> .` from the corpus root, fresh store, no
`graphvein.yaml`), with extractor version `extractors-65`, built from
Graphvein commit `419c7906514efeff46ba1b16c21d314de0e3ea9d`. Index exit 0
for all three; `git status --porcelain --ignored` of each corpus checkout
was empty after the runs; no corpus code was executed. Every stored
`calls_route` edge and every unlinked production client call was exported
with `link_precision.py export` and `unlinked`.

What changed in the product since the extractors-58 state: client calls
whose `fetch` init is a local `const` options object (rows FI-1 to FI-4 of
[client matching](../extract/clients.md)), environment base chains such as
`(process.env.A ?? process.env.B ?? "").replace(/\/$/, "")` (rows EB-2 to
EB-4), URLs whose query is appended after the path is fixed (rows QM-1 to
QM-5), FastAPI routers built by a factory function
([routes](../extract/routes.md), [ADR 0096](../adr/0096-fastapi-router-factories.md)),
and the precision corrections CP-1 to CP-6.

Adjudication:

- A link whose call, route and tier are unchanged keeps its verdict from
  the extractors-58 data file (363 links; field `adjudication`).
- The 404 new links (langflow 401: 373 documentation examples through the
  options object, 15 through environment base chains, 12 application-code
  links through query appends, 1 to the factory router; owncast 3: one
  options object, two page-origin URL objects with `searchParams` and an
  options object) were read against source and route, except 280
  versioned documentation copies whose file text up to the call line is
  identical to the current-docs file at the same relative path and whose
  link has the same target: those take that link's verdict, which was
  read. 124 new links were read directly. A seeded sample of 30 new links
  (seed 89) was read again: all correct.
- Trailing slashes: 69 new links go to routes registered with a trailing
  slash (for example `@router.post("/")` under the `/flows` router), and
  every one of their calls sends that same slash (`.../api/v1/flows/`). No
  link relies on FastAPI's trailing-slash redirect.
- Unlinked calls: every unlinked production call was adjudicated (langflow
  29, owncast 10, seerr 44; langflow 30 after the re-run below), so the
  recall strata are all censuses. A call
  adjudicated before keeps its verdict (4 langflow calls by call site,
  because their stored identity changed), except the 20 broken
  documentation requests above. Every call the earlier measurement had
  sampled as missed and that is no longer unlinked is now linked, except
  langflow's `custom-poll-build-events.ts:27`, which is now a wrapper whose
  invocation is linked. No call adjudicated as correctly unlinked became
  linked.
- The hidden helper invocations were counted from the stored `calls`
  edges to each helper and checked against the source text (owncast's two
  `fetchData` calls in `web/tests/` are test scope and not counted).

Re-run with the release build. The three corpora were indexed again the
same way with the `extractors-65` build of Graphvein commit
`60d5ef28b2ee50f9186ca85301a84e043371655b`, which adds the `fetch` init
member rows FI-5 to FI-14 of [client matching](../extract/clients.md)
(index exit 0 for all three, corpus checkouts clean after the runs). Every
verdict was carried over by link and by call site. The exports differ from
the first run in exactly two calls:

- langflow `src/frontend/src/utils/buildUtils.ts:431` (`GET eventsUrl`,
  through the wrappers `pollBuildEvents` and `customPollBuildEvents`)
  changed from `linked` to `dynamic`: the wrapper's `fetch` init sets
  `credentials: getFetchCredentials()`, a helper call that is not
  evaluated there, so the method is unknown. Its 2 links (to
  `GET /api/v1/build/{job_id}/events` and
  `GET /api/v1/build_public_tmp/{job_id}/events`, both adjudicated correct)
  are gone, and the call is a new unlinked call in `src/`, adjudicated
  `missed`. langflow: 566 links, `src/` recall 170 of 172.
- owncast `web/pages/admin/plugins.tsx:166` (`POST` upload to
  `/api/admin/plugins`) changed from `ambiguous` to `dynamic` (its init,
  with a `headers` object and a `FormData` body, is not proven harmless by
  those rows). It was a missed call before and still is; no
  figure changes.

The same change of the owncast call shows in the run with the `fetchData`
declaration (its data file updated the same way). seerr's data file is
identical, byte for byte. No other link, call or
status changed.

Status counts (`extractors-65`, release build):

| corpus | client calls | linked | dynamic | unmatched | ambiguous | wrapper | test_only | generated |
|---|---|---|---|---|---|---|---|---|
| langflow | 596 | 563 | 26 | 5 | 0 | 2 | 0 | 0 |
| owncast | 198 | 25 | 10 | 2 | 0 | 15 | 0 | 146 |
| seerr | 220 | 172 | 20 | 22 | 3 | 3 | 0 | 0 |
| owncast, with the `fetchData` declaration | 255 | 28 | 51 | 2 | 13 | 15 | 0 | 146 |

Script fix. Stores of this version no longer write a `scope` attribute
for production calls (only `test` is written), and `link_precision.py
export` copied the missing attribute as `null`, which `stats` did not
count as production, so every recall numerator printed 0. The export now
writes `production` when the attribute is absent (with a test); the
earlier data files are unaffected (their links carry `production`).

Data files: [langflow](data/link-precision-langflow-extractors-65.jsonl),
[owncast](data/link-precision-owncast-extractors-65.jsonl),
[seerr](data/link-precision-seerr-extractors-65.jsonl), and owncast with
the user declaration
([owncast, declared](data/link-precision-owncast-extractors-65-declared.jsonl)).
Each holds the summary (status counts and the hidden invocations), the
strata (one per top-level directory, each a census), every link with its
verdict, note and `adjudication`, and every unlinked production call with
its verdict, in the format of "Data files" below.

## First measurement and the fix (extractors-57, extractors-58)

Two measurements of the same three corpora at the same pins. The first
(extractors-57) is the published measurement. The second re-measures
after the class rules LF-1 to LF-3 of [client matching](../extract/clients.md#link-precision-rules-t034)
closed the three classes of false links it found (extractors-58, see
"Re-measurement after the fix" below).

| corpus | extractors-57: links | correct | wrong | precision [Wilson 95%] | false-link rate [Wilson 95%] | extractors-58: links | correct | wrong | precision [Wilson 95%] | false-link rate [Wilson 95%] |
|---|---|---|---|---|---|---|---|---|---|---|
| langflow | 167 | 167 | 0 | 100.0% [97.8%, 100.0%] | 0.0% [0.0%, 2.2%] | 167 | 167 | 0 | 100.0% [97.8%, 100.0%] | 0.0% [0.0%, 2.2%] |
| owncast | 59 | 47 | 12 | 79.7% [67.7%, 88.0%] | 20.3% [12.0%, 32.3%] | 47 | 47 | 0 | 100.0% [92.4%, 100.0%] | 0.0% [0.0%, 7.6%] |
| seerr | 184 | 174 | 10 | 94.6% [90.3%, 97.0%] | 5.4% [3.0%, 9.7%] | 174 | 174 | 0 | 100.0% [97.8%, 100.0%] | 0.0% [0.0%, 2.2%] |
| all three | 410 | 388 | 22 | 94.6% [92.0%, 96.4%] | 5.4% [3.6%, 8.0%] | 388 | 388 | 0 | 100.0% [99.0%, 100.0%] | 0.0% [0.0%, 1.0%] |

The fix removed exactly the 22 false links and no correct one; it added
no link. The price is recall on seerr: the three calls of class 2 are now
`ambiguous` (their serving routes are among the candidates), so seerr's
recall estimate moves from 95.0% to 93.5%.

The follow-ups (ADR 0085, "After the follow-ups" below) remove owncast's
25 links from committed bundler output, each a duplicate of a source
link: owncast 22 links, 22 correct (100.0% [85.1%, 100.0%]); langflow and
seerr are unchanged. The `-t034` data files hold this state; the owncast
table rows of the re-measurement section give the state before it.

**State after the follow-ups** (measured on `extractors-58`, the
follow-up build), from the `-t034` data files. The website's screenshots
come from a later build, whose per-category counts can differ by a few
calls:

| corpus | links | correct | wrong | precision [Wilson 95%] | false-link rate [Wilson 95%] |
|---|---|---|---|---|---|
| langflow | 167 | 167 | 0 | 100.0% [97.8%, 100.0%] | 0.0% [0.0%, 2.2%] |
| owncast | 22 | 22 | 0 | 100.0% [85.1%, 100.0%] | 0.0% [0.0%, 14.9%] |
| seerr | 174 | 174 | 0 | 100.0% [97.8%, 100.0%] | 0.0% [0.0%, 2.2%] |
| all three, extractors-58 state | 363 | 363 | 0 | 100.0% [99.0%, 100.0%] | 0.0% [0.0%, 1.0%] |

### Recall in application code at extractors-58

Application code is the source each repository ships as its application,
by top-level directory: langflow `src/` (its backend and frontend);
owncast `web/` (the frontend source; `static/` holds the build output
that `build/web/build.sh` writes from `web/`, plus service-worker
libraries); seerr `src/` (frontend), `server/` (backend) and `public/`
(its service worker `sw.js`). Left out are documentation (langflow
`docs/`, seerr `gen-docs/`), tooling scripts (seerr `bin/`) and committed
build output. State after the follow-ups, from the `-t034` data files:

| corpus | areas | production calls with a correct link | estimated missed calls | recall estimate [conservative 95%] |
|---|---|---|---|---|
| langflow | `src/` | 160 | 12 | 93.0% (all adjudicated) |
| owncast | `web/` | 22 | 5 | 81.5% (all adjudicated) |
| seerr | `src/`, `server/`, `public/` | 172 | 12 | 93.5% (all adjudicated) |

Recall is measured over the calls Graphvein recognises as client calls
(`fetch`, axios and the other clients of [client matching](../extract/clients.md));
a call through a helper it does not recognise is in no stratum and is not
counted. This matters for owncast: its admin console calls the API through
the helpers `fetchData` and `fetchText` of `web/utils/apis.ts`, 57 call
sites at the pin (56 `fetchData`, 1 `fetchText`; 53 of them under
`web/pages/admin/` and `web/components/admin/`; the helper file and its
tests not counted), and none of them is a client call. owncast's figure is
therefore an upper bound for its application code. Only the helper's own
`fetch` calls are counted, as correctly unlinked (generic helper).

Over all production calls, recall is 27.8% (langflow), 81.5% (owncast)
and 93.5% (seerr) (table "After the follow-ups" below). The gap is
langflow's `docs/` folder: 409 unlinked calls in documentation examples,
nearly all of which call the Langflow API through `fetch` with the
method in a separate options object and the base URL from
`process.env`, a form Graphvein does not resolve yet. The same estimator
prints this table, restricted to the calls under the named directories.
A sampled stratum that mixes them would be refused rather than split;
here every stratum lies wholly inside or outside them, or was
adjudicated in full:

```bash
python3 scripts/linkprecision/link_precision.py stats \
  docs/evidence/data/link-precision-{langflow,owncast,seerr}-t034.jsonl \
  --areas langflow=src --areas owncast=web --areas seerr=src,server,public
```

The 22 false links of the extractors-57 measurement fall into three classes:

1. **A literal external origin linked to a catch-all route (18 links, every
   link at confidence 0.7).** An absolute URL to another host, for example
   `https://api.github.com/repos/owncast/owncast/releases/latest`, matches a
   repository route that accepts any path: owncast's internal transcoder
   listener (`services/transcoder/fileWriterReceiverService.go:50`, a
   `net/http` `/` subtree root on a loopback port) or seerr's Next.js
   catch-all (`server/index.ts:270`, `server.get('*path', ...)`). The request
   goes to GitHub, jsDelivr, owncast.online, raw.githubusercontent.com or
   plex.tv, never to the repository. In both corpora every link of the
   `exact-origin-0.7` tier is false.
2. **A path parameter covering literal routes linked to a catch-all (3 links,
   seerr, 0.9).** `axios.get(`/api/v1/genres/${type}`)` with `type` being
   `'movie' | 'tv'` is served by the literal routes `GET /api/v1/genres/movie`
   and `/genres/tv`. A call parameter never matches a literal route segment,
   so the only remaining candidate was the catch-all, which the API router
   mounted before it shadows at runtime. `/api/v1/${type}/${tmdbId}` is the
   same case.
3. **A wrapper call bound to the wrong function in minified code (1 link,
   owncast, 0.9).** In a committed Next.js build chunk
   (`static/web/_next/static/chunks/362m0p_addvwa.js:9`), the call
   `f(window.innerWidth>=768)` calls a React `useState` setter. It was linked
   as `DELETE /api/admin/federation/servers/{id}`, because another
   function-local binding named `f` in the same file is a DELETE wrapper.

Without class 1, precision on the `exact-0.9` tier is 388 of 392 links
(99.0%).

## Corpora and pins

| corpus | repository | commit | why it is messy |
|---|---|---|---|
| langflow | `langflow-ai/langflow` | `504c02fc47e76087b82b0e7cbe4186e9cdd916d4` | React frontend and FastAPI monorepo: nested `APIRouter` prefixes (`/api` > `/v1` or `/v2` > module), routers mounted conditionally on feature flags, a shared axios instance, URLs built through a `getURL()` key table and helpers, hundreds of documentation examples |
| owncast | `owncast/owncast` | `b2c4e69553f87884c856a1a71147fe8138d21cc3` | Go chi server with oapi-codegen generated routes mounted under `/api/`, separate internal `net/http` listeners, a Next.js frontend, and the minified build output of that frontend committed under `static/web/` |
| seerr | `seerr-team/seerr` | `8331f36c919cf4af79ece4d308434fd8d7002390` | Express server with routers nested three levels deep, a router mounted under two prefixes (`/blocklist`, `/blacklist`), parameter routes beside literal ones, a Next.js catch-all after the API router, and many calls to external services |

Seerr is the third corpus because it has links in quantity (184) and a
different backend framework (Express) from the other two. A Tauri corpus
such as kftray was considered and left out: its links are IPC commands
(`invokes_command`), not HTTP `calls_route` links.

## Method

1. **Index.** Each corpus was indexed at its pin with Graphvein's own
   indexer, extractor version `extractors-57`, built from Graphvein commit
   `868e42a8bbe92bd885f6c105877f36417193b907` (its product code is identical
   to the main branch head at measurement time). For each corpus the command
   was `GRAPHVEIN_SQLITE_PATH=<scratch>/<corpus>.db graphvein index
   --repository <corpus> .`, run from the corpus root with no
   `graphvein.yaml` (so no `clients.base_paths`). Corpus code was read and
   never executed.
2. **Enumerate links.** Every stored `calls_route` edge was exported with
   `scripts/linkprecision/link_precision.py export`, together with its tier,
   its confidence and the path alternative that links. Tier names follow the
   [client matching](../extract/clients.md) confidences: `exact-0.9` (exact,
   no origin), `exact-origin-0.7` (exact, literal or assignment-derived
   origin) and `suffix-0.6` (suffix match, unresolved base). No corpus had
   more than 400 links, so **every link was adjudicated**, with no sampling.
   No corpus produced a `suffix-0.6` link.
3. **Adjudicate each link.** Links were adjudicated by an AI coding agent reading the source at each site; every verdict's evidence is recorded in the data files, so anyone can re-check it.
   The reading covers the call site (the method and the URL the request
   sends at runtime, including base URL, instance configuration, interceptors,
   wrappers and helper functions) and the route (its method and full path,
   with every router prefix and mount on the way, registration order where
   a parameter route could shadow a literal one, and trailing-slash forms).
   For minified build chunks the call site was read at the stored byte span.
   Verdicts:
   - `correct`: the request the call sends is served by the linked route;
   - `wrong` (false link): it is not, because the request goes to another
     host, another route serves it, or the site sends no such request;
   - `unverifiable`: the source does not determine the answer (for example
     a base URL from runtime configuration). No link needed this verdict.

   A link is judged on the request it sends. A route that is mounted only
   under a feature flag, or a test whose browser mock answers the request,
   still counts as `correct`, with a note. A FastAPI trailing-slash
   redirect would also have counted as served, but no link needed it, in
   this measurement or at extractors-65, extractors-67 and extractors-68 (see those sections).
4. **Recall side.** Production client calls without a link (status
   `dynamic`, `unmatched` or `ambiguous`; test-scope calls left out) were
   exported with `link_precision.py unlinked` and stratified by their
   top-level directory. Each sample was drawn with `link_precision.py sample
   --seed 32` (at most 100 calls per corpus, small strata in full):
   - langflow: all 19 `src/` calls and 81 of 409 `docs/` calls;
   - owncast: all 9 `web/` calls and 91 of 110 `static/` calls;
   - seerr: all 34 calls.

   Each sampled call is either `correctly_unlinked` (external API, generic
   helper whose URL is a parameter, arbitrary request, or no such route in
   the repository) or `missed` (a route in the repository serves the
   request). Recall is estimated as calls with a correct link divided by
   (those calls + estimated missed calls). The estimated missed calls are
   each stratum's population times its sampled missed share. The interval
   plugs in each sampled stratum's Wilson bounds, so it is conservative.
   A stratum adjudicated in full adds no sampling error.
5. **Report.** `link_precision.py stats
   docs/evidence/data/link-precision-{langflow,owncast,seerr}.jsonl` prints
   every table of this measurement from the data files. Precision is correct / (correct +
   wrong). The false-link rate and the unverifiable share are over all
   links. Intervals are Wilson 95% intervals.
   The current state's per-corpus rows are printed by
   `link_precision.py stats docs/evidence/data/link-precision-{langflow,owncast,seerr}-t034.jsonl`;
   its all-three row pools their links (363 correct of 363) and takes
   both intervals from the same script's Wilson function:
   `python3 -c 'import sys; sys.path.insert(0, "scripts/linkprecision"); import link_precision as lp; print(lp.interval(363, 363), lp.interval(0, 363))'`.

## Results per tier

| corpus | tier | links | correct | wrong | unverifiable | precision | false-link rate | unverifiable share |
|---|---|---|---|---|---|---|---|---|
| langflow | exact-0.9 | 167 | 167 | 0 | 0 | 100.0% [97.8%, 100.0%] | 0.0% [0.0%, 2.2%] | 0.0% [0.0%, 2.2%] |
| owncast | exact-0.9 | 48 | 47 | 1 | 0 | 97.9% [89.1%, 99.6%] | 2.1% [0.4%, 10.9%] | 0.0% [0.0%, 7.4%] |
| owncast | exact-origin-0.7 | 11 | 0 | 11 | 0 | 0.0% [0.0%, 25.9%] | 100.0% [74.1%, 100.0%] | 0.0% [0.0%, 25.9%] |
| seerr | exact-0.9 | 177 | 174 | 3 | 0 | 98.3% [95.1%, 99.4%] | 1.7% [0.6%, 4.9%] | 0.0% [0.0%, 2.1%] |
| seerr | exact-origin-0.7 | 7 | 0 | 7 | 0 | 0.0% [0.0%, 35.4%] | 100.0% [64.6%, 100.0%] | 0.0% [0.0%, 35.4%] |

Pooled over the three corpora: `exact-0.9` 388 of 392 correct (99.0%
[97.4%, 99.6%]), `exact-origin-0.7` 0 of 18 (0.0% [0.0%, 17.6%]).

## Recall

Recall counts only the calls Graphvein recognises as client calls; see
"The earlier measurement" above for owncast's helper calls, which are
not counted.

| corpus | stratum | unlinked calls | sampled | correctly unlinked | missed | missed share |
|---|---|---|---|---|---|---|
| langflow | docs | 409 | 81 | 1 | 80 | 98.8% [93.3%, 99.8%] |
| langflow | src | 19 | 19 | 7 | 12 | 63.2% (all adjudicated) |
| owncast | static | 110 | 91 | 64 | 27 | 29.7% [21.3%, 39.7%] |
| owncast | web | 9 | 9 | 4 | 5 | 55.6% (all adjudicated) |
| seerr | bin | 3 | 3 | 3 | 0 | 0.0% (all adjudicated) |
| seerr | public | 1 | 1 | 1 | 0 | 0.0% (all adjudicated) |
| seerr | server | 18 | 18 | 18 | 0 | 0.0% (all adjudicated) |
| seerr | src | 12 | 12 | 3 | 9 | 75.0% (all adjudicated) |

| corpus | production calls with a correct link | estimated missed calls | recall estimate [conservative 95%] |
|---|---|---|---|
| langflow | 160 | 416 | 27.8% [27.6%, 28.9%] |
| langflow, application code only (`src/`) | 160 | 12 | 93.0% |
| owncast | 47 | 38 | 55.5% [49.1%, 62.3%] |
| seerr | 172 | 9 | 95.0% |

The causes of the missed calls repeat across corpora:

- `fetch(url, options)` with the method in a separate `options` object
  (the method stays dynamic). This covers nearly all of langflow's
  documentation examples, which call the Langflow API with a base from
  `process.env`;
- URLs built with `let` and `+=`, query helpers such as `addQueryParams`,
  or `new URL(path, window.location...)` followed by `searchParams`;
- a call parameter that takes literal values (`/settings/${type}/test`
  with `type` either `radarr` or `sonarr`), which never matches literal
  routes;
- server-side calls to the repository's own server through a dynamic
  authority (`http://${getHostAndPort()}/api/v1/...`);
- in minified build output, multi-declarator `let` bindings and wrapper
  calls through them;
- routes that Graphvein does not extract, such as a FastAPI router created
  inside a factory function (langflow's `POST /api/v2/workflows`).

## Unknowns shown

Stored `client_call` statuses per corpus. Calls that are not `linked` are
shown as unresolved, not hidden.

| corpus | client calls | linked | dynamic | unmatched | ambiguous | wrapper | test_only |
|---|---|---|---|---|---|---|---|
| langflow | 594 | 165 | 423 | 6 | 0 | 0 | 0 |
| owncast | 200 | 59 | 120 | 0 | 1 | 20 | 0 |
| seerr | 220 | 182 | 20 | 15 | 0 | 3 | 0 |

## Data files

One JSON object per line, sorted keys:

- `record: "summary"`: the stored status counts, what was adjudicated and
  the sampling rule;
- `record: "stratum"`: the number of unlinked production calls per
  recall stratum;
- `record: "link"`: one per stored `calls_route` edge: `call_site` and
  `route_site` (file:line), `url_expression` (as stored), `url_built` (how
  the request URL is built, at most 120 characters), `linked_template`,
  `origin`, `wrapper`, `tier`, `confidence`, `route_method`, `route_paths`,
  `verdict` and `note`;
- `record: "unlinked"`: one per sampled unlinked call, with `stratum`,
  `status`, `templates`, `verdict` and `note`.

The `-extractors-65`, `-extractors-67` and `-extractors-68` files also carry `adjudication` on every link and
unlinked call (how its verdict was reached) and `hidden_invocations` in
the summary (helpers that are no client calls: function, file, production
and test invocation sites, note); there every unlinked production call is
a record, with the call's top-level directory as its stratum.

Files of the extractors-57 measurement: [langflow](data/link-precision-langflow.jsonl),
[owncast](data/link-precision-owncast.jsonl),
[seerr](data/link-precision-seerr.jsonl).

## Re-measurement after the fix

The three classes above became the class rules LF-1 to LF-3 of
[client matching](../extract/clients.md#link-precision-rules-t034): a call
with an origin nothing proves to be the server never takes a route without
a literal segment (LF-1); a final catch-all is only one candidate when a
call parameter stands where other routes have literal segments (LF-2); a
destructured binding shadows a wrapper's name, and a call is an invocation
of a wrapper only through the wrapper's own lexical binding (LF-3).

Method. The same corpora at the same pins were indexed the same way
(no `graphvein.yaml`) with extractor version `extractors-58`, built from
Graphvein commit `6ae2972c6aedfee0c8b9dca2c5e27770a606fcc1`. Every stored `calls_route` edge was exported
again. A link whose call, route and tier are unchanged keeps its verdict
from the first measurement (field `adjudication` says so); a new or
changed link would have been adjudicated afresh, but there was none: all
388 links of the re-measurement are links of the first one. The 22 links
the fix removed are the 22 false links. Calls that lost their link and are
still client calls form a new recall stratum per corpus, `T034 unlinked`,
adjudicated in full (owncast 11, seerr 10). The minified call of class 3
is no client call any more (no wrapper invocation), so it is in no stratum.
The other recall strata and their samples are unchanged: no sampled
unlinked call became linked. `link_precision.py stats
docs/evidence/data/link-precision-*-t034.jsonl` prints these tables.

| corpus | tier | links | correct | wrong | unverifiable | precision | false-link rate |
|---|---|---|---|---|---|---|---|
| langflow | exact-0.9 | 167 | 167 | 0 | 0 | 100.0% [97.8%, 100.0%] | 0.0% [0.0%, 2.2%] |
| owncast | exact-0.9 | 47 | 47 | 0 | 0 | 100.0% [92.4%, 100.0%] | 0.0% [0.0%, 7.6%] |
| seerr | exact-0.9 | 174 | 174 | 0 | 0 | 100.0% [97.8%, 100.0%] | 0.0% [0.0%, 2.2%] |

No corpus has an `exact-origin-0.7` link any more: in all three, every
link of that tier was class 1. Literal-origin links to routes with a
literal segment are kept; none occurs in these corpora.

| corpus | stratum | unlinked calls | correctly unlinked | missed |
|---|---|---|---|---|
| owncast | T034 unlinked | 11 | 11 (GitHub, jsDelivr, owncast.online) | 0 |
| seerr | T034 unlinked | 10 | 7 (GitHub, raw.githubusercontent.com, plex.tv) | 3 (class 2: now `ambiguous`, served by literal routes among the candidates) |

| corpus | production calls with a correct link | estimated missed calls | recall estimate [conservative 95%] |
|---|---|---|---|
| langflow | 160 | 416 | 27.8% [27.6%, 28.9%] |
| owncast | 47 | 38 | 55.5% [49.1%, 62.3%] |
| seerr | 172 | 12 | 93.5% |

| corpus | client calls | linked | dynamic | unmatched | ambiguous | wrapper | test_only |
|---|---|---|---|---|---|---|---|
| langflow | 594 | 165 | 423 | 6 | 0 | 0 | 0 |
| owncast | 199 | 47 | 120 | 11 | 1 | 20 | 0 |
| seerr | 220 | 172 | 20 | 22 | 3 | 3 | 0 |

Committed build output. owncast is the only one of the three corpora (and
of the 34 corpora Graphvein is tested on) with links whose call site is
committed minified build output (`static/web/_next/static/chunks/`). In
the first measurement 35 of its 59 links came from 29 such chunks; 32 of
them repeat a link of the source tree (same method, route and template up
to parameter names), and the 3 that did not were false (class 1 and 3).
After the fix 25 of its 47 links come from 21 chunks, and every one
repeats a source link: the build output adds no correct link, only
duplicates, and was the site of 11 of owncast's 12 false links.

### After the follow-ups (committed bundler output, ADR 0085)

The follow-ups to the fix store every framework's final rest-of-path
wildcard as `{*name}` (FastAPI's `{name:path}` included), apply LF-1 to
OpenAPI operations in the project link pass, stop a parameter's default
value from shadowing, show the assumption of a 0.7 link whose origin is
not proven, and stop linking the client calls of committed bundler output
([ADR 0085](../adr/0085-generated-bundle-output.md)). The three corpora
were indexed again the same way with the follow-up build (still
`extractors-58`). langflow and seerr are unchanged, link for link (same
ids, tier, confidence, template and route); langflow's
`/api/{_path:path}` reserve route is registered on a function parameter
`app`, which the FastAPI extractor does not resolve, so the path convertor
change does not reach it. owncast's 142 client calls in 62 chunks under
`static/web/_next/static/chunks/` now have status `generated`: its 25
links from 21 chunks are gone, and each of them duplicated a link of the
source tree to the same route. No other link changed or was added. The
owncast data file was updated to match: its links are the 22 source
links (verdicts unchanged), the summary records the new status counts and
the excluded output, and the bundle's unlinked calls left the recall
strata (they are not linked by design, so they are no misses; the
`unlinked` export skips status `generated`). The 13 unlinked production
calls that remain were all adjudicated before.

| corpus | links | correct | precision | production calls with a correct link | estimated missed | recall |
|---|---|---|---|---|---|---|
| langflow | 167 | 167 | 100.0% [97.8%, 100.0%] | 160 | 416 | 27.8% |
| owncast | 22 | 22 | 100.0% [85.1%, 100.0%] | 22 | 5 | 81.5% (all adjudicated) |
| seerr | 174 | 174 | 100.0% [97.8%, 100.0%] | 172 | 12 | 93.5% |

owncast's recall rises because the bundle's 27 sampled misses (calls a
chunk repeats from source) are no longer counted; its source calls are
linked as before. Status counts: owncast 199 client calls, 22 linked, 12
dynamic, 2 unmatched, 1 ambiguous, 20 wrapper, 142 generated.

Data files: [langflow](data/link-precision-langflow-t034.jsonl),
[owncast](data/link-precision-owncast-t034.jsonl),
[seerr](data/link-precision-seerr-t034.jsonl). Each holds the summary,
every link with its verdict and `adjudication`, the strata (the new one
included) and every adjudicated unlinked call, in the format above; a
`T034 unlinked` call also names its removed link (`previous_link`).

## Limitations

- Three corpora: about 400 links in the first measurement, 765 at
  extractors-65, 766 at extractors-67 and extractors-68, and 1,138 at
  extractors-69. The intervals are wide for the 0.7 tier (first
  measurement only) and for owncast. No corpus produced a suffix-tier link, so the
  `suffix-0.6` tier is not measured here.
- One adjudicator per measurement, reading the source. No program was run, so runtime
  facts that the source does not fix (deployment proxies, environment
  overrides of base URLs) were judged from the code as committed. At
  extractors-65, 280 versioned documentation links take the verdict of a
  text-identical current-docs link instead of being read one by one. The
  372 Python documentation links of extractors-69 were judged by a second,
  outside reviewer, with a verdict and its evidence for each link.
- A link counts as correct when the linked route serves the request the
  call sends. Whether the handler then succeeds (authentication, feature
  flags, validation) is not judged.
- Recall counts call sites, not edges. A call with two alternatives is one
  call. The recall estimate depends on which directories hold the
  unlinked calls. langflow's total is dominated by documentation examples,
  so the recall in application code is given first ("Recall in
  application code" above).
- Recall counts only recognised client calls. Calls through helpers
  Graphvein does not recognise are counted separately (owncast 61,
  langflow 2 at extractors-65, extractors-67 and extractors-68) and bound the application-code figures
  from below; they are not in any recall row.
- Owncast's committed build output repeats the same frontend modules in
  several chunks. Its links and misses are counted once per chunk, as
  stored.
