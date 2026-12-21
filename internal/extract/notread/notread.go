// Package notread names the web, API, ORM, command-line and MCP server
// frameworks a repository's manifests declare and Graphvein does not read
// (T084, ADR 0095, claim table docs/extract/frameworks-not-read.md).
//
// It states counts only: which manifest declares which package of a closed
// table. It never claims that the framework is used, and it makes no
// route, node or edge: an empty API page next to "Hono found in 2
// manifests, not read" is not read as "this repository has no API".
package notread

import (
	"bytes"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/cargotoml"
)

// Code is the info diagnostic of a manifest that declares at least one
// framework of the table. Its message is for people; consumers read the
// file node attribute Attribute instead.
const Code = "framework_not_read"

// Attribute is the manifest's file node attribute: a list of Entry, one
// per declared package of the table, in package order.
const Attribute = "frameworks_not_read"

// Areas, in the order the server lists them.
const (
	AreaHTTPRoutes = "http_routes"
	AreaRPC        = "rpc"
	AreaORM        = "orm"
	// AreaCLI and AreaMCP (T104, ADR 0103 Revision 1): command-line
	// frameworks and MCP server libraries that are not read.
	AreaCLI = "cli"
	AreaMCP = "mcp"
)

// Areas lists every area in display order.
var Areas = []string{AreaHTTPRoutes, AreaRPC, AreaORM, AreaCLI, AreaMCP}

// Ecosystems of the framework table.
const (
	ecosystemNPM    = "npm"
	ecosystemPython = "python"
	ecosystemGo     = "go"
	ecosystemCargo  = "cargo"
	// T124 (ADR 0095 revision): Maven coordinates (pom.xml and Gradle
	// builds, `group:artifact`) and Composer packages (composer.json).
	ecosystemMaven    = "maven"
	ecosystemComposer = "composer"
)

// Form is one manifest-form row of the claim table.
type Form struct {
	ID       string
	Manifest string
}

// Forms are the manifest forms in table order; FN-U is the single unknown
// branch: every other form claims nothing.
var Forms = []Form{
	{"FN-M1", "package.json"},
	{"FN-M2", "pyproject.toml"},
	{"FN-M3", "requirements*.txt"},
	{"FN-M4", "go.mod"},
	{"FN-M5", "Cargo.toml"},
	{"FN-M6", "pom.xml"},
	{"FN-M7", "build.gradle, build.gradle.kts"},
	{"FN-M8", "composer.json"},
	{"FN-U", "(unknown, default)"},
}

// Framework is one row of the framework table: a package of one
// ecosystem, the framework's display label and its area.
type Framework struct {
	ID        string
	Ecosystem string
	Package   string
	Label     string
	Area      string
}

