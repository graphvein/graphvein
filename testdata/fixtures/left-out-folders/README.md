# left-out-folders fixture

ADR 0144, rows CR-48 to CR-52 of `docs/contract/claims/couldnt-read.md`:
folders left out because of their name, and a `build` folder that holds
source and is read. All code is written for this fixture.

The folders are stored under names no ignore rule of this repository
matches. `scantest.Checkout` copies the fixture into a new Git checkout and
restores the names:

| Stored as | Name in the checkout |
|---|---|
| `_build` | `build` |
| `_dist` | `dist` |
| `_vendor` | `vendor` |
| `_agents` | `.agents` |
| `_repos` | `.repos` |

| Folder | Expected |
|---|---|
| `app/screens/build` | read; its call links to the route in `server/main.js` |
| `build` | left out, beside `package.json` |
| `src/vendor` | left out by its name |
| `static/dist` | left out by its name, holds a generated file |
| `tests/dist` | left out by its name, test code: not in production scope |
| `.agents` | an agent folder: named last, not counted |
| `.repos` | copies of other repositories: named last, not counted |
