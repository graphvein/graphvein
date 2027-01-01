# Counts and samples (v0.4.5)

What Graphvein v0.4.5 (`extractors-73`) finds in public projects, and how its results
compare with the source code. The counts say what was found. They are no
share of what there is, and a sample says nothing about a project that is not in it.

## Counts in public projects

Each project was indexed once at the commit below, with the default settings and a new
index. No code of the projects was run.

| Project | Commit | Counted | Result |
|---|---|---|---|
| [dokploy](https://github.com/dokploy/dokploy) | `3c6d5f611` | tRPC procedures; linked calls of them | 652 procedures, 1,497 linked calls |
| the same | the same | login checks of its procedures | 643 seen, 0 none seen, 9 not known |
| [karakeep](https://github.com/karakeep-app/karakeep) | `7fb406c24d0f` | tRPC procedures; linked calls of them | 152 procedures, 853 linked calls |
| [T3 Code](https://github.com/pingdotgg/t3code) | `c2eb9cc731d8` | linked calls of Effect RPC procedures | 645 linked calls |
| [livestore](https://github.com/livestorejs/livestore) | `5f2ed24daad8` | the same | 81 linked calls |
| [bark](https://github.com/Makisuo/bark) | `609f672a7375` | the same | 78 linked calls |
| [goose](https://github.com/aaif-goose/goose) | `250d77def390` | Electron: messages sent to the main process; calls of its pages; each with its handler | 60 of 62 messages, 127 of 127 calls |
| [VoiceStudio](https://github.com/debpalash/VoiceStudio) | `c65a9f908ed0` | the same | 110 of 110 messages, 165 of 165 calls |
| T3 Code | as above | the same | 139 of 148 messages, 121 of 121 calls |
| [full-stack FastAPI template](https://github.com/fastapi/full-stack-fastapi-template) | `1762adac6` | login checks of 23 routes | 17 seen, 6 none seen, 0 not known |
| the same | the same | first entries of the section Security | 4 routes write to a table and no login check was seen; `compose.override.yml` publishes the database on port 5432 |
| [seerr](https://github.com/seerr-team/seerr) | `8331f36c9` | login checks of routes | 194 of 217 seen, 23 not known |
| the same | the same | outside systems the code calls | 12 hosts |
| [umami](https://github.com/umami-software/umami) | `559e3c607` | login checks of 203 routes | 189 seen, 7 none seen, 7 not known |
| [saas-starter](https://github.com/nextjs/saas-starter) | `6e33e58b1` | login checks of 10 server actions | 7 seen, 0 none seen, 3 not known |
| [wacrm](https://github.com/ArnasDon/wacrm) | `d5b642f01` | calls of SQL functions through the Supabase client | 21 of 22 linked |
| the same | the same | links from functions to the tables they read or write | 372 links |
| [chatbot-ui](https://github.com/mckaywrigley/chatbot-ui) | `81328b61d` | calls of SQL functions and links to storage buckets | 3 of 3 linked; 12 links to 5 buckets |
| [RuoYi-Vue](https://github.com/yangzongzhuan/RuoYi-Vue) | `e7e155063` | Spring MVC routes with a response in the API documentation | 132 of 147 |
| [ris-backend-service](https://github.com/digitalservicebund/ris-backend-service) | `9ac2fc31f` | decision records | 25 records: 21 accepted, 2 proposed, 2 superseded |
| [nginx-proxy-manager](https://github.com/NginxProxyManager/nginx-proxy-manager) | `04832b3f3` | frontend calls with a path, read through its request functions | 67 after five entries in `clients.wrappers`, 0 before |
| [hoppscotch](https://github.com/hoppscotch/hoppscotch) | `55908a76a` | what could not be read | 4 libraries, first NestJS with 126 files; 397 files in Vue and Svelte |
| [kaneo](https://github.com/usekaneo/kaneo) | `b832ab6ab` | what could not be read | 1 folder with 12 source files, left out because of its name |

The 1,412 links of langflow (939), seerr (346) and owncast (127) that were
[checked one by one](link-precision.md) for v0.4.3 are all in the index of v0.4.5. owncast has
2 more, both in its tests.

To count again, check a project out at its commit and run:

```bash
graphvein index
graphvein export routes . --format json --out routes.json
graphvein export security . --format json --out security.json
```

## Compared with lists made from the source

For these projects a list of what the source holds was written first, by reading it or with a
script or compiler, and then compared with the index. "Wrong" counts results that the source
does not support.

| Project | Commit | Listed from the source | Number | v0.4.4 | v0.4.5 | Wrong in v0.4.5 |
|---|---|---|---|---|---|---|
| [Ghost](https://github.com/TryGhost/Ghost) | `161d7cb4e42f` | Express routes | 417 | 1 | 336, without a full path | 0 |
| the same | the same | calls that the TypeScript compiler resolves | 25,924 | 17,122 | 23,554 | 0 |
| [langfuse](https://github.com/langfuse/langfuse) | `e20ec2b6bde7` | Next.js routes | 237 | 0 | 237, the start of the path not known | 0 |
| the same | the same | places that use a Postgres table | 2,340 | 444 | 2,058 | 0 |
| the same | the same | tRPC procedures that need a login: "seen" | 709 | 25 | 689 | 0 |
| the same | the same | files of tests and stories under names of the project's own | 409 | 0 | 406 | 0 |
| the same | the same | calls that the TypeScript compiler resolves | 48,888 | 39,374 | 46,341 | 0 |
| [Gitea](https://github.com/go-gitea/gitea) | `b45fa97e9d09` | route handlers with a caller or a place that hands them over | 1,405 | 69 | 1,398 | 0 |
| the same | the same | calls on a value of a known type | 21,945 | 20,844 | 21,837 | 0 |
| the same | the same | routes | 1,866 | 6 | 6, and 1,516 more counted with their file | 0 |
| [T3 Code](https://github.com/pingdotgg/t3code) | `c2eb9cc731d8` | calls that the TypeScript compiler resolves | 124,860 | 85,050 | 121,388 | 0 |
| the same | the same | routes in production code, written with Effect | 146 | 0 | 146 | 0 |
| the same | the same | MCP tools, written with Effect | 105 | 0 | 101, the files of the others named | 0 |
| [opencode](https://github.com/anomalyco/opencode) | `d2aa137c38f4` | routes written with Effect | 217 | 0 | 216, the file of the other named | 0 |
| [Cap](https://github.com/CapSoftware/Cap) | `540de8a3ab9f` | endpoints written with Effect | 218 | 0 | 218 | 0 |
| [kaneo](https://github.com/usekaneo/kaneo) | `b832ab6ab` | commands written with Effect | 105 | 0 | 105 | 0 |
| [seerr](https://github.com/seerr-team/seerr) | `8331f36c9` | calls in production code that the TypeScript compiler resolves | 2,724 | 1,152 | 2,050 | 0 |
| [AutoGPT](https://github.com/Significant-Gravitas/AutoGPT) | `a29762934bbf` | operations of its own OpenAPI file | 561 | 561 | 561 | 0 |
| the same | the same | routes drawn at random | 40 | 34 | 40 | 0 |

AutoGPT was chosen by a rule written down before anybody looked at it, and its lists were
closed before Graphvein ran. The other projects had shown gaps of v0.4.4, so their numbers say
what was corrected, not how a new project does.

## Results compared with the source

Results were drawn as samples and compared one by one with the source code at the
commit that was indexed. "Right" means that the source shows what the result says.

New in v0.4.5:

| Result | Projects | Compared | Right |
|---|---|---|---|
| Passwords and tokens found by their name, in code, build and deployment files: the place holds one | 20 | 60 | 46 |
| Role of a component on the map, projects chosen before they were read | 16 | 195 | 160 |
| Links from a page through the preload script to the main process (Electron) | 5 | 60 | 60 |
| Messages from the main process to a window (Electron) | 11 files | 60 | 59 |
| Links to a handler whose registration was not followed to the program's start (Electron) | 14 | 60 | 60 |

- 9 of the 14 wrong places of passwords are not counted any more, such as `NO-DEFINED` or an
  example that a script prints. The sample was not drawn again.
- Two of the 35 roles that were not right were stated as facts. The rules for facts were made
  stricter after that; the numbers are those of the first run.

From v0.4.4, by the rules of that release:

| Result | Projects | Compared | Right |
|---|---|---|---|
| Login check "seen" | 24 | 140 | 140 |
| Login check "none seen" | 22 | 40 | 40 |
| Login check "not known": the code it names can decide it | 22 | 20 | 17 |
| Links of tRPC calls | 11 | 104 | 102 |
| Effect RPC handlers and calls | 10 | 116 | 113 |
| Python: links to the table of an object that a session read and then changed, deleted or read again | 6 | 100 | 99 |
| Supabase calls of functions, edge functions, buckets and tables | 6 | 148 | 148 |
| Ports that Compose files publish, both samples | 25 | 44 | 44 |
| Outside systems the code calls | 17 | 62 | 62 |
| Calls listed with "address not known" | 17 | 20 | 11 |
| Routes without a caller found | 17 | 18 | 17 |
| Decision records: status, date, relations and the files they name | 6 | 119 | 105 |

- The samples of login checks held no project like langfuse. Read afterwards, it showed
  wrong results of v0.4.4: 9 routes that answer 401 were "none seen". v0.4.5 corrects these and
  the other cases that the [release notes](https://github.com/graphvein/graphvein/blob/v0.4.5/docs/releases/v0.4.5.md) name.
- A result that rests on an assumption names it.
- The samples of passwords that v0.4.4 published held tests, too, and are on
  [its page](counts-v0.4.4.md).

## Time and memory

`graphvein index` with a SQLite store on one Linux machine with 4 processors, v0.4.4 and v0.4.5 by turns,
other work on the machine. "First" is a new index, "unchanged" a run without a change, "one file" a run after
one function was added to one file. Means of the runs; the processor time is the better number.

| Project | Run | Runs | Processor time, s: v0.4.4 | v0.4.5 | Clock, s: v0.4.4 | v0.4.5 | Peak memory, MB: v0.4.4 | v0.4.5 |
|---|---|---|---|---|---|---|---|---|
| seerr | first | 3 | 23.7 | 26.1 | 12.4 | 13.9 | 347 | 352 |
| seerr | unchanged | 3 | 10.9 | 0.3 | 8.3 | 0.2 | 374 | 73 |
| seerr | one file | 3 | 12.1 | 13.0 | 8.2 | 9.0 | 374 | 365 |
| mall (Java) | first | 3 | 12.6 | 14.4 | 9.0 | 10.2 | 138 | 147 |
| mall (Java) | unchanged | 3 | 5.4 | 0.3 | 4.8 | 0.3 | 142 | 68 |
| mall (Java) | one file | 3 | 5.3 | 5.7 | 4.7 | 5.6 | 148 | 144 |
| dokploy | first | 3 | 44.7 | 47.5 | 27.1 | 27.0 | 554 | 585 |
| dokploy | unchanged | 3 | 16.8 | 0.4 | 12.8 | 0.3 | 636 | 115 |
| dokploy | one file | 3 | 19.1 | 18.9 | 14.8 | 12.2 | 647 | 605 |
| langflow | first | 2 | 230.7 | 279.7 | 96.9 | 128.3 | 1,935 | 1,987 |
| langflow | unchanged | 2 | 77.5 | 1.1 | 45.5 | 0.7 | 2,119 | 209 |
| langflow | one file | 2 | 95.7 | 109.8 | 59.4 | 62.0 | 2,152 | 2,149 |
| T3 Code | first | 1 | 761.9 | 786.4 | 301.4 | 301.1 | 6,176 | 7,388 |
| T3 Code | unchanged | 1 | 278.7 | 1.3 | 153.2 | 0.8 | 7,199 | 334 |
| T3 Code | one file | 1 | 317.7 | 348.0 | 162.2 | 183.0 | 7,048 | 7,883 |

The projects are at the commits above, mall at `dcaa93b31503` and langflow at `504c02fc47e7`. T3 Code has 11,947
files with its folder `.repos`.