// Frameworks is the closed framework table in table order. A package
// Graphvein reads (Read) is never here; TestNotReadContract checks both.
var Frameworks = []Framework{
	{"FN-F1", ecosystemNPM, "hono", "Hono", AreaHTTPRoutes},
	{"FN-F2", ecosystemNPM, "fastify", "Fastify", AreaHTTPRoutes},
	{"FN-F3", ecosystemNPM, "@nestjs/core", "NestJS", AreaHTTPRoutes},
	{"FN-F4", ecosystemNPM, "koa", "Koa", AreaHTTPRoutes},
	{"FN-F5", ecosystemNPM, "@hapi/hapi", "hapi", AreaHTTPRoutes},
	{"FN-F6", ecosystemNPM, "elysia", "Elysia", AreaHTTPRoutes},
	{"FN-F7", ecosystemNPM, "@trpc/server", "tRPC", AreaRPC},
	{"FN-F8", ecosystemNPM, "@grpc/grpc-js", "gRPC", AreaRPC},
	{"FN-F9", ecosystemNPM, "mongoose", "Mongoose", AreaORM},
	{"FN-F10", ecosystemNPM, "kysely", "Kysely", AreaORM},
	{"FN-F11", ecosystemNPM, "knex", "Knex", AreaORM},
	{"FN-F12", ecosystemNPM, "@mikro-orm/core", "MikroORM", AreaORM},
	{"FN-F13", ecosystemNPM, "objection", "Objection.js", AreaORM},
	{"FN-F14", ecosystemPython, "flask", "Flask", AreaHTTPRoutes},
	{"FN-F15", ecosystemPython, "django", "Django", AreaHTTPRoutes},
	{"FN-F16", ecosystemPython, "djangorestframework", "Django REST framework", AreaHTTPRoutes},
	{"FN-F17", ecosystemPython, "sanic", "Sanic", AreaHTTPRoutes},
	{"FN-F18", ecosystemPython, "tornado", "Tornado", AreaHTTPRoutes},
	{"FN-F19", ecosystemPython, "falcon", "Falcon", AreaHTTPRoutes},
	{"FN-F20", ecosystemPython, "quart", "Quart", AreaHTTPRoutes},
	{"FN-F21", ecosystemPython, "litestar", "Litestar", AreaHTTPRoutes},
	{"FN-F22", ecosystemPython, "bottle", "Bottle", AreaHTTPRoutes},
	{"FN-F23", ecosystemPython, "pyramid", "Pyramid", AreaHTTPRoutes},
	{"FN-F24", ecosystemPython, "grpcio", "gRPC", AreaRPC},
	{"FN-F25", ecosystemPython, "peewee", "Peewee", AreaORM},
	{"FN-F26", ecosystemPython, "tortoise-orm", "Tortoise ORM", AreaORM},
	{"FN-F27", ecosystemPython, "mongoengine", "MongoEngine", AreaORM},
	{"FN-F28", ecosystemGo, "github.com/labstack/echo", "Echo", AreaHTTPRoutes},
	{"FN-F30", ecosystemGo, "github.com/gofiber/fiber", "Fiber", AreaHTTPRoutes},
	{"FN-F31", ecosystemGo, "github.com/julienschmidt/httprouter", "httprouter", AreaHTTPRoutes},
	{"FN-F32", ecosystemGo, "github.com/beego/beego", "Beego", AreaHTTPRoutes},
	{"FN-F33", ecosystemGo, "github.com/grpc-ecosystem/grpc-gateway", "gRPC-Gateway", AreaHTTPRoutes},
	{"FN-F34", ecosystemGo, "google.golang.org/grpc", "gRPC", AreaRPC},
	{"FN-F35", ecosystemGo, "connectrpc.com/connect", "Connect", AreaRPC},
	{"FN-F36", ecosystemGo, "entgo.io/ent", "Ent", AreaORM},
	{"FN-F37", ecosystemGo, "github.com/uptrace/bun", "Bun", AreaORM},
	{"FN-F38", ecosystemGo, "xorm.io/xorm", "xorm", AreaORM},
	{"FN-F39", ecosystemCargo, "actix-web", "Actix Web", AreaHTTPRoutes},
	{"FN-F40", ecosystemCargo, "rocket", "Rocket", AreaHTTPRoutes},
	{"FN-F41", ecosystemCargo, "warp", "warp", AreaHTTPRoutes},
	{"FN-F42", ecosystemCargo, "poem", "Poem", AreaHTTPRoutes},
	{"FN-F43", ecosystemCargo, "salvo", "Salvo", AreaHTTPRoutes},
	{"FN-F44", ecosystemCargo, "tonic", "tonic", AreaRPC},
	{"FN-F45", ecosystemCargo, "sea-orm", "SeaORM", AreaORM},
	// T104 EF (ADR 0103 Revision 1, R1.4): CLI frameworks and MCP server
	// libraries no unit reads.
	{"FN-F46", ecosystemNPM, "@oclif/core", "oclif", AreaCLI},
	{"FN-F47", ecosystemNPM, "cac", "cac", AreaCLI},
	{"FN-F48", ecosystemNPM, "citty", "citty", AreaCLI},
	{"FN-F49", ecosystemNPM, "meow", "meow", AreaCLI},
	{"FN-F50", ecosystemNPM, "clipanion", "Clipanion", AreaCLI},
	{"FN-F51", ecosystemPython, "fire", "Python Fire", AreaCLI},
	{"FN-F52", ecosystemPython, "cyclopts", "Cyclopts", AreaCLI},
	{"FN-F53", ecosystemPython, "docopt", "docopt", AreaCLI},
	{"FN-F54", ecosystemPython, "cleo", "Cleo", AreaCLI},
	{"FN-F55", ecosystemGo, "github.com/urfave/cli", "urfave/cli", AreaCLI},
	{"FN-F56", ecosystemGo, "github.com/alecthomas/kong", "Kong", AreaCLI},
	{"FN-F57", ecosystemCargo, "argh", "argh", AreaCLI},
	{"FN-F58", ecosystemCargo, "structopt", "StructOpt", AreaCLI},
	{"FN-F59", ecosystemCargo, "bpaf", "bpaf", AreaCLI},
	{"FN-F60", ecosystemCargo, "pico-args", "pico-args", AreaCLI},
	{"FN-F61", ecosystemCargo, "lexopt", "lexopt", AreaCLI},
	{"FN-F62", ecosystemNPM, "fastmcp", "FastMCP (TypeScript)", AreaMCP},
	{"FN-F63", ecosystemNPM, "mcp-framework", "mcp-framework", AreaMCP},
	{"FN-F64", ecosystemNPM, "@mastra/mcp", "Mastra MCP", AreaMCP},
	{"FN-F65", ecosystemNPM, "xmcp", "xmcp", AreaMCP},
	{"FN-F66", ecosystemNPM, "mcp-use", "mcp-use", AreaMCP},
	{"FN-F67", ecosystemGo, "github.com/metoro-io/mcp-golang", "mcp-golang", AreaMCP},
	{"FN-F68", ecosystemGo, "github.com/ThinkInAIXYZ/go-mcp", "go-mcp", AreaMCP},
	{"FN-F69", ecosystemCargo, "rust-mcp-sdk", "rust-mcp-sdk", AreaMCP},
	// T124 (ADR 0095 revision): Java (Maven coordinates, read from
	// pom.xml and Gradle builds) and PHP (Composer) frameworks; no reader
	// reads Java or PHP frameworks.
	{"FN-F89", ecosystemMaven, "org.springframework.boot:spring-boot-starter-web", "Spring Web MVC", AreaHTTPRoutes},
	{"FN-F90", ecosystemMaven, "org.springframework.boot:spring-boot-starter-webflux", "Spring WebFlux", AreaHTTPRoutes},
	{"FN-F91", ecosystemMaven, "org.springframework:spring-webmvc", "Spring Web MVC", AreaHTTPRoutes},
	{"FN-F92", ecosystemMaven, "org.springframework:spring-webflux", "Spring WebFlux", AreaHTTPRoutes},
	{"FN-F93", ecosystemMaven, "org.glassfish.jersey.core:jersey-server", "Jersey", AreaHTTPRoutes},
	{"FN-F94", ecosystemMaven, "org.jboss.resteasy:resteasy-core", "RESTEasy", AreaHTTPRoutes},
	{"FN-F95", ecosystemMaven, "io.micronaut:micronaut-http-server-netty", "Micronaut", AreaHTTPRoutes},
	{"FN-F96", ecosystemMaven, "io.quarkus:quarkus-rest", "Quarkus REST", AreaHTTPRoutes},
	{"FN-F97", ecosystemMaven, "io.javalin:javalin", "Javalin", AreaHTTPRoutes},
	{"FN-F98", ecosystemMaven, "com.sparkjava:spark-core", "Spark Java", AreaHTTPRoutes},
	{"FN-F99", ecosystemMaven, "io.grpc:grpc-stub", "gRPC", AreaRPC},
	{"FN-F100", ecosystemMaven, "org.springframework.boot:spring-boot-starter-data-jpa", "Spring Data JPA", AreaORM},
	{"FN-F101", ecosystemMaven, "org.hibernate.orm:hibernate-core", "Hibernate", AreaORM},
	{"FN-F102", ecosystemMaven, "org.hibernate:hibernate-core", "Hibernate", AreaORM},
	{"FN-F103", ecosystemMaven, "org.mybatis:mybatis", "MyBatis", AreaORM},
	{"FN-F104", ecosystemComposer, "symfony/framework-bundle", "Symfony", AreaHTTPRoutes},
	{"FN-F105", ecosystemComposer, "symfony/http-kernel", "Symfony", AreaHTTPRoutes},
	{"FN-F106", ecosystemComposer, "symfony/routing", "Symfony", AreaHTTPRoutes},
	{"FN-F107", ecosystemComposer, "laravel/framework", "Laravel", AreaHTTPRoutes},
	{"FN-F108", ecosystemComposer, "slim/slim", "Slim", AreaHTTPRoutes},
	{"FN-F109", ecosystemComposer, "laminas/laminas-mvc", "Laminas MVC", AreaHTTPRoutes},
	{"FN-F110", ecosystemComposer, "doctrine/orm", "Doctrine ORM", AreaORM},
	{"FN-F111", ecosystemComposer, "illuminate/database", "Eloquent", AreaORM},
	// ADR 0103 Revision 3: the libraries the T104 language families were
	// to read moved to Read as each family merged (Go retired
	// FN-F80..FN-F82, TypeScript FN-F70..FN-F74, Python FN-F75..FN-F79
	// and FN-F88, Rust FN-F83..FN-F87).
}

