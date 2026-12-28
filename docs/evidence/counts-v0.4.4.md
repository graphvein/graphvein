# Counts and samples (v0.4.4)

What Graphvein v0.4.4 (`extractors-72`) finds in public projects, and how samples of its
results compare with the source code. The counts say what was found. They are no
share of what there is, and a sample says nothing about a project that is not in it.

## Counts in public projects

Each project was indexed once at the commit below, with the default settings and a new
index. No code of the projects was run.

| Project | Commit | Counted | Result |
|---|---|---|---|
| [dokploy](https://github.com/dokploy/dokploy) | `3c6d5f611` | tRPC procedures; linked calls of them | 652 procedures, 1,497 linked calls |
| [karakeep](https://github.com/karakeep-app/karakeep) | `7fb406c24d0f` | the same | 152 procedures, 853 linked calls |
| [T3 Code](https://github.com/pingdotgg/t3code) without its folder `.repos` | `63ba0fd78c05` | linked calls of Effect RPC procedures | 643 linked calls |
| [livestore](https://github.com/livestorejs/livestore) | `5f2ed24daad8` | the same | 81 linked calls |
| [bark](https://github.com/Makisuo/bark) | `609f672a7375` | the same | 78 linked calls |
| [full-stack FastAPI template](https://github.com/fastapi/full-stack-fastapi-template) | `1762adac6` | login checks of 23 routes | 17 seen, 6 none seen, 0 not known |
| the same | the same | first entries of the section Security | 4 routes write to a table and no login check was seen; `compose.override.yml` publishes the database on port 5432 |
| [seerr](https://github.com/seerr-team/seerr) | `8331f36c9` | login checks of routes | 194 of 217 seen, 23 not known |
| [umami](https://github.com/umami-software/umami) | `559e3c607` | login checks of 203 routes | 189 seen, 7 none seen, 7 not known |
| [saas-starter](https://github.com/nextjs/saas-starter) | `6e33e58b1` | login checks of 10 server actions | 7 seen, 0 none seen, 3 not known |
| dokploy | as above | login checks of 652 tRPC procedures | 643 seen, 0 none seen, 9 not known |
| seerr | as above | outside systems the code calls | 12 hosts |
| [wacrm](https://github.com/ArnasDon/wacrm) | `d5b642f01` | calls of SQL functions through the Supabase client | 21 of 22 linked |
| the same | the same | links from functions to the tables they read or write | 372, against 9 in v0.4.3 |
| [chatbot-ui](https://github.com/mckaywrigley/chatbot-ui) | `81328b61d` | calls of SQL functions and links to storage buckets | 3 of 3 linked; 12 links to 5 buckets |
| [RuoYi-Vue](https://github.com/yangzongzhuan/RuoYi-Vue) | `e7e155063` | Spring MVC routes with a response in the API documentation | 132 of 147 |
| [ris-backend-service](https://github.com/digitalservicebund/ris-backend-service) | `9ac2fc31f` | decision records | 25 records: 21 accepted, 2 proposed, 2 superseded |
| [nginx-proxy-manager](https://github.com/NginxProxyManager/nginx-proxy-manager) | `04832b3f3` | frontend calls with a path, read through its request functions | 67 after five entries in `clients.wrappers`, 0 before |
| [hoppscotch](https://github.com/hoppscotch/hoppscotch) | `55908a76a` | what could not be read, first cause | 397 files in Vue and Svelte |
| [kaneo](https://github.com/usekaneo/kaneo) | `b832ab6ab` | what could not be read, first cause | 1 folder with 12 source files, left out because of its name |

The 1,412 links of langflow (939), seerr (346) and owncast (127) that were
[checked one by one](link-precision.md) for v0.4.3 are all in the index of v0.4.4, and it
has no others.

To count again, check a project out at its commit and run:

```bash
graphvein index
graphvein export routes . --format json --out routes.json
graphvein export security . --format json --out security.json
```

## Results compared with the source

Results were drawn as samples and compared one by one with the source code at the
commit that was indexed. "Right" means that the source shows what the result says.

| Result | Projects | Compared | Right |
|---|---|---|---|
| Login check "seen" | 24 | 140 | 140 |
| Login check "none seen" | 22 | 40 | 40 |
| Login check "not known": the code it names can decide it | 22 | 20 | 17 |
| Links of tRPC calls | 11 | 104 | 102 |
| Effect RPC handlers and calls | 10 | 116 | 113 |
| Python: links to the table of an object that a session read and then changed, deleted or read again | 6 | 100 | 99 |
| Supabase calls of functions, edge functions, buckets and tables | 6 | 148 | 148 |
| Passwords and tokens, first sample: the place holds one | 13 | 46 | 40 |
| Passwords and tokens, second sample: the place holds one | 12 | 66 | 63 |
| the same sample: the group of the file (code, deployment, CI, example, test) | 12 | 66 | 53 |
| Ports that Compose files publish, both samples | 25 | 44 | 44 |
| Outside systems the code calls | 17 | 62 | 62 |
| Calls listed with "address not known" | 17 | 20 | 11 |
| Routes without a caller found | 17 | 18 | 17 |
| Decision records: status, date, relations and the files they name | 6 | 119 | 105 |

- After the first sample of login checks the rules became stricter: 2 of the 40 "none
  seen" are "not known" now.
- Places of passwords are found by a name or by the format a service gives its tokens.
  In the second sample 57 of 60 places found by name held one. The 10 found by format
  in both samples all did.
- Most of the rules behind wrong results were corrected after each sample, or the form is
  no longer stated. Apart from the second sample of passwords, the corrected rules have
  not been compared again.
- A result that rests on an assumption names it.
