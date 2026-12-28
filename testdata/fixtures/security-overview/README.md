# security-overview fixture

Rows SO-1 to SO-8, SO-12 to SO-14 and SO-19 to SO-25 of
`docs/contract/claims/security-overview.md` with the forms each refuses.
Golden: `testdata/fixtures/security-overview.golden.json` (the attribute
`secret_places`, the Compose services' ports).

`judged/` holds the forms a judge found wrong in public repositories: names whose
last word is no secret, references and hints, and files whose folder or use says
their group: a test in the name of a file, an env file the Makefile copies to
`.env`, and the description of an API that a tool wrote into a program. One YAML file there is
named by the workflow only; naming it here too would change its group.

Every made-up value starts with or holds `planted`: the test looks for that
word in everything the index run writes. Private keys and tokens in the form of
a service are built by the test and stand in no file here.

Stored under inert names, so that the repository's own index states nothing
from them: `_compose.yml`, `_compose.override.yml`, `tests/_compose.yml`,
`stack/_compose.yml`, `stack/_compose.override.yml`, `stack/_compose.bound.yml`,
`_env`, `_env.example`, `judged/_env.docker`, `_Dockerfile`, `_github/`. The test restores the names
without the underscore (`.env`, `.github`).
