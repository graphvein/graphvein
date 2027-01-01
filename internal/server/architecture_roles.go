package server

import (
	"fmt"
	"maps"
	"path"
	"regexp"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/clients"
	"github.com/graphvein/graphvein/internal/extract/identity"
	"github.com/graphvein/graphvein/internal/extract/notread"
	"github.com/graphvein/graphvein/internal/extract/packages"
	routepaths "github.com/graphvein/graphvein/internal/extract/routes"
)

// This file gives every component of the architecture view its role and its
// layer (ADR 0156, rows CR and CL of docs/contract/claims/architecture-graph.md):
// what a component is in the system (a web app, a server, a package), read
// from what it starts, deploys, handles and declares. A role is one closed
// row with the facts it rests on; a component no row covers has the role
// "unknown" and says so. The kinds (CK rows) stay as they are: they say what
// was found in a component's code, a role says what the component is.

// roleRows are the role rows in the order they are tried; the first that
// holds gives the role.
var roleRows = []archRow{
	{ID: "CR-U1"},
	{ID: "CR-T1"}, {ID: "CR-T2"}, {ID: "CR-T3"}, {ID: "CR-T4"}, {ID: "CR-T6"},
	{ID: "CR-N1"}, {ID: "CR-D1"},
	{ID: "CR-A1"}, {ID: "CR-A2"}, {ID: "CR-A3"}, {ID: "CR-A4"}, {ID: "CR-A5"}, {ID: "CR-A6"},
	{ID: "CR-I1"}, {ID: "CR-T5"},
	{ID: "CR-P1"}, {ID: "CR-S1"}, {ID: "CR-S2"}, {ID: "CR-S3"},
	{ID: "CR-W1"}, {ID: "CR-W2"}, {ID: "CR-W3"}, {ID: "CR-C1"}, {ID: "CR-S4"},
	{ID: "CR-P2"}, {ID: "CR-UO"}, {ID: "CR-I2"}, {ID: "CR-UD"},
	{ID: "CR-D2"},
}

// The roles.
const (
	roleWebApp     = "web_app"
	roleDesktop    = "desktop_app"
	roleMobile     = "mobile_app"
	roleWebsite    = "website"
	roleServer     = "server"
	roleWorker     = "worker"
	roleService    = "service"
	roleGateway    = "gateway"
	roleCLI        = "cli"
	roleInfra      = "infrastructure"
	roleNative     = "native_module"
	rolePackage    = "package"
	roleTooling    = "tooling"
	roleTests      = "tests"
	roleExample    = "example"
	roleDatabase   = "database"
	roleQueue      = "queue"
	roleExternal   = "external_system"
	roleNotKnown   = "unknown"
	roleRepository = "repository"
)

// roleLabels are the words of the roles, the same in the app, the MCP
// answers and the exports.
var roleLabels = map[string]string{
	roleWebApp: "Web app", roleDesktop: "Desktop app", roleMobile: "Mobile app", roleWebsite: "Website",
	roleServer: "Server", roleWorker: "Worker", roleService: "Service", roleGateway: "Gateway",
	roleCLI: "CLI", roleInfra: "Infrastructure", roleNative: "Native module", rolePackage: "Package",
	roleTooling: "Tooling", roleTests: "Tests", roleExample: "Example",
	roleDatabase: "Database", roleQueue: "Queue", roleExternal: "External system",
	roleNotKnown: "Role not known", roleRepository: "Other repository",
}

// The layers, from top to bottom.
const (
	layerApps      = "apps"
	layerClients   = "client_packages"
	layerBackend   = "backend"
	layerPackages  = "packages"
	layerData      = "data"
	layerExternal  = "external"
	layerPrograms  = "cli_infrastructure"
	layerNative    = "native_modules"
	layerTooling   = "tooling"
	layerRemaining = "other"
)

// archLayers are the layers in order with their titles.
var archLayers = []archLayer{
	{layerApps, "Apps"}, {layerClients, "Client packages"}, {layerBackend, "Backend"}, {layerPackages, "Packages"},
	{layerData, "Databases and queues"}, {layerExternal, "External systems"}, {layerPrograms, "CLI and infrastructure"},
	{layerNative, "Native modules"}, {layerTooling, "Tooling and tests"}, {layerRemaining, "Other components"},
}

