# What a document names: tables and functions

ADR 0133, ADR 0138. `internal/mentions` finds what a document of the repository
names, without a model. Files, records, routes and services follow the rows
DR-N1 to DR-N7 of [decision-records.md](decision-records.md); the rows here add
tables and functions and come after them, for names in code marks that none of
those rows reads. The overview page uses them to choose the documents it hands
to an agent. Decision records do not state them yet.

| Row | Mentions | Only when | Else |
|---|---|---|---|
| MN-1 | table | the name in code marks is the name of exactly one table, as the schema writes it, with or without its schema. Inferred, assumption MN-V1 | MN-2 |
| MN-2 | function, class or command | the name in code marks ends with `()` or holds a dot, an underscore or an inner capital, and exactly one has it as its name or its qualified name. Inferred, assumption MN-V2 | MN-D |
| MN-D | everything else | no mention. A word outside code marks never counts, and a plain word in code marks (`save`) names no function | - |

Assumptions (confidence 0.3):

- **MN-V1:** The document means the table with that name.
- **MN-V2:** The document means the function, class or command with that name.