// Read lists, per ecosystem, the packages whose framework a Graphvein
// reader reads in whole or in part (the table's "Read list"). The
// framework table and this list are disjoint.
var Read = map[string][]string{
	ecosystemNPM: {"express", "express-promise-router", "next", "@angular/core", "@angular/router", "@angular/common", "@tauri-apps/api", "axios", "swr",
		"@hey-api/client-fetch", "orval", "@supabase/supabase-js", "prisma", "@prisma/client", "drizzle-orm", "drizzle-kit", "sequelize", "typeorm", "@nestjs/typeorm",
		"commander", "@commander-js/extra-typings", "yargs", "@modelcontextprotocol/sdk", "@modelcontextprotocol/server"},
	ecosystemPython: {"fastapi", "starlette", "sqlmodel", "sqlalchemy", "alembic", "pydantic", "click", "typer", "typer-slim", "mcp", "fastmcp",
		"fastmcp-slim"},
	ecosystemGo: {"github.com/go-chi/chi", "github.com/gin-gonic/gin", "github.com/labstack/echo/v4", "github.com/gorilla/mux", "gorm.io/gorm", "github.com/jinzhu/gorm",
		"github.com/spf13/cobra", "github.com/modelcontextprotocol/go-sdk", "github.com/mark3labs/mcp-go"},
	ecosystemCargo: {"axum", "tauri", "diesel", "sqlx", "clap", "clap_derive", "clap_builder", "rmcp", "rmcp-macros"},
}

// Entry is one declared package of the table in a manifest, as stored in
// the file node attribute.
type Entry struct {
	Package   string `json:"package"`
	Framework string `json:"framework"`
	Area      string `json:"area"`
}