type archLayer struct {
	ID    string `json:"id"`
	Title string `json:"title"`
}

// roleLayers is the layer of each role (rows CL-1 to CL-9).
var roleLayers = map[string]string{
	roleWebApp: layerApps, roleDesktop: layerApps, roleMobile: layerApps, roleWebsite: layerApps,
	roleServer: layerBackend, roleWorker: layerBackend, roleService: layerBackend, roleGateway: layerBackend,
	rolePackage: layerPackages, roleDatabase: layerData, roleQueue: layerData, roleExternal: layerExternal,
	roleCLI: layerPrograms, roleInfra: layerPrograms, roleNative: layerNative,
	roleTooling: layerTooling, roleTests: layerTooling, roleExample: layerTooling,
	roleNotKnown: layerRemaining,
}

// archRole is what a component is, with the facts it rests on.
type archRole struct {
	ID    string `json:"id"`
	Label string `json:"label"`
	Row   string `json:"row"`
	// Evidence are the facts, one sentence each without its full stop.
	Evidence []string `json:"evidence"`
	// Assumptions are what an inferred role rests on; absent for a fact.
	Assumptions []clients.LinkAssumption `json:"assumptions,omitempty"`
}

// archStart is the command that starts a component, as its manifest or a
// deployment file writes it.
type archStart struct {
	Command string `json:"command"`
	File    string `json:"file"`
}

func newRole(id, row string, evidence ...string) *archRole {
	tagRow(row)
	return &archRole{ID: id, Label: roleLabels[id], Row: row, Evidence: evidence}
}

func (r *archRole) assuming(id, text string) *archRole {
	r.Assumptions = append(r.Assumptions, clients.LinkAssumption{ID: id, Text: text})
	return r
}

