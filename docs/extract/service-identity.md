# Service identity

T119, ADR 0107 (accepted); the shared unreleased extractors-69 (this
change: "service identity facts"; extractors-70 adds the image build
records of rows KS-19 to KS-21); contract v1 unchanged (the node kinds
below are extensible kinds, their attributes additive). The claim rows are
the SI table of [the outbound HTTP claim contract](../contract/claims/outbound-http.md);
this page lists the reading rows the identity pass implements
(`internal/extract/identity`, `ReadRows`), audited in the T119 task record
(internal): Compose environment precedence, env files and interpolation
(CE), Kubernetes Service names and container environment (KS).
`TestReadRows` keeps this table and the code 1:1; `TestIdentityFixture`
reaches every row a fixture can reach on `testdata/fixtures/outbound-identity`
(golden `outbound-identity.golden.json`).

The pass reads the retained sources at link time (compose files, the
command sources that name compose files, Dockerfiles, every YAML file and
`Chart.yaml`), and the env files Compose would read: committed ones from
the sources, local ones (ignored by Git or by the project's ignore rules)
from the working tree. Its output is cached in the shared re-index cache
(pass `identity`): the key covers the keyed sources, and the entry
records every env file and template it looked up with its content hash,
so a changed local file is read again.

## What is stored

Values are read only to resolve which service or host a variable names.
Every value passes the secret classifier (table "Environment files" of the
claim contract, rules SEC-0 to SEC-5); a value is stored only as the parts
of a host, `host:port` or plain `http`/`https` URL the classifier keeps
(scheme, host, port, path). A single-label host is stored only when it
names a Compose service or Kubernetes Service of the repository or, under a
key that names an address (SEC-7's last words, such as `USER_HOST`), a
folder that holds a Dockerfile or package manifest: such a name is in the
repository already. Every
other value is stored as its kind (`other`, `empty`) and the rule that
withheld it: a SEC rule, `not_a_host`, `names_no_service` or
`substitution` (a Dockerfile `ENV` value using variable substitution).
An image reference interpolated from `.env` is stored as the SHA-256 of
its name and tag only (for the join of row KS-6). A local file's content is
never stored: an entry names the file it came from (shown as "local, not
committed").

## Nodes

**`compose_identity`** (level 3), one per service of a Compose project:
the directory's default file and its override (Compose's default
discovery), or any other compose file on its own. Identity
`compose_identity:<first file defining the service>#<service>`.

| attribute | content |
|---|---|
| `service`, `files`, `project_dir` | the service, the project's files, the folder whose `.env` Compose reads |
| `image`, `image_name`, `image_tag` | as written and split (not split when interpolated) |
| `image_name_sha256`, `image_tag_sha256`, `image_dotenv` | an image interpolated from the committed `.env`: digests only |
| `gateway` | `nginx`, `envoy`, `traefik`, `haproxy`, `caddy` or `httpd` (Apache) when the image, or the Dockerfile's base image, is that gateway's official image (row SI-G4) |
| `build_context`, `build_dockerfile`, `build_dockerfile_dotenv` | the resolved build paths (the Dockerfile defaults to the context's `Dockerfile`), after interpolation from the committed `.env` |
| `folder`, `folder_rule` | the service folder: the build context when no other service of the project builds from it (`context`), else the folder of the service's Dockerfile when that is unique (`dockerfile`, assumption SI-V7); null otherwise |
| `extends`, `extends_file`, `extends_file_unread` | only on a service with `extends`: the service it names, that service's file when another one is named (resolved), and `true` when that file does not resolve inside the repository. What the service inherits is not read (CE-U) |
| `ports`, `ports_unread` | the container ports (`ports` targets and `expose`), and whether an entry is not read |
| `dotenv` | the project `.env`: `{path, state, templates}` |
| `env_files` | each `env_file` entry: `{as_written, path, required, state, templates, format_refused, path_unresolved, file, line}`; `state` is `committed`, `local`, `absent` or `unread` |
| `blocked_by` | required env files the reader could not read: a key no other source sets may be set by them |
| `env` | one entry per key of the container's environment by Compose's precedence, then the Dockerfile `ENV` of keys Compose sets nowhere |
| `examples` | keys the real files leave unknown that a template standing for an absent env file resolves (row SI-12) |
| `dockerfile_env` | the Dockerfile whose `ENV` was read |

An environment entry: `{name, layer (environment, env_file, image), file,
line, bare, set, value, withheld, dotenv, dotenv_vars, shell, local,
example, failed, uncertain}`. `shell` lists variables no file read sets
(the value is what Compose gives when the shell does not set them either);
`dotenv` names the `.env` a variable came from (SI-V8); `uncertain` marks a
key an unread env file after it could set again.

**`kubernetes_service`** (level 3), one per Service object:
`{name, namespace, selector, selector_given, ports [{port, target_port,
name, protocol}], type, headless}`.

**`kubernetes_workload`** (level 3), one per Deployment, StatefulSet,
DaemonSet, ReplicaSet, Job, CronJob or Pod: `{workload_kind, name,
namespace, pod_labels, containers}`; a container is `{name, image,
image_name, image_tag, env, blocked_by}`, its `env` entries `{name, source
(value, config_map, env_from, secret, runtime), config_map, file, line,
value, withheld, unread}`, resolved against the repository's ConfigMaps.

**`image_build`** (level 3), one per image a skaffold.yaml artifact
(row KS-19) or a build command (KS-20) builds: `{image (as written),
repository, tag (null for skaffold, which tags the image itself), folder,
source (skaffold, build_script), line, unread}`; `repository`, `tag` and
`folder` are null and `unread` names the form when the build is not read.

**`helm_chart`** (level 3), one per `Chart.yaml`: `{chart_dir, templates,
env_names}`. Templates are never rendered; `env_names` are the literal
container variable names the templates give, so a call whose variable
only a chart sets is `helm_not_evaluable`.

**`kubernetes_ingress`** (level 3), one per Ingress object (row SI-G5):
`{name, namespace, class, rules [{host, paths [{path, type, service,
port, unread, config}]}], default_backend, unread}`; `unread` names an
API version other than `networking.k8s.io/v1`, a controller annotation
that can rewrite, redirect or split a request, or an Ingress with only a
`defaultBackend`.

**`gateway_routes`** (level 3), one per Compose service whose image, or
its Dockerfile's base image, is a gateway's official image (row SI-G4):
`{service, compose_file, gateway, config_files, table, template,
entrypoint, static}`.
`table` is the routing the gateway readers (`internal/extract/gateway`)
built from the files the container loads, or `unread` with the form that
stops it and its audit row:

- nginx (rows NG of the gateway audits in the T119 task record (internal)): the files the
  Dockerfile copies from the build context and the Compose bind mounts put
  under `/etc/nginx` (a mount hides what the image holds under its
  target), the image's own `nginx.conf` and `conf.d/default.conf` where
  nothing replaces them, `include` expanded in file order, and
  `templates/*.template` rendered by the image's template step (only the
  variables the container's environment defines). A custom entrypoint, a
  command other than `nginx` or one with `-c` is not read.
- Envoy (rows EV): the bootstrap file the command loads (`-c`,
  `--config-path`, the image's default `/etc/envoy/envoy.yaml`), or the
  file an `envsubst < template > file` step of the Dockerfile's shell-form
  entrypoint renders (every placeholder substituted; an undefined variable
  becomes empty). `dynamic_resources`, RDS and HTTP filters that can
  reroute are not read.
- Traefik (rows TR): the static configuration in the command's flags
  (entry points, the Docker, Swarm and file providers, `exposedByDefault`,
  an overridden default rule); the router, service and middleware labels
  of every service of the Compose project (after Compose interpolation;
  `deploy.labels` only with the Swarm provider) and the YAML documents of
  the file provider the gateway mounts. A static configuration file,
  another provider and TCP routers are not read.

A template variable is substituted only with a value of the gateway
service's Compose environment (`environment`, `env_file`, `.env`, not a
local file, not the image's `ENV`) that the secret classifier keeps and
that is a port number or a host, `host:port` or URL (a single-label host
only when it names a service or, under a key that names an address, an
application folder); any other value is replaced by a marker
that makes every route, listener or cluster using it not read. `template`
names the rendered file, the renderer and each substituted variable with
its kept value and the file that set it (assumption SI-V20).

An nginx image with its own entrypoint is read when the entrypoint is a
script of the closed statements EP below; `entrypoint` names it. `static`
is the files side of an nginx service that serves files of the repository
(rows NG-S): `{port, published, port_unread, locations, copies, written}`, or
`{unread, from}`. `port_unread` is a `ports` entry whose container port the
repository does not give.

A `location` with `proxy_pass` is read (NG-18) when every other directive in
it, in its `server` and in `http` is of a closed list that lets an ordinary
request reach the upstream with its method and path: connection, header,
body, response, log and TLS settings, variables, limits on rate and size.
`return`, `deny`, `limit_except`, `try_files` (in the location), `internal`,
`proxy_method`, `proxy_cache` and any directive outside the list leave the
location unread, by name.

A login check (NG-19) is read as a condition of the request: `auth_basic`
with a written realm, and `auth_request` with a literal path that a location
of the same server answers, set in the location or inherited from `server`
or `http` (the innermost of each kind counts, `off` ends it). A request that
passes reaches the upstream as it was sent, so the route holds under
assumption SI-V22, which names the line of each check. `auth_request_set` is
read too; a variable in `proxy_pass`, a `rewrite` or an `if` leaves the
location unread as anywhere. A variable in the realm or the path,
`auth_request_set` on `$args` or `$limit_rate`, and `satisfy any` are not
read. A static location behind a login check serves its files as they are.

Configs, secrets and tmpfs mounts at, under or above a gateway's
configuration folder, and `volumes_from`, leave the gateway unread.

## Rows

| id | form | outcome |
|---|---|---|
| CE-1 | `environment` literal | the container's value (fact) |
| CE-2 | `environment` bare key | resolved from `.env` (SI-V8); a key `.env` does not define is `dotenv_key_undefined` |
| CE-3 | `env_file` | read when no `environment` entry sets the key |
| CE-4 | several `env_file` entries | in order, later files override earlier ones |
| CE-5 | `env_file` path | relative to the compose file's folder |
| CE-6 | required `env_file` absent | the keys it could set are unknown (`env_value_not_found`), unless its template stands for it (SI-12) |
| CE-7 | optional `env_file` absent | ignored |
| CE-8 | env file bare key | resolved from the project environment, then the service's `environment` |
| CE-9 | env file value unquoted or double-quoted | interpolated (project environment, `environment`, earlier keys) |
| CE-10 | single-quoted value | literal |
| CE-11 | dotenv syntax | comments, `export`, `=` or `:`, inline ` #` comments, quotes, escapes; a file Compose's parser refuses is unread |
| CE-12 | command-line choices (`run -e`, `--env-file`, `-f`) | not in the repository; SI-V1 names the project used |
| CE-13 | compose interpolation `${X}`, `$X` | from `.env` (SI-V8); a variable no file sets reads as the shell's |
| CE-14 | project directory | the first compose file's folder |
| CE-15 | `.env` naming `COMPOSE_FILE` in another folder | flagged by the deploy reader (`dotenv_compose_file`), not followed |
| CE-16 | modifiers `:-`, `-`, `:+`, `+`, `:?`, `?`, `$$` | Compose's semantics; a `?` form with its variable missing fails the value |
| CE-17 | Dockerfile `ENV` | only for a key Compose sets nowhere, final stage and the stages it builds from (row SI-13) |
| CE-18 | `env_file` `format` other than the default | refused (unread) |
| CE-19 | local env files | read at indexing, never stored (SI-10) |
| CE-20 | a value the classifier withholds | never stored, shown or used (`value_withheld`) |
| CE-21 | env files beside the code: `.env`, `.env.local`, `.env.<mode>`; no example, sample or template | what a program loads itself, for a caller of the folder (`folder_environment`); not in the image when the `.dockerignore` of the build context leaves the file out and no bind mount brings it back (`ignored_env_files`) |
| CE-U | `extends`, `include`, profiles, a compose file Compose refuses | not read; a service with `extends` states the service it names (`extends`) |
| KS-1 | bare Service name | the Service of the caller's namespace (SI-V15) |
| KS-2 | `S.ns`, `S.ns.svc`, `S.ns.svc.<domain>` | the Service `S` of namespace `ns` |
| KS-3 | no `metadata.namespace` | caller and Service must both have none or the same literal one |
| KS-4 | URL port | must be one of the Service's ports (`port_mismatch`) |
| KS-5 | Service selector | must select exactly one workload (equality selectors); none or no selector: `service_folder_unknown` |
| KS-6 | workload image to folder | the folder the repository builds the image from: the one Compose service that builds the image and names it with its `image`, a skaffold.yaml artifact (KS-19) or a build command (KS-20); every source that builds the image must give the same folder, and a folder another image is built from too is no image's folder, nor is a skaffold or build command folder that row KS-22 refuses (registry images no source builds: `service_folder_unknown`); every link through it names SI-V17 with its source (the Compose file, or the file and line of the artifact or command) |
| KS-7 | `env[].value` | the container's value |
| KS-8 | `$(VAR)` references | replaced by earlier `env` entries; `$$` is a literal `$` |
| KS-9 | `configMapKeyRef` | the ConfigMap's literal value when every definition in the repository agrees |
| KS-10 | `envFrom` `configMapRef` | every valid key, with its prefix |
| KS-11 | the same key from several sources | `env` over `envFrom`, the last `envFrom` source over earlier ones |
| KS-12 | Secrets | never opened (`value_withheld`); `envFrom` a Secret makes unknown keys unknown |
| KS-13 | `fieldRef`, `resourceFieldRef` | runtime values, not read |
| KS-14 | `<SVC>_SERVICE_HOST` | the Service of that name in the caller's namespace (SI-V16) |
| KS-15 | the same workload in several manifests | every variant that sets the variable must agree, else `identity_ambiguous` |
| KS-16 | Helm templates | not rendered (`helm_chart` node, `helm_not_evaluable`); `env_names` are the names of the templates' container variables and the keys of templates and `values*.yaml` written like a variable |
| KS-17 | kustomize overlays | not rendered; a complete object in an overlay is a variant (KS-15) |
| KS-18 | Ingress | recorded as not read (a gateway reader's row) |
| KS-19 | `skaffold.yaml` (or `skaffold.yml`) build artifacts | every `Config` document of an audited apiVersion (`skaffold/v1beta5` to `v1beta17`, `v1`, `v2alpha1` to `v2alpha4`, `v2beta1` to `v2beta29`, `v3alpha1`, `v3`, `v4beta1` to `v4beta14`: the versions whose `Artifact` has `image` and `context` with the default `.`): an artifact's `image` (a repository; skaffold tags it and rewrites the manifests that name it, so any tag matches) is built from its `context` relative to the file's folder (skaffold runs from there), with the docker builder written or by default; a `docker.dockerfile` (relative to the context, as every audited schema says) not in the top folder of the context, another builder (`bazel`, `buildpack`, `buildpacks`, `custom`, `jib`, `jibGradle`, `jibMaven`, `kaniko`, `ko`, `plugin`), a profile that sets `build` or patches a path under `/build`, another apiVersion, a context outside the repository, absolute, expanded or naming no folder, and an image with a tag or that the grammar refuses are recorded as not read (`unread`) |
| KS-20 | `docker build`, `docker image build`, `docker builder build`, `docker buildx build` (and `b`) in a committed `*.sh` script or a Makefile recipe | each literal `-t`/`--tag` (also `-t=`, `--tag=`, `-tNAME`) is built from the one context argument, a literal relative folder of the repository, resolved from the command's working folder (`internal/extract/shellcmd`: a literal relative `cd` is followed; a directory change it cannot follow makes the later commands Lost; the script's folder and the repository root must give the same folder; a Makefile recipe line is its own shell, and with `.ONESHELL` (anywhere in the makefile) the recipe is one shell, so a `cd` moves its later lines; where the reading is not known (a makefile that includes another, a `.mk` file, a conditional inside a `.ONESHELL` recipe) every command the two readings place differently is Lost); a `-f`/`--file` Dockerfile (relative to the working folder, docker/cli `GetContextFromLocalDir`) that is not in the top folder of the context, read from standard input, absolute or expanded; options outside the audited list (docker/cli v29.10.1 and docker/buildx v0.39.1: the value options `--add-host`, `--allow`, `--annotation`, `--attest`, `--build-arg`, `--build-context`, `--builder`, `--cache-from`, `--cache-to`, `--call`, `--cgroup-parent`, `--cpu-period`, `--cpu-quota`, `--cpu-shares`/`-c`, `--cpuset-cpus`, `--cpuset-mems`, `--file`/`-f`, `--iidfile`, `--isolation`, `--label`, `--memory`/`-m`, `--memory-swap`, `--metadata-file`, `--network`, `--no-cache-filter`, `--output`/`-o`, `--platform`, `--policy`, `--print`, `--progress`, `--provenance`, `--resource`, `--sbom`, `--secret`, `--security-opt`, `--shm-size`, `--ssh`, `--tag`/`-t`, `--target`, `--ulimit`; the flags `--check`, `--compress`, `--disable-content-trust`, `--force-rm`, `--load`, `--no-cache`, `--pull`, `--push`, `--quiet`/`-q`, `--rm`, `--squash`), a tag or context the shell expands, a URL or `-` context and a Lost working folder are recorded as not read |
| KS-21 | image references | compared as the image reference grammar normalises them: the registry is the first path component when it holds `.` or `:`, is `localhost` or has an upper-case letter, else `docker.io` (`index.docker.io` is `docker.io`), whose one-component names gain `library/`; the tag is `latest` when none is written; a digest, a `$` and a name the grammar refuses are not compared |
| KS-22 | a build folder holding other services | a skaffold artifact's or build command's folder that is the repository root, or that holds the folder of a Compose service, a listener (LP rows) or another image build, joins no image (KS-6: `service_folder_unknown`): which of its folders the image's code comes from needs the Dockerfile's COPY sources, which no row reads |
| KS-U | other kinds (CRDs, Istio objects) | not read |
| SI-folder | service folders | build context, else the Dockerfile's folder (SI-V7), else none |
| SI-G4 | gateway services | a call to one is `gateway_not_read` until a gateway reader reads its routing |
| SI-12 | templates (`<file>.example`, `.sample`, `.template`, `.dist`) | a template stands for its absent file in the example evaluation; a key only it resolves links under SI-V13 |
| NG-S1 | an nginx service (row SI-G1) with one `server` and one plain port, and its `location` blocks with a prefix or `=` match, an absolute `root` and no `alias`; `try_files` only when it starts with `$uri` | the location answers a URL with the file `root` + URL; stored as `static.locations` when repository files lie there |
| NG-S2 | the directives of the configuration are of a closed list that changes neither the choice of the file nor its bytes; `ssi` is on the list (a page's includes are read by the reader of the page) | the file is served as it is |
| NG-S3 | the image's last stage as committed: `COPY` of literal build context paths without an ignore file, no `RUN` but `chmod` and `mkdir -p`, `COPY --from` and `ADD` only to `/tmp` and nginx's modules folder; then the service's bind mounts, a mount over a copied folder replacing it | `static.copies`: which repository file or folder lies at which container path, a later one over an earlier |
| NG-S4 | a served file the entrypoint wrote (rows EP) | `static.written`: the repository files its content comes from, or that it is unknown |
| NG-SU | anything else in the Dockerfile, a build target, a volume, config, secret or tmpfs mount over the folder, `volumes_from`, a `.dockerignore`, a configuration NG-S1 or NG-S2 does not read | `static.unread` names it and `static.from` the repository's files the service may hold; no page is proven served |
| EP-1 | the entrypoint is `[script, arguments]` or `[sh, script, arguments]`, the script a file of the build context that begins with a `sh` or `bash` line; `set` with `-e`, `-u`, `-x`, `-o pipefail` | the script is followed from the image's files |
| EP-2 | `X=value`, `export X=value`, `export X` | the variable; a script that sets a variable its template uses is refused |
| EP-3 | `if`, `elif`, `else` and `[ ... ] && command` on a `[ ]` or `[[ ]]` test | a test of the script's own arguments (`-n "$1"`, `-z "$1"`, in quotes or in `[[ ]]`: without quotes `[ -n ]` is true) is decided by the `CMD` or Compose `command`; every other test takes both ways, and every way must leave the same routing and static files |
| EP-4 | `echo`, to the output or to a file outside `/etc/nginx` | the file's content is unknown |
| EP-5 | `$(...)` of commands that only read (`curl` without an output option, `grep`, `cut`, `head`, `tail`, `tr`, `wc`, `cat`, `date`, `hostname`, `echo`, `printf`) | an unknown value |
| EP-6 | `cp` and `mv` of one file | the file, where it is known; a file the repository does not hold is refused under `/etc/nginx` and a served folder |
| EP-7 | `chmod` to a readable mode, `mkdir -p` | nothing |
| EP-8 | `envsubst < template > file`, with or without the list of variables | the template with the listed variables (all without a list) replaced as a template of the nginx image is, the image's `ENV` filling a name Compose sets nowhere (row CE-17); a variable outside the list stays |
| EP-9 | `sed -i 'N,Md' file` on a known file whose deleted lines hold no `server`, `location`, `proxy_*` or other routing word; `sed -i 's/a/b/' file` on a file outside `/etc/nginx` | the lines removed; the file's content changed |
| EP-10 | `cat - nginx.conf << END > file` with only `load_module`, `env` and comment lines, before the image's own `nginx.conf` | the lines before the file |
| EP-11 | `nginx -g "daemon off;"`, with `exec` or without, or `exec "$@"` with that command | nginx starts with these files; every way through the script must reach it |
| EP-U | any other statement, a loop, a function, a pipeline, a command the lists do not name | refused: the gateway stays `gateway_not_read`, naming the line |
| LP-1 | Python listen calls: `uvicorn.run(app, port=N)`, Flask `app.run(port=N)`, aiohttp `web.run_app(app, port=N)` (a literal port, or the literal default of an `os.getenv("PORT", "N")` read; else the library's default port) | a `service_listener` of the call's folder (the listeners of code are read once, before any call is placed) |
| LP-2 | command lines of known servers (uvicorn, gunicorn, hypercorn, granian, daphne, flask, fastapi, next, vite, http-server, serve) in a `Procfile`, `package.json` scripts, systemd `ExecStart`, pm2 JSON or YAML apps, a Dockerfile's final-stage `CMD` and `ENTRYPOINT`: `--port N`, `--port=N`, `-p N`, `--bind host:N`, a `PORT=N` prefix, else the program's default | a `service_listener` of the folder of the module an ASGI or WSGI target names (`pkg.main:app`), else the configuration's folder |
| LP-3 | Dockerfile final-stage `EXPOSE` | a `service_listener` of the Dockerfile's folder |
| LP-4 | Compose published ports (`"8001:8000"`, a range, long form `published`) | the service listens on the host port outside its container (`published_ports`) |
| LP-5 | a committed `.env` `PORT=N` | a `service_listener` of the `.env` file's folder |
| LP-6 | JavaScript and TypeScript, outside tests: `<server>.listen(<number>)`, `.listen(process.env.X \|\| <number>)` (or `??`), or a const holding one, on a name bound to a call or an import | a `service_listener` of the file's application folder (the file's own folder where that is the repository root) |
| LP-7 | Go, outside tests: `http.ListenAndServe(":<number>", ...)` and `ListenAndServeTLS` of `net/http` | as LP-6 |
| LP-U | a port that is not a literal number, pm2 JavaScript configurations, other programs | not read |

**`service_listener`** (level 3), one per listen port a program of the
repository is configured with (rows LP-1 to LP-7): `{port, folder,
source (code, command, dockerfile_expose, dotenv), detail, line}`, with
`default_of` for a port that is a variable's default: a listener whose variable
something sets is not used, and one of rows LP-6 and LP-7 has its line in
the span only;
`folder` is null when the module a command names is not in the
repository. A `compose_identity` node also carries `published_ports`
(`"<host>:<container>"`) and `network_mode`; with a published port that
is not a literal `published_ports_unread` (a variable on the host's side
leaves the container's port known), and with a bind mount of a repository
folder that holds code, beside its own folder, `mounts`.

**`folder_environment`** (level 3), what a folder sets for the code in it:
`{folder, source (dockerfile, dotenv), env}`, `env` as in `compose_identity`
(names, and of a value only a host, a port and a path). `dockerfile` is the
`ENV` of an application folder's Dockerfile (row CE-17), only where no Compose
service is built; `dotenv` the folder's env files (row CE-21). It decides
whether a code default is used ("When a code default is used" in the
[outbound claim contract](../contract/claims/outbound-http.md)).

**`application_folders`** (level 3), at most one: `{folders}`, the folders
with a Dockerfile or a package manifest, stored where a rule asks for the
application of a caller. A `compose_identity` node can also carry
`container_name`, `works_in` (the mounted folder that is its `working_dir`) and
`ignored_env_files` (env files its build context leaves out).

## Local hosts

A loopback host is the caller's own machine (developer decision
2026-12-13). Inside a Compose container (the caller's file in a service
folder of a service without `network_mode: host`), a port the service
declares or one of its folder's listeners uses is a call to itself (row
SI-14, assumptions SI-V1 and SI-V18); another port is unplaced
(`localhost_in_container`). Outside a container, and for
a container engine's name for its machine (`host.docker.internal`,
`gateway.docker.internal`, `kubernetes.docker.internal`,
`host.containers.internal`), private IP addresses and `.local` or `.lan`
names from anywhere, the call links to the one service listening on that
port on the host: a Compose published port, a `network_mode: host`
service's port, or a listener of a folder no container builds (row
SI-15, assumption SI-V18 naming the source). Several services or none:
unplaced (`local_port_not_unique`) with the candidate service folders
for the Help kind. A local host is never public and never an external
system. A local host from a deployment value (Compose `environment`, env
files) stays `loopback_host` (not read yet).

## Resolution

`identity.NewModel(nodes)` reads the stored nodes; `Model.Resolve(Query)`
answers, for a caller file and a literal host or an environment variable
(whole base or host only, with its literal default), the SI row that
decides: a placement on a service folder (`Endpoint`, minus the folders of
other services inside it), an external host, or `unplaced` with its reason;
with the filled assumption texts and the confidence and band of the
evidence band rule. The Compose projects that apply to a caller are those
with a service folder holding the caller's file; every project must give
the same answer (a project where the host names no service gives none),
else the identity is ambiguous. `Model.ResolveInService` answers for a
variable read in a named Compose service. `Model.Hop` follows a placement
on a gateway (SI-G4) with the path the gateway receives: the gateway's
table picks the route (port, Host, path), the upstream host is placed by
SI-1 on the gateway's Compose files (and followed again when it is itself
a gateway), and the placement becomes SI-G1, SI-G2 or SI-G3 on the
upstream's folder with the forwarded path (`GatewayPath`), naming the
caller's sets, SI-V9 (SI-V20 for a rendered template) and the upstream's
sets at the lowest of their bands. Any form the table does not read, a
route the gateway answers itself (a redirect, static files, no route) and
an upstream that is not placed keep SI-G4 with the form (`GatewayForm`). The rows
the caller owns (declarations SI-D and SI-4, documentation examples SI-7)
are applied before. `Model.Page` places a page's request on the gateway
that serves the page (row SI-P1, assumption SI-V21) as the caller of `Hop`;
`Model.PageServers` lists the gateways with `static` files.

## Oracle

`bash scripts/oracle/compose_env.sh --scratch DIR` loads the documented
precedence cases, the reader's own cases and the fixture's Compose
projects with compose-go v2.16.2 (Apache-2.0), with and without a shell
environment, and `TestComposeEnvOracle` compares every key of every
service: the reader must give compose-go's value without a shell, and mark
as shell-dependent every value the shell changes. Never run by CI.
The entrypoint rows (EP) are checked against real bash and envsubst:
`GRAPHVEIN_ENTRYPOINT_ORACLE=<folder of envsubst> go test
./internal/extract/identity -run TestEntrypointOracle` runs our own scripts
in a temporary tree with a stand-in for nginx, with and without the files
and variables their conditions test. Every run must end in a state the
reader gives. Run of 2026-12-22 (envsubst 0.21): 12 scripts, 72 runs, no
disagreement. Never run by CI.
The directives beside `proxy_pass` (NG-18) are checked against nginx:
`GRAPHVEIN_NGINX_ORACLE=<nginx binary> go test ./internal/extract/gateway
-run TestNginxForwardOracle` starts nginx on the loopback address with each
directive of the list, in every block nginx accepts it in, and compares the
method and path of four requests at the upstream. Run of 2026-12-22 (nginx
1.24.0): 582 configurations, no disagreement; 28 directives of modules or
versions that build lacks were not run. The login checks (NG-19) run with and
without credentials, four requests each: with them the upstream receives the
request as it was sent, without them nothing. Run of 2026-12-23: 24
configurations, no disagreement. Never run by CI.
Kubernetes has no runnable oracle here (no cluster); the documented
examples of the Kubernetes pages (dependent variables, Service variables)
are fixture cases.