// claimTag is a test-only hook: every branch reports its row.
var claimTag func(row string)

func tag(row string) {
	if claimTag != nil {
		claimTag(row)
	}
}

// Link reads every retained manifest and returns one diagnostic per
// manifest that declares a framework of the table, and the entries per
// manifest path (for the manifest's file node), and one diagnostic per
// build manifest read only in part (row FN-P) with what it did not read
// per path. A manifest it cannot read claims nothing (row FN-U); one
// manifest never affects another.
func Link(sources map[string][]byte) ([]contract.Diagnostic, map[string][]Entry, map[string]*Partial) {
	files := make([]string, 0, len(sources))
	for p := range sources {
		files = append(files, p)
	}
	sort.Strings(files)
	var diags []contract.Diagnostic
	entries := map[string][]Entry{}
	partials := map[string]*Partial{}
	for _, file := range files {
		ecosystem, names, partial, ok := declared(file, string(sources[file]))
		if !ok {
			continue
		}
		if partial != nil {
			tag("FN-P")
			partial.finish()
			partials[file] = partial
			diags = append(diags, contract.Diagnostic{Type: "diagnostic", File: file, Severity: "info", Code: PartialCode, Message: file + " was " + partial.Reason})
		}
		found := match(ecosystem, names)
		if len(found) == 0 {
			continue
		}
		entries[file] = found
		diags = append(diags, contract.Diagnostic{Type: "diagnostic", File: file, Severity: "info", Code: Code, Message: message(file, found)})
	}
	return diags, entries, partials
}

// PartialCode is the info diagnostic of a build manifest read only in part
// (row FN-P, review finding F6): the frameworks its unread declarations
// name are not in the list, so an answer covering its folder is not
// complete. Consumers read the file node attribute PartialAttribute.
const PartialCode = "manifest_read_in_part"

// PartialAttribute is the manifest's file node attribute of row FN-P:
// {reason, forms, declarations_not_read}.
const PartialAttribute = "manifest_read_in_part"

// The forms row FN-P names (PartialForms, in table order).
const (
	FormMalformed     = "malformed"
	FormNotObject     = "not_an_object"
	FormProperty      = "property_reference"
	FormIncomplete    = "incomplete_coordinate"
	FormProfile       = "profile_dependency"
	FormCatalog       = "version_catalog"
	FormPlatform      = "platform"
	FormInterpolation = "interpolation"
	FormMap           = "map_notation"
	FormFiles         = "local_files"
	FormOther         = "other_form"
	FormUnclosed      = "unclosed_literal"
)

// PartialForms are the forms of row FN-P in table order, each with the
// words the reason uses; TestNotReadContract keeps them 1:1 with the
// table.
var PartialForms = []struct{ Key, Words string }{
	{FormMalformed, "not a well-formed manifest (a pom.xml is XML with a project root, a composer.json a JSON object), so nothing in it was read"},
	{FormNotObject, "a require section that is not a JSON object was not read"},
	{FormProperty, "property reference ${...}"},
	{FormIncomplete, "no groupId or artifactId"},
	{FormProfile, "profile dependencies"},
	{FormCatalog, "version catalog reference libs.x"},
	{FormPlatform, "platform(...)"},
	{FormInterpolation, "interpolated coordinate $"},
	{FormMap, "map notation group: ..."},
	{FormFiles, "local files files(...)"},
	{FormOther, "another form"},
	{FormUnclosed, "a string or comment does not close, so the rest of the script was not read"},
}

// Partial is what row FN-P records for one manifest: the forms it did
// not read, the declarations counted in them, whether a form hid a whole
// file, section or rest of a script (Whole: the number not read is then
// not known) and the reason in words.
type Partial struct {
	Forms   []string
	NotRead int
	Reason  string
	counts  map[string]int
	Whole   bool
}

func (p *Partial) add(form string, n int) {
	if p.counts == nil {
		p.counts = map[string]int{}
	}
	if _, seen := p.counts[form]; !seen {
		p.Forms = append(p.Forms, form)
	}
	p.counts[form] += n
	p.NotRead += n
	if n == 0 {
		p.Whole = true
	}
}

// finish orders the forms as the table does and writes the reason:
// "read in part: 3 declarations not read (version catalog reference
// libs.x: 2, platform(...): 1); frameworks they declare are not listed".
func (p *Partial) finish() {
	var ordered, counted, whole []string
	for _, f := range PartialForms {
		if _, ok := p.counts[f.Key]; !ok {
			continue
		}
		ordered = append(ordered, f.Key)
		if n := p.counts[f.Key]; n > 0 {
			counted = append(counted, fmt.Sprintf("%s: %d", f.Words, n))
		} else {
			whole = append(whole, f.Words)
		}
	}
	p.Forms = ordered
	var parts []string
	if p.NotRead > 0 {
		plural := "s"
		if p.NotRead == 1 {
			plural = ""
		}
		parts = append(parts, fmt.Sprintf("%d declaration%s not read (%s)", p.NotRead, plural, strings.Join(counted, ", ")))
	}
	parts = append(parts, whole...)
	p.Reason = "read in part: " + strings.Join(parts, "; ") + "; frameworks they declare are not listed"
}