// The packages and programs the role rows read, closed lists.
var (
	// pageFrameworks build an app of pages and name their own dev server.
	pageFrameworks = map[string]string{
		"next": "next", "nuxt": "nuxt", "@sveltejs/kit": "vite", "@remix-run/dev": "remix", "@react-router/dev": "react-router",
		"@tanstack/react-start": "vite", "@tanstack/solid-start": "vite", "@solidjs/start": "vinxi", "@angular/cli": "ng", "react-scripts": "react-scripts",
		"@vue/cli-service": "vue-cli-service", "@quasar/app-vite": "quasar", "@builder.io/qwik-city": "vite", "ember-cli": "ember", "umi": "umi",
	}
	// interfaceLibraries draw a user interface in a browser.
	interfaceLibraries = []string{"react-dom", "vue", "svelte", "solid-js", "preact", "@angular/core", "angular", "ember-source", "lit", "@builder.io/qwik", "alpinejs", "jquery"}
	// siteGenerators build a site of texts.
	siteGenerators = []string{"astro", "@docusaurus/core", "vitepress", "vuepress", "@astrojs/starlight", "nextra", "@11ty/eleventy", "gatsby", "hexo", "blume", "mintlify", "docsify", "docsify-cli", "mkdocs", "mkdocs-material", "sphinx"}
	// queueLibraries take jobs or messages from a queue.
	queueLibraries = []string{"bullmq", "bull", "bee-queue", "agenda", "pg-boss", "graphile-worker", "amqplib", "pika", "aio-pika", "kafkajs", "celery", "rq", "dramatiq", "arq", "huey", "apalis", "lapin", "rdkafka", "@temporalio/worker", "temporalio"}
	// serverFrameworks answer requests from a network.
	serverFrameworks = []string{"@nestjs/core", "express", "fastify", "koa", "hono", "@hono/node-server", "@hapi/hapi", "restify", "polka", "h3", "fastapi", "flask", "django", "sanic", "starlette", "litestar", "tornado", "falcon", "aiohttp", "gunicorn", "uvicorn",
		"actix-web", "axum", "rocket", "warp", "poem", "salvo", "org.springframework.boot:spring-boot-starter-web", "org.springframework.boot:spring-boot-starter-webmvc", "org.springframework.boot:spring-boot-starter-webflux", "io.quarkus:quarkus-rest", "io.quarkus:quarkus-resteasy", "io.micronaut:micronaut-http-server-netty", "io.javalin:javalin", "io.ktor:ktor-server-core",
		"org.springframework.cloud:spring-cloud-starter-gateway", "org.springframework.cloud:spring-cloud-starter-gateway-server-webflux", "org.springframework.cloud:spring-cloud-starter-gateway-server-webmvc", "org.springframework.cloud:spring-cloud-config-server", "org.springframework.cloud:spring-cloud-starter-netflix-eureka-server", "de.codecentric:spring-boot-admin-starter-server"}
	// commandLibraries read the commands of a command line.
	commandLibraries = []string{"clap", "structopt", "argh", "commander", "yargs", "oclif", "@oclif/core", "cac", "citty", "click", "typer", "info.picocli:picocli"}
	// deployPrograms create resources of a cloud provider.
	deployPrograms = map[string]bool{"alchemy": true, "pulumi": true, "cdk": true, "sst": true, "cdktf": true, "terraform": true, "serverless": true, "sls": true}
	// webServerImages serve pages or an application over HTTP.
	webServerImages = map[string]bool{"nginx": true, "httpd": true, "caddy": true, "tomcat": true, "openresty": true, "nginx-unprivileged": true, "jetty": true, "php-nginx": true}

	exampleFolder = regexp.MustCompile(`(^|/)_?([a-z0-9-]*-)?(examples?|samples?|demos?|playgrounds?|fixtures)([-_]?v?\d+)?(/|$)`)
	// templateFolder holds pages that a server fills in.
	templateFolder = regexp.MustCompile(`(^|/)(templates?|views)/`)
	toolingFolder  = regexp.MustCompile(`^(scripts?|tools|tooling|hacks?|ci|xtask|fuzz|bench(es|marks?)?|evals?)(/|$)`)
	testsFolder    = regexp.MustCompile(`(^|/)(e2e|tests?|__tests__|__mocks__|integration-tests?|cypress|playwright|\.?storybook|src/[a-z]+[A-Z]?[a-zA-Z]*Test)(/|$)`)
	// toolingName are names of settings and helpers shared by the packages of
	// a repository.
	toolingName = regexp.MustCompile(`(^|[-_/])((eslint|oxlint|prettier|stylelint|biome|babel|jest|vitest|commitlint|tslint)[-_](config|plugin|preset|rules?)|(config|preset)[-_](eslint|oxlint|prettier|stylelint|biome|babel|jest|vitest|typescript|tailwind)|(ts|typescript|tailwind)[-_]?config)([-_]|$)`)
	testsName   = regexp.MustCompile(`(^|[-_/])(testing|test-?utils?|test-?helpers?|test-?kit|e2e|mocks?|bench(marks?)?|load-?(gen|tests?|testing)|evals?|integration-?tests?|(ui|api|smoke|perf|acceptance)-?tests?)([-_]|$)`)
	workerName  = regexp.MustCompile(`(^|[-_/])(workers?|consumers?|jobs?|scheduler)([-_]|$)`)
)

// componentFiles are the files of a component a role reads by their name.
type componentFiles struct {
	page   string // the index.html nearest to the component's folder
	source int    // files with program code, configuration files left out
	// topCode are such files directly in the folder; unknown the files whose
	// ending is none of settings, scripts, texts and pictures; terraform the
	// Terraform files.
	topCode, unknown, terraform int
	// code are the first folders with such files that are no folder of tools,
	// tests or examples.
	code map[string]bool
}

var configFile = regexp.MustCompile(`(^|/)[^/]*\.(config|run|setup|d)\.[cm]?[jt]sx?$`)

// programFile reports a file with program code; configuration files are left
// out.
func programFile(file string) bool {
	switch path.Ext(file) {
	case ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs", ".mts", ".cts", ".py", ".go", ".rs", ".java", ".kt", ".php", ".rb", ".cs", ".fs", ".vb", ".vue", ".svelte", ".astro", ".swift", ".dart", ".scala", ".clj", ".ex", ".exs", ".erl", ".hs", ".elm", ".ml", ".lua", ".zig", ".pl", ".r", ".jl",
		".c", ".cc", ".cxx", ".cpp", ".h", ".hh", ".hpp", ".m", ".mm", ".sol", ".cu", ".asm", ".s":
		return !configFile.MatchString(file)
	}
	return false
}

