# Supabase functions, edge functions and storage

Graphvein links the calls of a Supabase JavaScript client to what they reach in
the repository (ADR 0130):

- `supabase.rpc('match_items', {...})` to the SQL function the migrations create;
- `supabase.functions.invoke('report')` to the edge function in
  `supabase/functions/report`;
- `supabase.storage.from('avatars').upload(...)` to the storage bucket the
  migrations or `config.toml` declare.

Calls on tables (`supabase.from('t').select()`) are in
[table access](table-access.md), the migrations themselves in
[schema](schema.md).

## Records

| kind | one per | where |
|---|---|---|
| node `db_function` | function a migration set holds at its end | the statement with its current body, also in `definition`: the creation or the last `CREATE OR REPLACE`; `created` names the creation, and `alters` edges the migrations after it. A replacement in another migration gives the node that file's identity; a comparison of two indexes takes both for one function by `created` |
| node `edge_function` | function the Supabase CLI deploys | its entry file |
| node `storage_bucket` | declared bucket | the inserting statement, or its table in `config.toml` |
| edge `calls_db_function` | caller and function | every call as evidence |
| edge `invokes_edge_function` | caller and edge function | every call as evidence |
| edges `reads_bucket`, `writes_bucket` | caller and bucket | every call as evidence |
| edge `runs_module` | edge function and its entry file | the file |
| edge `runs_function` | edge function and a function its entry file calls | every call as evidence |

`contains` leads from the migration, entry file or `config.toml` to the record,
and `alters` from each migration that changes it.

The caller's node carries the rest:

- `supabase_access`: one entry per link (`kind`, `target`, `rows`, `operations`,
  `methods`, `method_unknown`, `subpaths`, `regions`, `url_only`, `assumes`,
  `verification`).
- `supabase_access_unknown`: one entry per call that is recognised and not
  linked (`row`, `kind`, `name`, `line`, `span`, `reason`, `candidates`).

A `db_function` has `out_before_input` when an OUT parameter stands before an input
one, which the Supabase API cannot call.

A migration's `platform` attribute lists why its set may hold more than is
listed: `functions_not_listed` and `buckets_not_listed`.

## Assumptions

- **SB-V7** The Supabase API serves the function's schema, and the caller is allowed to run the function.
- **SB-V8** The edge function that runs under this name in the Supabase project is the one in this repository.
- **SB-V9** The Supabase project has the storage bucket that the migrations or `config.toml` declare.
- **SB-V10** Code outside this repository that calls the function, or creates the class, passes a client of the same Supabase project.

SB-V1 (the client talks to the migrated database) is in
[table access](table-access.md). A link has the confidence of its weakest assumption: 0.6
with SB-V7, SB-V8 and SB-V9, 0.3 with SB-V10. The bands count the different
things that the judged links name, because each assumption is about one of them:
19 functions (19 links), 7 buckets (19 links) and 14 edge functions (16 links), all right. The rows SB-K4 to SB-K8 also prove clients of
table calls; such a link keeps the confidence of table links, unless it rests on
SB-V10.

## Claim contract