// PartialValue is the file node attribute value of a Partial: plain JSON
// values, so a stored and a freshly built node compare equal.
func PartialValue(p *Partial) map[string]any {
	forms := make([]any, len(p.Forms))
	for i, f := range p.Forms {
		forms[i] = f
	}
	var notRead any = p.NotRead
	if p.Whole {
		// Not known: a whole file, section or rest of a script was not
		// read.
		notRead = nil
	}
	return map[string]any{"reason": p.Reason, "forms": forms, "declarations_not_read": notRead}
}

// declared returns the names a manifest declares (rows FN-M1..FN-M8) and,
// for the build manifests FN-M6..FN-M8, what it did not read (row FN-P,
// nil when it read every declaration); ok is false for every file that is
// not one of the forms, or one the pass cannot read (FN-U).
func declared(file, source string) (ecosystem string, names []string, partial *Partial, ok bool) {
	base := path.Base(file)
	switch {
	case base == "package.json":
		names, ok = packageJSON(source)
		return ecosystemNPM, names, nil, ok
	case base == "pyproject.toml":
		names, ok = pyproject(source)
		return ecosystemPython, names, nil, ok
	case strings.HasPrefix(base, "requirements") && strings.HasSuffix(base, ".txt"):
		tag("FN-M3")
		return ecosystemPython, requirements(source), nil, true
	case base == "go.mod":
		tag("FN-M4")
		return ecosystemGo, goRequires(source), nil, true
	case base == "Cargo.toml":
		names, ok = cargo(source)
		return ecosystemCargo, names, nil, ok
	case base == "pom.xml":
		names, partial = pom(source)
		return ecosystemMaven, names, partial, true
	case base == "build.gradle" || base == "build.gradle.kts":
		tag("FN-M7")
		names, partial := gradle(source, base == "build.gradle.kts")
		return ecosystemMaven, names, partial, true
	case base == "composer.json":
		names, partial = composerJSON(source)
		return ecosystemComposer, names, partial, true
	}
	return "", nil, nil, false
}

// packageJSON is row FN-M1: the keys of dependencies and devDependencies.
func packageJSON(source string) ([]string, bool) {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal([]byte(source), &doc); err != nil {
		tag("FN-U")
		return nil, false
	}
	tag("FN-M1")
	var names []string
	for _, section := range []string{"dependencies", "devDependencies"} {
		raw, present := doc[section]
		if !present {
			continue
		}
		var deps map[string]json.RawMessage
		if err := json.Unmarshal(raw, &deps); err != nil {
			// A non-object section claims nothing (FN-U); the other
			// section is still read.
			tag("FN-U")
			continue
		}
		for name := range deps {
			names = append(names, name)
		}
	}
	return names, true
}

// pomDocument is the part of a Maven POM row FN-M6 reads: the direct
// dependencies of the project element, and the dependencies of its
// profiles, which row FN-P counts as not read. Element names match in any
// XML namespace (POM 4.0.0 declares one).
type pomDocument struct {
	XMLName      xml.Name        `xml:"project"`
	Dependencies pomDependencies `xml:"dependencies"`
	Profiles     struct {
		Profile []struct {
			Dependencies pomDependencies `xml:"dependencies"`
		} `xml:"profile"`
	} `xml:"profiles"`
}

type pomDependencies struct {
	Dependency []struct {
		GroupID    string `xml:"groupId"`
		ArtifactID string `xml:"artifactId"`
	} `xml:"dependency"`
}

// pom is row FN-M6: groupId:artifactId of each project/dependencies/
// dependency. The POM is read as XML text, never built: a coordinate
// with a property reference (${...}) names nothing the pass can read.
// What it does not read is counted (row FN-P): a POM that is not
// well-formed XML with a project root (nothing read), a coordinate with a
// property reference or a missing part, and a profile's dependencies.
func pom(source string) ([]string, *Partial) {
	var doc pomDocument
	d := xml.NewDecoder(bytes.NewReader([]byte(source)))
	if err := d.Decode(&doc); err != nil {
		tag("FN-U")
		p := &Partial{}
		p.add(FormMalformed, 0)
		return nil, p
	}
	tag("FN-M6")
	partial := &Partial{}
	var names []string
	for _, dep := range doc.Dependencies.Dependency {
		group, artifact := strings.TrimSpace(dep.GroupID), strings.TrimSpace(dep.ArtifactID)
		switch {
		case strings.Contains(group+artifact, "${"):
			tag("FN-U")
			partial.add(FormProperty, 1)
			continue
		case group == "" || artifact == "":
			tag("FN-U")
			partial.add(FormIncomplete, 1)
			continue
		}
		names = append(names, group+":"+artifact)
	}
	for _, p := range doc.Profiles.Profile {
		if n := len(p.Dependencies.Dependency); n > 0 {
			partial.add(FormProfile, n)
		}
	}
	if len(partial.Forms) == 0 {
		return names, nil
	}
	return names, partial
}