// plainFile reports settings, scripts, texts and pictures, by a closed list of
// endings; a file without one (Makefile, LICENSE) is one of them.
func plainFile(base string) bool {
	if configFile.MatchString(base) || strings.HasPrefix(base, ".") {
		return true
	}
	switch strings.ToLower(path.Ext(base)) {
	case "", ".json", ".jsonc", ".json5", ".yaml", ".yml", ".toml", ".ini", ".cfg", ".conf", ".env", ".properties", ".xml", ".lock", ".sum", ".mod", ".work", ".gradle", ".kts", ".nix", ".hcl", ".tf", ".tfvars", ".editorconfig", ".example", ".sample", ".template", ".tpl",
		".sh", ".bash", ".zsh", ".fish", ".ps1", ".bat", ".cmd", ".mk", ".just", ".dockerfile",
		".md", ".mdx", ".txt", ".rst", ".adoc", ".html", ".css", ".csv", ".pdf", ".sql",
		".png", ".jpg", ".jpeg", ".gif", ".svg", ".webp", ".ico", ".avif", ".mp4", ".webm", ".woff", ".woff2", ".ttf":
		return true
	}
	return false
}

// roleFiles reads the file names of every component once.
func (m *archModel) roleFiles() map[string]*componentFiles {
	out := map[string]*componentFiles{}
	for _, f := range m.files {
		dir := m.fileOf[f]
		cf := out[dir]
		if cf == nil {
			cf = &componentFiles{}
			out[dir] = cf
		}
		if m.testFile[f] {
			continue
		}
		rel := f
		if dir != "." {
			rel = strings.TrimPrefix(f, dir+"/")
		}
		base, depth := path.Base(f), strings.Count(rel, "/")
		switch {
		case base == "index.html" && depth <= 2 && !strings.Contains(rel, "docs/") && !templateFolder.MatchString(rel) && (cf.page == "" || strings.Count(cf.page, "/") > strings.Count(f, "/")):
			cf.page = f
		case path.Ext(base) == ".tf":
			cf.terraform++
		}
		switch folder := path.Dir(rel); {
		case programFile(base):
			cf.source++
			if folder == "." {
				cf.topCode++
			} else if !strings.HasPrefix(folder, ".") && !asideFolder(folder) {
				if cf.code == nil {
					cf.code = map[string]bool{}
				}
				first, _, _ := strings.Cut(folder, "/")
				cf.code[first] = true
			}
		case !plainFile(base) && !strings.HasPrefix(folder, "."):
			cf.unknown++
		}
	}
	return out
}

// depends is the first package of names the component declares, with the
// manifest that declares it.
func depends(c *archComponent, names ...string) (string, string) {
	for _, name := range names {
		if files := c.dependencies[name]; len(files) > 0 {
			return name, files[0]
		}
	}
	return "", ""
}

// finalImage is the image a Dockerfile's last stage starts from, followed
// through the stages it names.
func finalImage(n contract.Node) (name, tag string) {
	stages := objects(n.Attributes["stages"])
	if len(stages) == 0 {
		return "", ""
	}
	at := stages[len(stages)-1]
	for i := 0; i < len(stages); i++ {
		from, _ := at["from_stage"].(string)
		if from == "" {
			break
		}
		for _, s := range stages {
			if alias, _ := s["alias"].(string); alias == from {
				at = s
				break
			}
		}
	}
	name, _ = at["image_name"].(string)
	tag, _ = at["image_tag"].(string)
	return name, tag
}

