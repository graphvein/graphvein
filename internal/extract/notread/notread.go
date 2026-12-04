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
	"encoding/json"
	"fmt"
	"path"
	"regexp"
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
	// ADR 0103 Revision 3: the libraries the T104 language families were
	// to read. The families are not merged, so these are found, not read;
	// a family that merges moves its packages to Read in the same change.
	{"FN-F70", ecosystemNPM, "commander", "Commander.js", AreaCLI},
	{"FN-F71", ecosystemNPM, "@commander-js/extra-typings", "Commander.js", AreaCLI},
	{"FN-F72", ecosystemNPM, "yargs", "yargs", AreaCLI},
	{"FN-F73", ecosystemNPM, "@modelcontextprotocol/sdk", "MCP TypeScript SDK", AreaMCP},
	{"FN-F74", ecosystemNPM, "@modelcontextprotocol/server", "MCP TypeScript SDK", AreaMCP},
	{"FN-F75", ecosystemPython, "click", "Click", AreaCLI},
	{"FN-F76", ecosystemPython, "typer", "Typer", AreaCLI},
	{"FN-F77", ecosystemPython, "mcp", "MCP Python SDK", AreaMCP},
	{"FN-F78", ecosystemPython, "fastmcp", "FastMCP (Python)", AreaMCP},
	{"FN-F79", ecosystemPython, "fastmcp-slim", "FastMCP (Python)", AreaMCP},
	{"FN-F80", ecosystemGo, "github.com/spf13/cobra", "Cobra", AreaCLI},
	{"FN-F81", ecosystemGo, "github.com/modelcontextprotocol/go-sdk", "MCP Go SDK", AreaMCP},
	{"FN-F82", ecosystemGo, "github.com/mark3labs/mcp-go", "mcp-go", AreaMCP},
	{"FN-F83", ecosystemCargo, "clap", "clap", AreaCLI},
	{"FN-F84", ecosystemCargo, "clap_derive", "clap", AreaCLI},
	{"FN-F85", ecosystemCargo, "clap_builder", "clap", AreaCLI},
	{"FN-F86", ecosystemCargo, "rmcp", "rmcp", AreaMCP},
	{"FN-F87", ecosystemCargo, "rmcp-macros", "rmcp", AreaMCP},
	{"FN-F88", ecosystemPython, "typer-slim", "Typer", AreaCLI},
}

// Read lists, per ecosystem, the packages whose framework a Graphvein
// reader reads in whole or in part (the table's "Read list"). The
// framework table and this list are disjoint.
var Read = map[string][]string{
	ecosystemNPM: {"express", "express-promise-router", "next", "@angular/core", "@angular/router", "@angular/common", "@tauri-apps/api", "axios", "swr",
		"@hey-api/client-fetch", "orval", "@supabase/supabase-js", "prisma", "@prisma/client", "drizzle-orm", "drizzle-kit", "sequelize", "typeorm", "@nestjs/typeorm"},
	ecosystemPython: {"fastapi", "starlette", "sqlmodel", "sqlalchemy", "alembic", "pydantic"},
	ecosystemGo:     {"github.com/go-chi/chi", "github.com/gin-gonic/gin", "github.com/labstack/echo/v4", "github.com/gorilla/mux", "gorm.io/gorm", "github.com/jinzhu/gorm"},
	ecosystemCargo:  {"axum", "tauri", "diesel", "sqlx"},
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
// manifest path (for the manifest's file node). A manifest it cannot read
// claims nothing (row FN-U); one manifest never affects another.
func Link(sources map[string][]byte) ([]contract.Diagnostic, map[string][]Entry) {
	files := make([]string, 0, len(sources))
	for p := range sources {
		files = append(files, p)
	}
	sort.Strings(files)
	var diags []contract.Diagnostic
	entries := map[string][]Entry{}
	for _, file := range files {
		ecosystem, names, ok := declared(file, string(sources[file]))
		if !ok {
			continue
		}
		found := match(ecosystem, names)
		if len(found) == 0 {
			continue
		}
		entries[file] = found
		diags = append(diags, contract.Diagnostic{Type: "diagnostic", File: file, Severity: "info", Code: Code, Message: message(file, found)})
	}
	return diags, entries
}

// declared returns the names a manifest declares (rows FN-M1..FN-M5); ok
// is false for every file that is not one of the forms, or one the pass
// cannot read (FN-U).
func declared(file, source string) (ecosystem string, names []string, ok bool) {
	base := path.Base(file)
	switch {
	case base == "package.json":
		names, ok = packageJSON(source)
		return ecosystemNPM, names, ok
	case base == "pyproject.toml":
		names, ok = pyproject(source)
		return ecosystemPython, names, ok
	case strings.HasPrefix(base, "requirements") && strings.HasSuffix(base, ".txt"):
		tag("FN-M3")
		return ecosystemPython, requirements(source), true
	case base == "go.mod":
		tag("FN-M4")
		return ecosystemGo, goRequires(source), true
	case base == "Cargo.toml":
		names, ok = cargo(source)
		return ecosystemCargo, names, ok
	}
	return "", nil, false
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