// gradleConfigurations are the dependency configurations row FN-M7 reads
// (Gradle's Java plugin, its deprecated predecessors, and Spring Boot's
// developmentOnly); classpath (build script dependencies) and every other
// configuration are not read.
var gradleConfigurations = []string{"implementation", "api", "compile", "compileOnly", "runtimeOnly", "runtime", "testImplementation", "testCompile",
	"testRuntimeOnly", "developmentOnly"}

// gradleLine is one dependency declaration on its own line: a
// configuration, then one string literal (Groovy quotes or a Kotlin call),
// optionally followed by a line comment.
var gradleLine = regexp.MustCompile(`^\s*([A-Za-z]+)\s*(\(\s*)?(['"])([^'"$\\]*)(['"])\s*(\))?\s*(//.*)?$`)

// gradleCoordinate is group:name with an optional version and classifier
// or extension; group and name are the first two parts.
var gradleCoordinate = regexp.MustCompile(`^([A-Za-z0-9_.-]+):([A-Za-z0-9_.-]+)(:[^:\s]*)*(@[A-Za-z0-9]+)?$`)

// gradleDeclaration is a line that starts with a configuration of the
// closed list and goes on as a dependency declaration does (an argument,
// not a block, a property or an assignment): the lines row FN-P counts
// when the line is not one FN-M7 reads.
var gradleDeclaration = regexp.MustCompile(`^\s*([A-Za-z]+)\s*(\(|['"$A-Za-z])`)

// gradleProject is a dependency on another project of the build
// (`project(':lib')`): no package, nothing to read.
var gradleProject = regexp.MustCompile(`^\s*[A-Za-z]+\s*\(?\s*project\s*\(`)

// gradle is row FN-M7: the group:name of each dependency line. The build
// script is text, never evaluated: it is lexed (GL rows) so that only
// code is read, a line inside a comment or a multi-line string never.
// Lines of a closed-list configuration that FN-M7 does not read are
// counted by form (row FN-P).
func gradle(source string, kotlin bool) ([]string, *Partial) {
	var names []string
	partial := &Partial{}
	masked, complete := maskGradle(source, kotlin)
	if !complete {
		partial.add(FormUnclosed, 0)
	}
	for _, line := range strings.Split(masked, "\n") {
		line = strings.TrimSuffix(line, "\r")
		if m := gradleLine.FindStringSubmatch(line); m != nil && m[3] == m[5] && (m[2] == "") == (m[6] == "") && slices.Contains(gradleConfigurations, m[1]) {
			if c := gradleCoordinate.FindStringSubmatch(m[4]); c != nil {
				names = append(names, c[1]+":"+c[2])
				continue
			}
			tag("FN-U")
			partial.add(FormOther, 1)
			continue
		}
		d := gradleDeclaration.FindStringSubmatch(line)
		if d == nil || !slices.Contains(gradleConfigurations, d[1]) || gradleProject.MatchString(line) {
			continue
		}
		tag("FN-U")
		partial.add(gradleForm(line), 1)
	}
	if len(partial.Forms) == 0 {
		return names, nil
	}
	return names, partial
}

// gradleMap is map notation: the configuration's argument starts with a
// group key (Groovy `group: ...`, Kotlin `group = ...`).
var gradleMap = regexp.MustCompile(`^\s*[A-Za-z]+\s*\(?\s*group\s*[:=]`)

// gradleForm names the form of a declaration line FN-M7 does not read.
func gradleForm(line string) string {
	switch {
	case strings.Contains(line, "libs."):
		return FormCatalog
	case strings.Contains(line, "platform(") || strings.Contains(line, "Platform("):
		return FormPlatform
	case strings.Contains(line, "$"):
		return FormInterpolation
	case gradleMap.MatchString(line):
		return FormMap
	case strings.Contains(line, "files(") || strings.Contains(line, "fileTree("):
		return FormFiles
	}
	return FormOther
}

// composerJSON is row FN-M8: the keys of require and require-dev. A file
// that is not a JSON object, or a section that is not one, is counted as
// not read (row FN-P).
func composerJSON(source string) ([]string, *Partial) {
	var doc map[string]json.RawMessage
	if err := json.Unmarshal([]byte(source), &doc); err != nil {
		tag("FN-U")
		p := &Partial{}
		p.add(FormMalformed, 0)
		return nil, p
	}
	tag("FN-M8")
	partial := &Partial{}
	var names []string
	for _, section := range []string{"require", "require-dev"} {
		raw, present := doc[section]
		if !present {
			continue
		}
		var deps map[string]json.RawMessage
		if err := json.Unmarshal(raw, &deps); err != nil {
			tag("FN-U")
			partial.add(FormNotObject, 0)
			continue
		}
		for name := range deps {
			names = append(names, name)
		}
	}
	if len(partial.Forms) == 0 {
		return names, nil
	}
	return names, partial
}