| id | form | claim | refusal / unknown | assumptions |
|---|---|---|---|---|
| SB-K2 | an import specifier of a TypeScript file that names a Supabase JS package the way Deno does: `jsr:@supabase/supabase-js@2`, `npm:@supabase/supabase-js@2`, `https://esm.sh/@supabase/supabase-js@2`; or, in a file under `<project>/functions/`, a name that an import map there (`deno.json`, `import_map.json`) defines and every one that defines it gives such a specifier of one package | the npm package, so SB-K1's factories apply | any other URL, version pins in a path, `deno.jsonc`: the module as written | - |
| SB-K3 | a kept client: a module-level `let` without a value, or `null` or `undefined`, that the file writes only by `x = f(...)`, `x ??= f(...)` or `x \|\|= f(...)`, every written value a proven client of one schema | the binding is that client where it is read (a function that builds the client on first use and returns it) | any other write of the name in the file (a parameter's value, a destructuring, a loop head), a file with a syntax error, `eval` or `with`: as SB-K1's `let` | - |
| SB-K4 | a client handed over as a parameter: a parameter of a named function, or of one that React's `cache` wraps, that the function gives no other value; every call of the function outside tests passes a client that these rows prove, or leaves it out where the default value is one; at most four functions between the call and the client | the parameter is that client. Several creations count as one client where their schema is the same and their address comes from the same text or environment variable; their keys may differ, because the key decides what the caller may do, not which function, table or bucket is meant | nothing (`client_unproven`, with the place that decides it): no call; a call with another argument or a spread before it; a parameter given another value; the function used as a value, loaded at run time, called without an import, or named in a component file (`.vue`, `.svelte`, `.astro`, `.mdx`, `.html`); a method, a callback; different clients (address or schema differ, or the address is not read); too many functions; a client created in a directory of another project. An exported function of a published package (not `private`, with an entry point): the link rests on SB-V10 | SB-V10 |
| SB-K5 | a class field `this.K` that the class gives one value and otherwise only `null` or `undefined`: an initializer, one `this.K = ...` in any method, or a constructor parameter that every `new C(...)` gives a client (as SB-K4); the client may come from a loaded package (`const sdk = await import('@supabase/supabase-js')`, also through a function that returns what the loader handed to it gives) | the field is that client | given another value (a second value, a write of the member `K` on another object anywhere, `Object.assign(this, ...)`, a decorator, an accessor); another value that is no proven client; a related class (a superclass or subclass) unless the field is `#K`; a static member | - |
| SB-K6 | a client inside an object handed over as a parameter: `f({ supabase })` with `function f({ supabase })`, or `options.supabase` in the function; the object at the call is an object literal without a spread, or one that SB-K8 reads; else as SB-K4 | the member is that client | as SB-K4; another argument (an object without the member); given another value: a write of that member on any object in production code; a published package as in SB-K4 | SB-V10 |
| SB-K7 | a client out of a hook: `useMemo(() => <client>, ...)` or `const [client] = useState(() => <client>)` of React, a function wrapped by React's `cache`, and several functions that each return the result of the next (a hook that returns the application's client); at most four | the result is that client | a state with a setter, `useRef`, a context value, a `Proxy`, a function that is not written in place, too many functions: as SB-K1 | - |
| SB-K8 | a client in the object that a function of the repository returns (`const ctx = await requireUser()`), read as `ctx.supabase` or destructured by a `const`, also through several functions; every returned object is a literal without a spread that holds a proven client under that name, or does not have the name | the member is that client (where the object does not have it, the call fails) | another result (an object that is not read, a member that is no proven client); a written member (`x.supabase = ...` in production code); a constant of a module; too many functions (more than four) | - |
| SB-P1 | the Supabase project of a file: a directory `supabase` with `config.toml`, a Supabase migration set or an edge function; the nearest one at or above the file within its package, else the one project inside the package, else the nearest above the package | the project whose migrations, edge functions and buckets the file's client uses | no project: unknown `no_schema_source`; several projects: unknown `project_ambiguous` with their directories; a project elsewhere in the repository only (another application's, an example's): unknown `project_elsewhere` with its directory | - |
| SB-F1 | the functions a Supabase migration set holds at its end: `CREATE [OR REPLACE] FUNCTION`, followed through `ALTER FUNCTION ... RENAME TO` and `SET SCHEMA`, `ALTER SCHEMA ... RENAME TO`, `DROP FUNCTION`, `DROP ROUTINE` and `DROP SCHEMA`; an unqualified name is created in `public`, or in the first schema of a `search_path` set earlier in the same file, and looked up along that path; `ALTER TYPE`, `DOMAIN`, `TABLE`, `VIEW` or `SCHEMA ... RENAME TO` and `SET SCHEMA` rename the types in the signature | one `db_function` per function: schema, name, parameters (name, type, default, variadic), result, language, security, whether it is a trigger function, the place of the statement with its current body and of the one that created it | code the pass cannot read, a statement that could not be read, `CREATE EXTENSION` (its schema), a function created by code of the set (its name): the set's list is marked incomplete (`functions_not_listed`); a statement that may drop, rename or move a function (`DROP ... CASCADE` of something it depends on: a type of its signature, a name in a parameter default or a SQL-standard body, also through a view, domain, composite type, child table or function of the set; code of the set): the function stays with `uncertain`; so does every function before code that cannot be read, unless all that code is SQL or PL/pgSQL, bodies it reaches through a name in a constant, a trigger or a default included; none of its words and decoded constants is `function`, `routine`, `procedure`, `schema` (each except after `ON` or `IN`), `owned`, `extension` or `cascade`; and every `EXECUTE` runs a string constant, `format('<constant>', ...)`, or constants joined only with `quote_ident(...)` and `quote_literal(...)`, where the constant starts each statement, no word is part constant and part value, `%s` stands only for the name of an object, and no called function is a value; code that may rename a type: the functions that use one stay with `uncertain`; a view or event trigger that runs such code: every function before a statement that may run it; a top-level `ROLLBACK`: what its file created before it stays with `uncertain`, and the list is marked incomplete; `CREATE PROCEDURE`, `CREATE AGGREGATE`, functions in `pg_temp`: no record | - |
| SB-R1 | `<client>.rpc('<fn>', <args>?, <options>?)` on a proven client, the name a literal or a bounded const (a const of the module, imported, or of the function around the call), schema `public` or the client's `db.schema` | `calls_db_function` to the one function of that schema and name; of several overloads, the one whose parameters the names of the literal `args` select as PostgREST does (every required parameter sent, no unknown name; else, for a request with a body, one function with a single unnamed json or jsonb parameter), an argument that may be undefined counted both ways, one that is `undefined` not at all, no `args` as an empty object, a list by its first object; `methods`: `POST`, or `GET` / `HEAD` from a literal `get: true` / `head: true` | no such function: unknown `function_unresolved`, or `function_list_incomplete` where the list is; `function_uncertain`; only functions the client cannot call through PostgREST (a trigger function, a parameter without a name that is not the only one of type json or jsonb and has no default, an OUT parameter before an input one): `function_not_exposed`; several possible definitions: `ambiguous_overload` with them; written `args` (none, or a literal without spread and computed key) that no definition takes, because a required parameter is missing or a name is no parameter: `arguments_do_not_fit` with the definitions; a project without migrations, or whose files were not read as migrations: `no_schema_source` | SB-V1, SB-V7 |
| SB-R2 | `<client>.schema('<s>').rpc('<fn>', ...)` | as SB-R1 in schema `s` | non-literal schema: unknown `function_dynamic` | SB-V1, SB-V7 |
| SB-R3 | `.rpc(<non-literal>)` on a proven client | nothing | unknown `function_dynamic`, candidates the schema's functions | - |
| SB-R4 | `<x>.rpc('<fn>')`, `x` no proven client, in a package that declares a Supabase JS package or in an edge function | nothing | unknown `client_unproven`, candidates the project's functions of that name | - |
| SB-E1 | the edge functions the Supabase CLI deploys: each directory `<project>/functions/<slug>` with an `index.ts`, and each config key `[functions.<slug>]` of `config.toml` with its `entrypoint` read from the project directory (default `functions/<slug>/index.ts`); `slug` matching `^[A-Za-z][A-Za-z0-9_-]*$` | one `edge_function` per slug at its entry file, with `verify_jwt` and `enabled = false` as written (a disabled one has a record and is not deployed) | an entrypoint that names no scanned file: the record is at the config key, `entry_unresolved`; a directory without `index.ts` and without a config key: none (the CLI skips it); a `config.toml` that cannot be read: diagnostic `supabase_config_unread` | - |
| SB-E2 | `<client>.functions.invoke('<name>', <options>?)`, the name as in SB-R1 | `invokes_edge_function` to the project's function of that slug; `methods` from a literal `options.method`, else `POST`; a literal `region` kept | no such function: unknown `edge_function_unresolved` with the project's functions; `enabled = false`: `edge_function_disabled` with it; a `config.toml` that cannot be read (it may name another entry file or disable the function): `edge_function_list_incomplete`; a method that is not a literal: `method_unknown`, the link stays | SB-V8 |
| SB-E3 | a name `'<slug>/<rest>'` | as SB-E2, with `<rest>` as subpath (the client puts the name into the URL as written) | an invalid name (`?`, `#`, a slug the CLI refuses): unknown `edge_function_unresolved` | SB-V8 |
| SB-E4 | `functions.invoke(<non-literal>)` on a proven client; `functions.invoke('<name>')` on any other receiver | nothing | unknown `edge_function_dynamic` with the project's functions; `client_unproven` (packages as in SB-R4), candidate the function of that name | - |
| SB-E5 | the entry file of an edge function: the calls of its module code outside named functions; inside inline functions only where each function around the call is an argument of a call (the handler of `Deno.serve`, a middleware) or is called where it is written; and a function it hands to `Deno.serve` or to `serve` of the Deno standard library | `runs_module` from the edge function to the file, and `runs_function` to each called function of the file, or imported from the repository | any other callee (a member, a parameter, a package's function), a call in a function that is only stored: nothing | - |
| SB-S1 | the storage buckets a project declares: rows of `INSERT INTO storage.buckets (id, ...) VALUES (...)` with a literal `id` in its migrations, less those a `DELETE ... WHERE id = '...'` removes, and `[storage.buckets.<name>]` in `config.toml` | one `storage_bucket` per id (both sources: the migration's record, `declared_in` naming both); `public` when literal | other rows, `INSERT ... SELECT`, another statement on `storage.buckets`, code the pass cannot read: the list is marked incomplete (`buckets_not_listed`); a bucket that code, `storage.delete_bucket` or a `ROLLBACK` may have removed (code that cannot be read: as in SB-F1, with `storage.buckets`, a function or a constant that names a bucket instead of the words, and a `DELETE`, `TRUNCATE`, `UPDATE` or `MERGE` whose table is a value that may be `storage.buckets`): `uncertain` | - |
| SB-S2 | `<client>.storage.from('<bucket>').<op>(...)`, the name as in SB-R1; also a const bucket (`const b = <client>.storage.from('<bucket>')`) used in the same function | `writes_bucket` for `upload`, `uploadToSignedUrl`, `createSignedUploadUrl`, `update`, `move`, `copy`, `remove` (write); `reads_bucket` for `download`, `list`, `info`, `exists`, `createSignedUrl`, `createSignedUrls` (read) and `getPublicUrl` (url only: it sends no request); `copy` and `move` with a literal `destinationBucket` write that bucket, and `copy` then only reads its own | a bucket the project does not declare: unknown `bucket_unresolved`, or `bucket_list_incomplete`; one a migration may have deleted: `bucket_uncertain`; a `destinationBucket` or third argument that is not literal: `bucket_dynamic` beside the link of the own bucket; another method: `storage_op_unread`; no method in the expression or function: `builder_unread` | SB-V9 |
| SB-S3 | `.storage.from(<non-literal>)` on a proven client; `.storage.from('<bucket>')` on any other receiver | nothing | unknown `bucket_dynamic` with the project's buckets; `client_unproven` (packages as in SB-R4), candidate the bucket of that name | - |
| D | `.auth.*`, `.channel(...)`, `storage.createBucket` and the other bucket administration, `storage.vectors`, `storage.analytics`, a `FunctionsClient` built directly, `supabase-py`, `supabase-dart`, requests to `/rest/v1/rpc/...` or `/functions/v1/...` by other clients, functions known only from generated types | nothing | always | - |

## Reasons

A reason is one of these codes, followed by a short explanation:
`no_schema_source`, `project_ambiguous`, `project_elsewhere`,
`function_unresolved`, `function_list_incomplete`, `function_uncertain`,
`function_not_exposed`, `ambiguous_overload`, `arguments_do_not_fit`,
`function_dynamic`, `edge_function_unresolved`, `edge_function_list_incomplete`,
`edge_function_disabled`, `edge_function_dynamic`, `bucket_unresolved`,
`bucket_list_incomplete`, `bucket_uncertain`, `bucket_dynamic`,
`storage_op_unread`, `builder_unread`, `client_unproven`.

## Verification

- **Calls.** Every linked call of the fixtures runs through the real client
  library with a `fetch` that records the request and sends nothing: path, method
  and schema header must match the link. Checked with `@supabase/supabase-js`
  2.39.3, 2.48.1 and 2.119.2.
- **Functions.** `TestSupabaseRPCOracle` (opt-in) runs the fixture's migrations on
  PostgreSQL 17 and sends the recorded requests to PostgREST, which must run the
  linked definition and refuse the calls Graphvein leaves open. The overload rule
  follows PostgREST's source (`findProc`, the same in v12.2.12 and v13.0.8).

SB-E1 follows the source of the Supabase CLI (v1.226.5 and v3.4.0), which deploys the same
set in both.