// dataImages are the images of databases and queues, by the last part of
// their name; an entry with a slash needs the part before it too.
var dataImages = map[string]string{
	"postgres": roleDatabase, "postgresql": roleDatabase, "postgis": roleDatabase, "pgvector": roleDatabase, "timescaledb": roleDatabase, "timescaledb-ha": roleDatabase,
	"mysql": roleDatabase, "mysql-server": roleDatabase, "mariadb": roleDatabase, "percona": roleDatabase, "mssql/server": roleDatabase, "azure-sql-edge": roleDatabase,
	"mongo": roleDatabase, "mongodb": roleDatabase, "mongodb-community-server": roleDatabase, "redis": roleDatabase, "redis-stack": roleDatabase, "redis-stack-server": roleDatabase, "valkey": roleDatabase,
	"keydb": roleDatabase, "dragonfly": roleDatabase, "memcached": roleDatabase, "clickhouse": roleDatabase, "clickhouse-server": roleDatabase, "cassandra": roleDatabase, "scylla": roleDatabase,
	"cockroach": roleDatabase, "neo4j": roleDatabase, "influxdb": roleDatabase, "elasticsearch": roleDatabase, "opensearch": roleDatabase, "meilisearch": roleDatabase, "typesense": roleDatabase,
	"qdrant": roleDatabase, "weaviate": roleDatabase, "milvus": roleDatabase, "chroma": roleDatabase, "couchdb": roleDatabase, "etcd": roleDatabase, "surrealdb": roleDatabase, "dynamodb-local": roleDatabase, "libsql-server": roleDatabase,
	"rabbitmq": roleQueue, "kafka": roleQueue, "cp-kafka": roleQueue, "kafka-native": roleQueue, "redpanda": roleQueue, "nats": roleQueue, "nats-streaming": roleQueue, "pulsar": roleQueue, "pulsar-all": roleQueue,
	"activemq": roleQueue, "activemq-classic": roleQueue, "activemq-artemis": roleQueue, "artemis": roleQueue, "servicebus-emulator": roleQueue, "elasticmq": roleQueue, "elasticmq-native": roleQueue, "eclipse-mosquitto": roleQueue, "emqx": roleQueue, "nsq": roleQueue,
}

// gatewayImages are proxies that hand requests on and nothing else. A web
// server image (nginx, Caddy) is a gateway only where its settings say so.
var gatewayImages = map[string]bool{"traefik": true, "envoy": true, "kong": true, "haproxy": true}

// imageRole is the role an image has by the closed lists, "" when none.
func imageRole(name string) string {
	parts := strings.Split(name, "/")
	last := parts[len(parts)-1]
	if len(parts) > 1 {
		if r := dataImages[parts[len(parts)-2]+"/"+last]; r != "" {
			return r
		}
	}
	if gatewayImages[last] {
		return roleGateway
	}
	return dataImages[last]
}

// unreadRouters finds, per component, a library that answers HTTP requests and
// that nothing reads, by the first file that imports it: its routes are not
// known, but the program is a server (row CR-S2).
func (m *archModel) unreadRouters(rd *reader) error {
	diags, err := rd.s.DiagnosticsWithCodes(rd.ctx, rd.repo, []string{notread.Code}, nil)
	if err != nil {
		return fmt.Errorf("reading framework_not_read diagnostics: %w", err)
	}
	var ids []string
	for _, d := range diags {
		if d.File == "" || m.testFile[d.File] {
			continue
		}
		if id, err := contract.Identity("file", d.File, d.File); err == nil {
			ids = append(ids, id)
		}
	}
	nodes, err := rd.byIdentity(distinct(ids))
	if err != nil {
		return err
	}
	m.routers = map[string]string{}
	for _, id := range slices.Sorted(maps.Keys(nodes)) {
		n := nodes[id]
		dir := m.componentOfFile(n.File)
		for _, e := range notReadEntries(n.Attributes[notread.Attribute]) {
			if e.Area == notread.AreaHTTPRoutes && e.Evidence == notread.EvidenceImport && m.routers[dir] == "" {
				m.routers[dir] = "Imports " + e.Framework + " (" + n.File + ")"
			}
		}
	}
	return nil
}

// looseFile reports a file of the top folder that can start a program where no
// manifest covers it.
func (m *archModel) looseFile(f string) bool {
	c := m.components["."]
	return c != nil && c.State == componentUnassigned && m.fileOf[f] == "." && !m.testFile[f] && !helperPlace(f) && (programFile(f) || path.Ext(f) == ".ru")
}

// readSigns reads what the settings files say for a role (role_signs), and
// which components register routes that are known as not read.
func (m *archModel) readSigns(rd *reader) error {
	var ids []string
	add := func(file string) {
		if id, err := contract.Identity("file", file, file); err == nil {
			ids = append(ids, id)
		}
	}
	for _, f := range m.files {
		if signFile(f) || m.looseFile(f) {
			add(f)
		}
	}
	nodes, err := rd.byIdentity(ids)
	if err != nil {
		return err
	}
	m.signs = map[string]map[string]any{}
	for _, n := range nodes {
		if s, ok := n.Attributes[packages.SignsAttribute].(map[string]any); ok {
			m.signs[n.File] = s
		}
	}
	diags, err := rd.s.DiagnosticsWithCodes(rd.ctx, rd.repo, []string{codeGoRoutesUnread, routepaths.CodeUnlisted}, nil)
	if err != nil {
		return fmt.Errorf("reading the routes that are not read: %w", err)
	}
	m.unlisted = map[string]bool{}
	for _, d := range diags {
		if d.File != "" && !m.testFile[d.File] {
			m.unlisted[m.componentOfFile(d.File)] = true
		}
	}
	return nil
}