// pyproject is row FN-M2.
func pyproject(source string) ([]string, bool) {
	doc, err := cargotoml.Parse(source)
	if err != nil {
		tag("FN-U")
		return nil, false
	}
	tag("FN-M2")
	var names []string
	addList := func(v any) {
		list, _ := v.([]any)
		for _, item := range list {
			if s, ok := item.(string); ok {
				if n := requirementName(s); n != "" {
					names = append(names, n)
				}
			}
		}
	}
	addKeys := func(t cargotoml.Table) {
		for k := range t {
			if k != "python" {
				names = append(names, k)
			}
		}
	}
	project := tableAt(doc, "project")
	addList(project["dependencies"])
	for _, v := range tableAt(project, "optional-dependencies") {
		addList(v)
	}
	for _, v := range tableAt(doc, "dependency-groups") {
		addList(v)
	}
	// uv's older spelling of the dev group (T096).
	addList(tableAt(tableAt(doc, "tool"), "uv")["dev-dependencies"])
	poetry := tableAt(tableAt(doc, "tool"), "poetry")
	addKeys(tableAt(poetry, "dependencies"))
	addKeys(tableAt(poetry, "dev-dependencies"))
	for _, g := range tableAt(poetry, "group") {
		if gt, ok := g.(cargotoml.Table); ok {
			addKeys(tableAt(gt, "dependencies"))
		}
	}
	return names, true
}

// requirements is row FN-M3: one PEP 508 name per logical line, read as
// pip's preprocess does (join_lines, then ignore_comments); options,
// includes, URLs and paths are skipped, but a `name @ url` line declares
// its name (T096).
func requirements(source string) []string {
	var names []string
	for _, line := range pipLines(source) {
		line = strings.TrimSpace(pipComment.ReplaceAllString(line, ""))
		if line == "" || strings.HasPrefix(line, "-") || strings.HasPrefix(line, ".") || strings.HasPrefix(line, "/") {
			continue
		}
		if strings.Contains(line, "://") {
			m := urlRequirement.FindStringSubmatch(line)
			if m == nil {
				continue
			}
			line = m[1]
		}
		if n := requirementName(line); n != "" {
			names = append(names, n)
		}
	}
	return names
}

// pipComment is pip's COMMENT_RE: a `#` at the start of a line or after
// whitespace starts a comment.
var pipComment = regexp.MustCompile(`(^|\s+)#.*$`)

// pipCommentLine is COMMENT_RE.match: a line whose comment starts it.
var pipCommentLine = regexp.MustCompile(`^\s*#`)

// urlRequirement is a PEP 508 URL requirement `name[extras] @ url`.
var urlRequirement = regexp.MustCompile(`^([A-Za-z0-9](?:[A-Za-z0-9._-]*[A-Za-z0-9])?)\s*(?:\[[^\]]*\])?\s*@`)

