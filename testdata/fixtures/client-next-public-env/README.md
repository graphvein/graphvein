# Next.js public env fixture (T125 NE)

Rows NE-1 to NE-R6 and NE-D of `docs/extract/clients.md`, "Next.js
public env values (T125 NE)". `app/` is a Next.js app (pages router)
whose `utils/apis.js` reads `process.env.NEXT_PUBLIC_*` in the owncast
shape and in each refused form; `refused/` is an app whose `next.config.js`
has an `env` key; `cfgrequire/`, `cfgspread/`, `cfgfunc/`, `cfgphase/`,
`envlink/` and `envuncommitted/` are the T125 review fixes' apps (one call
each). `TestNEContract` (`internal/index`) checks every call
against its row, the golden, that every row's branch reports, and the
warm replay. `TestNENextBuildOracle` runs `next build` on `app/` at the
pinned Next.js installations `GRAPHVEIN_NEXT_ORACLE` names and compares
every inlined value with the string the client bundle holds.

The tests make `envlink/.env.production` a symlink to `linked.env` in
their copy (a directory of that name where the system refuses symlinks;
either is row NE-R2), and in the copy each oracle build uses.

Inert names (the tests restore them in a temporary copy):
`app/_env.local` is `app/.env.local` and `app/_gitignore` is
`app/.gitignore` (which ignores `.env*.local`, so the local file is read
from the working tree as a local file, row NE-3); `envuncommitted/_gitignore`
is `envuncommitted/.gitignore` (which ignores `.env.production`).

| Site | Row | Outcome |
|---|---|---|
| `app/pages/index.jsx:4-5` | NE-1 (`.env.production` `/`, joined without a slash) | `/api/admin/status` GET, `/api/admin/config` POST, 0.3, NE-V1 |
| `app/pages/index.jsx:6` | NE-2 (`.env` `/api`) | `/api/items` 0.3, NE-V1 |
| `app/pages/index.jsx:7` | NE-3 (`.env.local` `/local`) | `/local/items` 0.3, NE-V2 |
| `app/pages/index.jsx:8-15` | NE-R6, NE-R2, NE-R5, NE-R2, NE-R1 (Dockerfile `ARG`), NE-R6, NE-R3, NE-D | as before T125 |
| `app/utils/unbuilt.js:3` | NE-R4 | dynamic |
| `refused/pages/index.jsx:3` | NE-R1 (`env` key) | dynamic |
| `cfgrequire/pages/index.jsx:3` | NE-R1 (the config requires `./next.shared`, which defines `env`; `next build` inlines `/other`) | ambiguous |
| `cfgspread/pages/index.jsx:3` | NE-R1 (the config spreads an imported repository module, which defines `env`; `/other`) | ambiguous |
| `cfgfunc/pages/index.jsx:3` | NE-R1 (the config exports a function spreading a local call whose computed keys define `env`; `/other`) | ambiguous |
| `cfgphase/pages/index.jsx:3` | NE-1 (a phase function of the read config forms) | `/api/items` 0.3, NE-V1 |
| `envlink/pages/index.jsx:3` | NE-R2 (`.env.production` is a symlink to `linked.env`, which Next.js follows: `/other`) | ambiguous |
| `envuncommitted/pages/index.jsx:3` | NE-3 (`.env.production` ignored by the app's `.gitignore`, read from the working tree) | `/other/items` 0.3, NE-V2 |
| `app/scripts/dev.sh`, `release.sh` | a dev script naming `NEXT_PUBLIC_API_HOST` (no build place: comments name no command); a release script running `npm run build` with `NEXT_PUBLIC_RELEASE` (a build place) | - |