// roles applies the CR rows to every component, parents before the
// components inside their folders (row CR-N1 reads the parent's role).
func (m *archModel) roles(hashes map[string]string) {
	files := m.roleFiles()
	dockerfiles := map[string][]contract.Node{}
	for _, n := range m.nodesByKind["dockerfile"] {
		dockerfiles[path.Dir(n.File)] = append(dockerfiles[path.Dir(n.File)], n)
	}
	listeners := map[string][]contract.Node{}
	for _, n := range m.nodesByKind[identity.KindListener] {
		if n.File == "" || m.testFile[n.File] {
			continue
		}
		dir := m.componentOfFile(n.File)
		folder, _ := n.Attributes["folder"].(string)
		if n.Attributes["source"] == identity.ListenCommand && path.Base(n.File) == "package.json" || configFile.MatchString(n.File) {
			// The port of a development server says nothing about the program.
			continue
		}
		if folder != "" && folder != dir && len(dockerfiles[folder]) > 0 {
			// A program with a container of its own, in a folder without a
			// component.
			continue
		}
		listeners[dir] = append(listeners[dir], n)
	}
	services := map[string][]contract.Node{}
	for _, n := range m.nodesByKind["deploy_service"] {
		if dir := m.serviceMapping(n).dir; dir != "" {
			services[dir] = append(services[dir], n)
		}
	}
	dependents := m.dependents()
	m.facts = map[string]*roleFacts{}
	for _, dir := range m.order {
		c := m.components[dir]
		if c.Counts.Files == 0 {
			continue
		}
		cf := files[dir]
		if cf == nil {
			cf = &componentFiles{}
		}
		start, run := startOf(c)
		c.Start = start
		c.Gateway = m.gatewayOf(services[dir])
		f := roleFacts{c: c, files: cf, start: start, run: run, listeners: listeners[dir], dockerfiles: dockerfiles[dir], services: services[dir], dependents: dependents[dir], several: len(m.order) > 1, hashes: hashes, old: m.startsUnread != ""}
		f.read(m)
		if dir == "." {
			f.elsewhere = m.unlistedPrograms(hashes)
			// What such a folder starts is not the top folder's.
			f.servers = slices.DeleteFunc(f.servers, func(s roleServerPlace) bool {
				return slices.ContainsFunc(f.elsewhere, func(dir string) bool { return strings.HasPrefix(s.file, dir+"/") })
			})
		}
		c.Role = m.guessRole(f)
		m.settleRole(&f, c.Role)
		m.facts[dir] = &f
		c.Layer = roleLayers[c.Role.ID]
		tagRow(layerRow[c.Layer])
	}
}

// layerRows are the layer rows in contract order.
var layerRows = []archRow{{ID: "CL-1"}, {ID: "CL-2"}, {ID: "CL-3"}, {ID: "CL-4"}, {ID: "CL-5"}, {ID: "CL-6"}, {ID: "CL-7"}, {ID: "CL-8"}, {ID: "CL-9"}, {ID: "CL-F"}, {ID: "CL-D"}}

// layerRow names the CL row of each layer.
var layerRow = map[string]string{layerApps: "CL-1", layerClients: "CL-2", layerBackend: "CL-3", layerPackages: "CL-4", layerData: "CL-5", layerExternal: "CL-6", layerPrograms: "CL-7", layerNative: "CL-8", layerTooling: "CL-9", layerRemaining: "CL-D"}

// dependents counts, per component, the other components whose manifests
// declare one of its packages (the names of one ecosystem).
func (m *archModel) dependents() map[string][]string {
	out := map[string][]string{}
	for _, d := range m.packageDependencies() {
		out[d.target] = append(out[d.target], d.source)
	}
	for k, list := range out {
		out[k] = distinct(list)
	}
	return out
}

type packageDependency struct{ source, target, name, file string }