// pipLines is pip's join_lines (pip 26.1.2): a line ending in a backslash
// is joined with the next one, its backslashes at both ends removed,
// unless it is a comment line; a comment line ends a joined line.
func pipLines(source string) []string {
	var out, joined []string
	open := false
	for _, line := range strings.Split(source, "\n") {
		line = strings.TrimSuffix(line, "\r")
		comment := pipCommentLine.MatchString(line)
		if !strings.HasSuffix(line, `\`) || comment {
			if comment {
				line = " " + line
			}
			if open {
				out = append(out, strings.Join(append(joined, line), ""))
				joined, open = nil, false
			} else {
				out = append(out, line)
			}
			continue
		}
		joined = append(joined, strings.Trim(line, `\`))
		open = true
	}
	if open {
		out = append(out, strings.Join(joined, ""))
	}
	return out
}

// goRequires is row FN-M4: the module paths of require directives without
// an indirect comment.
func goRequires(source string) []string {
	var names []string
	inBlock := false
	for _, line := range strings.Split(source, "\n") {
		comment := ""
		if i := strings.Index(line, "//"); i >= 0 {
			line, comment = line[:i], strings.TrimSpace(line[i+2:])
		}
		words := strings.Fields(line)
		if len(words) == 0 {
			continue
		}
		var module string
		switch {
		case inBlock && words[0] == ")":
			inBlock = false
			continue
		case inBlock:
			module = words[0]
		case words[0] == "require" && len(words) >= 2 && words[1] == "(":
			inBlock = true
			continue
		case words[0] == "require" && len(words) >= 3:
			module = words[1]
		default:
			continue
		}
		if comment == "indirect" || strings.HasPrefix(comment, "indirect;") {
			continue
		}
		names = append(names, strings.Trim(module, "\"`"))
	}
	return names
}

// cargo is row FN-M5: every dependency table, a renamed entry by its
// package.
func cargo(source string) ([]string, bool) {
	doc, err := cargotoml.Parse(source)
	if err != nil {
		tag("FN-U")
		return nil, false
	}
	tag("FN-M5")
	var names []string
	for _, t := range cargotoml.AllDependencyTables(doc) {
		for key, entry := range t {
			name := key
			if e, ok := entry.(cargotoml.Table); ok {
				if renamed, ok := e["package"].(string); ok && renamed != "" {
					name = renamed
				}
			}
			names = append(names, name)
		}
	}
	// The aliases dev_dependencies and build_dependencies (T096), read
	// as Cargo 1.97 does: before edition 2024 only, and ignored where the
	// hyphenated table of the same level is present.
	pkg := tableAt(doc, "package")
	if pkg == nil || !aliasEdition(pkg["edition"]) {
		return names, true
	}
	levels := []cargotoml.Table{doc}
	if targets := tableAt(doc, "target"); targets != nil {
		keys := make([]string, 0, len(targets))
		for k := range targets {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			if t := tableAt(targets, k); t != nil {
				levels = append(levels, t)
			}
		}
	}
	for _, level := range levels {
		for _, alias := range [][2]string{{"dev_dependencies", "dev-dependencies"}, {"build_dependencies", "build-dependencies"}} {
			if _, hyphenated := level[alias[1]]; hyphenated {
				continue
			}
			for key, entry := range tableAt(level, alias[0]) {
				name := key
				if e, ok := entry.(cargotoml.Table); ok {
					if renamed, ok := e["package"].(string); ok && renamed != "" {
						name = renamed
					}
				}
				names = append(names, name)
			}
		}
	}
	return names, true
}

// aliasEdition reports an edition under which Cargo still reads the
// underscore dependency tables: absent (2015), 2015, 2018 or 2021.
func aliasEdition(v any) bool {
	if v == nil {
		return true
	}
	s, ok := v.(string)
	return ok && (s == "2015" || s == "2018" || s == "2021")
}

func tableAt(t cargotoml.Table, key string) cargotoml.Table {
	if t == nil {
		return nil
	}
	v, _ := t[key].(cargotoml.Table)
	return v
}

// pep508Name is a valid distribution name (PEP 508).
var pep508Name = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9._-]*[A-Za-z0-9])?$`)

// requirementName is the distribution name at the start of a PEP 508
// requirement, or "" when the text starts with no valid name.
func requirementName(s string) string {
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, " \t<>=!~;[(@,"); i >= 0 {
		s = s[:i]
	}
	if !pep508Name.MatchString(s) {
		return ""
	}
	return s
}

// separators are PEP 503's runs of -, _ and . in a name.
var separators = regexp.MustCompile(`[-_.]+`)

// normalizePython is PEP 503 normalisation.
func normalizePython(name string) string {
	return separators.ReplaceAllString(strings.ToLower(name), "-")
}

// goMajor matches a major-version suffix of a Go module path.
var goMajor = regexp.MustCompile(`^/v([2-9]|[1-9][0-9]+)$`)

// matches reports whether a declared name is the table's package under the
// ecosystem's matching rule.
func matches(ecosystem, table, name string) bool {
	switch ecosystem {
	case ecosystemPython:
		return normalizePython(name) == normalizePython(table)
	case ecosystemGo:
		return name == table || (strings.HasPrefix(name, table) && goMajor.MatchString(name[len(table):]))
	}
	if ecosystem == ecosystemComposer {
		// Composer package names are case-insensitive (lower case by
		// convention; Composer normalises them).
		return strings.EqualFold(name, table)
	}
	return name == table
}

// isRead reports a declared name that is on the read list as written.
func isRead(ecosystem, name string) bool {
	for _, r := range Read[ecosystem] {
		if r == name {
			return true
		}
	}
	return false
}

// match is the table entries a manifest's declared names match, in
// package order, each package once.
func match(ecosystem string, names []string) []Entry {
	seen := map[string]bool{}
	var out []Entry
	for _, f := range Frameworks {
		if f.Ecosystem != ecosystem || seen[f.Package] {
			continue
		}
		for _, n := range names {
			if isRead(ecosystem, n) {
				// A read package is never found-not-read (echo/v4
				// under FN-F28's echo, T108).
				continue
			}
			if matches(ecosystem, f.Package, n) {
				tag(f.ID)
				seen[f.Package] = true
				out = append(out, Entry{Package: f.Package, Framework: f.Label, Area: f.Area})
				break
			}
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Package < out[j].Package })
	return out
}

// areaWords are the areas in words for the diagnostic message.
var areaWords = map[string]string{AreaHTTPRoutes: "HTTP routes", AreaRPC: "RPC", AreaORM: "ORM", AreaCLI: "command line", AreaMCP: "MCP server"}

func message(file string, found []Entry) string {
	parts := make([]string, len(found))
	for i, e := range found {
		parts[i] = fmt.Sprintf("%s (%s, %s)", e.Package, e.Framework, areaWords[e.Area])
	}
	what, it, used := "this framework", "it", "it is"
	if len(found) > 1 {
		what, it, used = "these frameworks", "them", "they are"
	}
	return fmt.Sprintf("%s declares %s; Graphvein does not read %s, so nothing from %s is shown (this does not say %s used)", file, strings.Join(parts, ", "), what, it, used)
}

// Value is the file node attribute value of entries: plain JSON values,
// so a stored and a freshly built node compare equal.
func Value(entries []Entry) []any {
	out := make([]any, len(entries))
	for i, e := range entries {
		out[i] = map[string]any{"package": e.Package, "framework": e.Framework, "area": e.Area}
	}
	return out
}
