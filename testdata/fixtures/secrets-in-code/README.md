# Credentials written in source code

One repository with a credential in every place a literal of the source or
of a configuration file can enter an index: call URLs, constants, connection
strings, defaults of options and columns, headers, documents and settings,
in every language Graphvein reads (ADR 0122).

No file here holds a credential. `{{P:label}}`, `{{R:label}}` and
`{{K:label}}` mark their places; `internal/secretmask/planted` copies the
tree and writes values made at run time there: `P` a word of letters, `R` a
random token, `S` one of 18 characters in the address of an environment
value, `H` 64 hexadecimal characters, `K` a random token in a route's own path, which stays visible
because it stands in the repository's route table. A second copy with
ordinary words shows that every link, confidence and count is the same.

`_env`, `_env.local`, `_gitignore`, `_Dockerfile` and `_compose.yml` get
their real names (`.env`, `.env.local`, `.gitignore`, `Dockerfile`,
`compose.yml`) in the copy.

`tools/` is a folder no deployment file builds: its Dockerfile's `ENV`, its
`.env` and a `.env.local` that Git ignores become `folder_environment`
nodes, and calls to it link by the address `graphvein.yaml` lists.
