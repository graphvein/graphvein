# help-env-sides fixture (T123 review fixes)

Environment base questions whose calls run on a server, in the browser,
or both (rows HR-5, HR-41, HR-42, HR-45 and HR-46 of
`docs/contract/claims/help-read-more.md`). Synthetic. `posts/index.js` and
`moderation/index.js` are Express route files (server-side calls);
`client/src/App.js` is browser code; `eventbus` (FastAPI) is a Compose
service published on port 4005 of the machine, serves `POST /events` and
`GET /events`, and every Express service serves `POST /events` too.

| expression | calls | example value |
|---|---|---|
| `process.env.EVENTS_API` | two server-side (`POST /events`), one browser (`GET /events`) | `http://localhost:4005` |
| `process.env.AUDIT_API` | one server-side (`POST /events`) | `http://localhost:4005` |
| `process.env.PAY_API` | one server-side (`POST /v1/charges`) | `https://api.paysvc.net` (an external system) |

`TestQuestionsEnvBaseSides` (internal/server) checks that each value
preset's gain is its preview's change count, the question's gain is its
best preset's, the answer text and the preview note state each side's
rule, and that changing or removing an applied declaration previews the
links and external systems the next index run removes.

Inert names: `_compose.yml` is restored as `compose.yml` (Compose builds
`eventbus`: its service is a preset), `posts/_env.example`
and `moderation/_env.example` as `.env.example`.