// packageDependencies are the manifests' dependencies on a package another
// component of the repository is.
func (m *archModel) packageDependencies() []packageDependency {
	type key struct{ ecosystem, name string }
	built := map[key]string{}
	for _, dir := range m.order {
		for _, n := range m.components[dir].packages {
			name, _ := n.Attributes["name"].(string)
			if name == "" {
				continue
			}
			k := key{ecosystemOf(n), packageName(ecosystemOf(n), name)}
			if other, ok := built[k]; ok && other != dir {
				// Two components with one package name: neither is it.
				built[k] = ""
				continue
			}
			built[k] = dir
		}
	}
	var out []packageDependency
	for _, dir := range m.order {
		for _, n := range m.components[dir].packages {
			ranges, ranged := n.Attributes["ranges"].(map[string]any)
			for _, dep := range stringList(n.Attributes["dependencies"]) {
				if r, _ := ranges[dep].(string); ranged && r != "" && !npmRange(r, m.versionOf(built[key{"npm", dep}], dep)) {
					// The package of that name in the registry.
					continue
				}
				if t := built[key{ecosystemOf(n), packageName(ecosystemOf(n), dep)}]; t != "" && t != dir {
					out = append(out, packageDependency{dir, t, dep, n.File})
				}
			}
		}
	}
	return out
}

// versionOf is the version the manifest of a component gives a package.
func (m *archModel) versionOf(dir, name string) string {
	if c := m.components[dir]; c != nil {
		for _, n := range c.packages {
			if n.Attributes["name"] == name {
				v, _ := n.Attributes["version"].(string)
				return v
			}
		}
	}
	return ""
}

// ecosystemOf is a package node's ecosystem; Maven and Gradle share one.
func ecosystemOf(n contract.Node) string {
	e, _ := n.Attributes["ecosystem"].(string)
	if e == "gradle" {
		return "maven"
	}
	return e
}

var pythonSeparators = regexp.MustCompile(`[-_.]+`)

// packageName is the name two manifests compare: Python's is normalised as
// its index does.
func packageName(ecosystem, name string) string {
	if ecosystem == "python" {
		return strings.ToLower(pythonSeparators.ReplaceAllString(name, "-"))
	}
	if ecosystem == "cargo" {
		return strings.ReplaceAll(name, "_", "-")
	}
	return name
}

// gatewayOf reads the gateway settings of a component's Compose services:
// the proxy and the files that name its targets.
func (m *archModel) gatewayOf(services []contract.Node) *archGateway {
	for _, n := range m.nodesByKind[identity.KindGateway] {
		for _, s := range services {
			if n.File == s.File && n.Name == s.Name {
				g := &archGateway{Program: orText(n.Attributes["gateway"], "proxy"), Files: stringList(n.Attributes["config_files"])}
				if g.Files == nil {
					g.Files = []string{n.File}
				}
				return g
			}
		}
	}
	return nil
}

func orText(v any, or string) string {
	if s, ok := v.(string); ok && s != "" {
		return s
	}
	return or
}

// archGateway says that a component hands requests on to others.
type archGateway struct {
	Program string   `json:"program"`
	Files   []string `json:"files"`
}

func joinDir(dir, name string) string {
	if dir == "." {
		return name
	}
	return dir + "/" + name
}

// matchedFolder is the folder of dir a rule matched ("examples/").
func matchedFolder(re *regexp.Regexp, dir string) string {
	return strings.Trim(re.FindString(dir), "/") + "/"
}

func imageText(name, tag string) string {
	if tag == "" {
		return name
	}
	return name + ":" + tag
}

// enclosing is the nearest component above dir, the top folder left out.
func (m *archModel) enclosing(dir string) *archComponent {
	for dir != "." {
		dir = path.Dir(dir)
		if dir == "." {
			return nil
		}
		if c := m.components[dir]; c != nil {
			return c
		}
	}
	return nil
}

func listenText(n contract.Node) string {
	port, _ := n.Attributes["port"].(string)
	return "Listens on port " + port + " (" + n.File + ")"
}

// waitsForQueue is the queue a component's Compose service starts after.
func (m *archModel) waitsForQueue(services []contract.Node) (string, contract.Node) {
	for _, s := range services {
		if len(objects(s.Attributes["ports"])) > 0 || len(stringList(s.Attributes["expose"])) > 0 {
			continue
		}
		for _, name := range stringList(s.Attributes["depends_on"]) {
			for _, o := range m.nodesByKind["deploy_service"] {
				if o.File != s.File || o.Name != name {
					continue
				}
				if image := stringAttr(o, "image_name"); image != nil && imageRole(*image) == roleQueue {
					return name, s
				}
			}
		}
	}
	return "", contract.Node{}
}

// setUsedPackages gives the components without a role whose code another
// component uses the role of a package: the stored links show it, where no
// manifest declares it (row CR-P2).
func setUsedPackages(m *archModel, links []*archLink) {
	users := map[string]int{}
	for _, l := range links {
		if l.Family != familyInProcess {
			continue
		}
		if l.Count > 0 {
			users[l.Target]++
		}
		if l.BackCount > 0 {
			users[l.Source]++
		}
	}
	m.codeUsers = users
	m.usedCopies(links)
	for dir, n := range users {
		c := m.components[dir]
		if c == nil || c.Role == nil || c.Role.Row != "CR-UD" && c.Role.ID != rolePackage && !m.serverLibrary(dir) || dir == "." {
			continue
		}
		text := "Its code is used by " + plural(n, "component")
		if c.Role.ID == rolePackage {
			c.Role.Evidence = append([]string{text}, c.Role.Evidence...)
		} else {
			c.Role = newRole(rolePackage, "CR-P2", text)
			c.Layer = roleLayers[rolePackage]
		}
		m.settleRole(m.facts[dir], c.Role)
	}
	// A program that uses such a library runs the server it creates.
	for _, l := range links {
		if l.Family != familyInProcess || l.Count == 0 && l.BackCount == 0 {
			continue
		}
		for _, end := range [][2]string{{l.Source, l.Target}, {l.Target, l.Source}} {
			c, f := m.components[end[0]], m.facts[end[0]]
			if end[0] == l.Source && l.Count == 0 || end[0] == l.Target && l.BackCount == 0 || c == nil || c.Role == nil || c.Role.Row != "CR-C1" || !f.program() || len(f.bins) > 0 || contains(c.Kinds, kindCLI) || !m.serverLibrary(end[1]) {
				continue
			}
			if lib, _ := depends(c, commandLibraries...); lib != "" {
				continue
			}
			c.Role = newRole(roleServer, "CR-S2", f.programText(), "Uses "+end[1]+", which creates a server ("+m.facts[end[1]].servers[0].file+")")
			c.Layer = roleLayers[roleServer]
			m.settleRole(f, c.Role)
		}
	}
}

// usedCopies gives a component in a folder of examples or templates the role
// of the other rows where code outside the folder calls or imports it.
func (m *archModel) usedCopies(links []*archLink) {
	for _, l := range links {
		if l.Family != familyInProcess {
			continue
		}
		for _, end := range []struct {
			used, by string
			n        int
		}{{l.Target, l.Source, l.Count}, {l.Source, l.Target, l.BackCount}} {
			c, f := m.components[end.used], m.facts[end.used]
			if end.n == 0 || c == nil || f == nil || f.copies == "" || f.used || end.by == f.copies || strings.HasPrefix(end.by, f.copies+"/") {
				continue
			}
			f.used = true
			c.Role = m.guessRole(*f)
			m.settleRole(f, c.Role)
			c.Layer = roleLayers[c.Role.ID]
		}
	}
}

// serverLibrary reports a component whose code creates a server and that
// holds no program, start command or container that would run it.
func (m *archModel) serverLibrary(dir string) bool {
	f := m.facts[dir]
	return f != nil && dir != "." && len(f.servers) > 0 && len(f.routes) == 0 && !f.program() && f.start == nil && f.container == "" && len(f.bins) == 0 && f.spring == ""
}

// setClientLayer is row CL-2: a package that calls a server itself (a stored
// HTTP or procedure link starts in it) stands between the apps and the
// backend.
func setClientLayer(m *archModel, links []*archLink) {
	for _, l := range links {
		if l.Family != familyHTTP && l.Family != familyRPC {
			continue
		}
		if c := m.components[l.Source]; c != nil && c.Role != nil && c.Role.ID == rolePackage && c.Layer == layerPackages {
			tagRow("CL-2")
			c.Layer = layerClients
		}
	}
}
