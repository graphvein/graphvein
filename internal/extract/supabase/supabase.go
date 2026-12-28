// Package supabase reads what a repository declares for a Supabase project
// besides its migrations (ADR 0130, docs/extract/supabase.md): the edge
// functions the Supabase CLI deploys (row SB-E1), what the module of each
// one runs (row SB-E5) and the storage buckets config.toml declares (row
// SB-S1, with the migration half in internal/extract/schema). It reads
// retained sources, the cached TypeScript facts and the schema records;
// it executes nothing.
package supabase

import (
	"fmt"
	"path"
	"regexp"
	"slices"
	"sort"
	"strings"

	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/extract/cargotoml"
	"github.com/graphvein/graphvein/internal/lang/facts"
	"github.com/graphvein/graphvein/internal/lang/typescript"
	"github.com/graphvein/graphvein/internal/testscope"
)

// Node and edge kinds of ADR 0130.
const (
	KindDBFunction   = "db_function"
	KindEdgeFunction = "edge_function"
	KindBucket       = "storage_bucket"

	EdgeCallsDBFunction = "calls_db_function"
	EdgeInvokes         = "invokes_edge_function"
	EdgeReadsBucket     = "reads_bucket"
	EdgeWritesBucket    = "writes_bucket"
	// EdgeRuns links an edge function to the functions its module calls or
	// hands to the server.
	EdgeRuns = "runs_function"
	// EdgeRunsModule links an edge function to its entry file, whose code
	// outside named functions it runs.
	EdgeRunsModule = "runs_module"
)

// Tool is the schema tool of Supabase migration sets.
const Tool = "supabase"

// ConfigUnreadCode is the diagnostic of a config.toml that is not read.
const ConfigUnreadCode = "supabase_config_unread"

// Row is one row of the discovery contract; docs/extract/supabase.md
// states the rows and TestContract keeps the two 1:1.
type Row struct {
	ID     string
	Branch string
	Forms  []string
}

// Contract lists the rows this package implements.
var Contract = []Row{
	{ID: "SB-E1", Branch: "edgeFunctions", Forms: []string{"directory", "config key", "entrypoint", "no scanned file", "enabled = false"}},
	{ID: "SB-E5", Branch: "runs", Forms: []string{"runs_module", "calls", "Deno.serve", "imported"}},
	{ID: "SB-S1", Branch: "configBuckets", Forms: []string{"[storage.buckets.<name>]", "both sources"}},
}

// Input is what the pass reads.
type Input struct {
	Sources    map[string][]byte
	TypeScript map[string]facts.Facts
	Modules    *typescript.ModuleResolver
	// Schema are the migration-set records of internal/extract/schema; a
	// bucket both sources declare gets "config" added to its declared_in.
	Schema []contract.Node
	Tests  testscope.Rules
	// Withheld names functions that are not emitted (a rejected file's).
	Withheld map[string]string
	// Tag receives the row tag of every branch taken (tests).
	Tag func(string)
}

// Project is one `supabase` directory of the repository.
type Project struct {
	// Dir is the directory, Config its config.toml ("" without one), Set
	// the directory of its migration set ("" without one).
	Dir, Config, Set string
	// Functions are the edge functions by slug, Buckets the declared
	// buckets by id and DBFunctions the functions of the migration set.
	Functions map[string]string
	Buckets   map[string]string
	// UncertainBuckets are the ids a migration may have deleted.
	UncertainBuckets map[string]bool
	DBFunctions      []contract.Node
	// Disabled are the slugs with `enabled = false`: the CLI does not
	// deploy them.
	Disabled map[string]bool
	// FunctionGaps, EdgeGaps and BucketGaps say why the project may hold
	// functions, edge functions or buckets that are not listed.
	FunctionGaps []Gap
	EdgeGaps     []Gap
	BucketGaps   []Gap
	// Unread says why the SQL files of its migrations directory are no
	// migration set ("" when they are, or when there is none).
	Unread string
}

// Gap is one reason a list is incomplete: in a schema ("" for any) and of
// a name ("" for any).
type Gap struct{ Schema, Name, Reason string }

// Output is the pass's result.
type Output struct {
	Nodes       []contract.Node
	Edges       []contract.Edge
	Diagnostics []contract.Diagnostic
	Projects    []*Project
}

// slugPattern is the CLI's function name rule (functions.shared.ts at
// v3.4.0, misc.go FuncSlugPattern at v1.226.5).
var slugPattern = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_-]*$`)

// ValidSlug reports whether a name can be an edge function's.
func ValidSlug(name string) bool { return slugPattern.MatchString(name) }

func (in Input) tag(t string) {
	if in.Tag != nil {
		in.Tag(t)
	}
}

// Link finds the Supabase projects and emits their edge functions and
// configured buckets.
func Link(in Input) Output {
	var out Output
	for _, p := range projects(in) {
		out.Projects = append(out.Projects, p)
		var config cargotoml.Table
		if p.Config != "" {
			parsed, err := cargotoml.Parse(string(in.Sources[p.Config]))
			if err != nil {
				out.Diagnostics = append(out.Diagnostics, contract.Diagnostic{Type: "diagnostic", File: p.Config, Severity: "info", Code: ConfigUnreadCode,
					Message: fmt.Sprintf("%s: %v; the edge functions and storage buckets it declares are not read", p.Config, err)})
				p.BucketGaps = append(p.BucketGaps, Gap{Reason: p.Config + " could not be read"})
				p.EdgeGaps = append(p.EdgeGaps, Gap{Reason: p.Config + " could not be read"})
			}
			config = parsed
		}
		edgeFunctions(in, p, config, &out)
		configBuckets(in, p, config, &out)
	}
	return out
}

// migrationName is the CLI's name rule for a migration file.
var migrationName = regexp.MustCompile(`^[0-9]+_.*\.sql$`)

// projects lists the `supabase` directories that hold a config.toml, SQL
// migrations or an edge function, by path.
func projects(in Input) []*Project {
	byDir := map[string]*Project{}
	// sql are the projects with an SQL file directly in migrations, odd the
	// first entry of that directory whose name is no migration's.
	sql, odd := map[string]bool{}, map[string]string{}
	get := func(dir string) *Project {
		if byDir[dir] == nil {
			byDir[dir] = &Project{Dir: dir, Functions: map[string]string{}, Buckets: map[string]string{}, Disabled: map[string]bool{}, UncertainBuckets: map[string]bool{}}
		}
		return byDir[dir]
	}
	for file := range in.Sources {
		dir := path.Dir(file)
		if before, entry, ok := cutMigrations(file); ok {
			if !strings.Contains(entry, "/") && strings.HasSuffix(entry, ".sql") {
				sql[before] = true
				get(before)
			}
			if entry, _, _ = strings.Cut(entry, "/"); !migrationName.MatchString(entry) && (odd[before] == "" || entry < odd[before]) {
				odd[before] = entry
			}
		}
		if path.Base(file) == "config.toml" && path.Base(dir) == "supabase" {
			get(dir).Config = file
		}
		if path.Base(file) == "index.ts" && slugPattern.MatchString(path.Base(dir)) && path.Base(path.Dir(dir)) == "functions" && path.Base(path.Dir(path.Dir(dir))) == "supabase" {
			get(path.Dir(path.Dir(dir)))
		}
	}
	for _, n := range in.Schema {
		set, _ := n.Attributes["set"].(string)
		if n.Attributes["tool"] != Tool || set == "" {
			continue
		}
		p := get(path.Dir(set))
		p.Set = set
		switch n.Kind {
		case "migration":
			platform, _ := n.Attributes["platform"].(map[string]any)
			if p.FunctionGaps == nil {
				p.FunctionGaps = gaps(platform["functions_not_listed"])
			}
			if p.BucketGaps == nil {
				p.BucketGaps = gaps(platform["buckets_not_listed"])
			}
		case KindDBFunction:
			p.DBFunctions = append(p.DBFunctions, n)
		case KindBucket:
			p.Buckets[n.Name] = n.Identity
			if n.Attributes["uncertain"] == true {
				p.UncertainBuckets[n.Name] = true
			}
		}
	}
	dirs := make([]string, 0, len(byDir))
	for dir := range byDir {
		dirs = append(dirs, dir)
	}
	sort.Strings(dirs)
	list := make([]*Project, 0, len(dirs))
	for _, dir := range dirs {
		p := byDir[dir]
		if p.Set == "" && sql[dir] {
			p.Unread = "the files in " + dir + "/migrations were not read as Supabase migrations"
			if odd[dir] != "" {
				p.Unread += ": " + odd[dir] + " is not named <number>_<name>.sql"
			}
			p.BucketGaps = append(p.BucketGaps, Gap{Reason: p.Unread})
		}
		sort.Slice(p.DBFunctions, func(i, j int) bool { return p.DBFunctions[i].Identity < p.DBFunctions[j].Identity })
		list = append(list, p)
	}
	return list
}

// cutMigrations splits a path at the migrations directory of a Supabase
// project: `<project>/migrations/<entry>`.
func cutMigrations(file string) (project, entry string, ok bool) {
	i := strings.LastIndex("/"+file, "/supabase/migrations/")
	if i < 0 {
		return "", "", false
	}
	return file[:i+len("supabase")], file[i+len("supabase/migrations/"):], true
}

func gaps(v any) []Gap {
	list, _ := v.([]any)
	var out []Gap
	for _, x := range list {
		m, _ := x.(map[string]any)
		g := Gap{Schema: text(m["schema"]), Name: text(m["name"])}
		g.Reason, _ = m["reason"].(string)
		out = append(out, g)
	}
	return out
}

func text(v any) string {
	switch s := v.(type) {
	case string:
		return s
	case *string:
		if s != nil {
			return *s
		}
	}
	return ""
}

// edgeFunctions is row SB-E1's branch: the CLI deploys every directory
// supabase/functions/<slug> with an index.ts whose name is a valid slug,
// and every [functions.<slug>] of config.toml with its entrypoint, read
// from the supabase directory (default functions/<slug>/index.ts).
func edgeFunctions(in Input, p *Project, config cargotoml.Table, out *Output) {
	configured, _ := config["functions"].(cargotoml.Table)
	from := map[string][]string{}
	for file := range in.Sources {
		dir := path.Dir(file)
		if path.Base(file) == "index.ts" && path.Dir(dir) == p.Dir+"/functions" && slugPattern.MatchString(path.Base(dir)) {
			from[path.Base(dir)] = []string{"directory"}
			in.tag("SB-E1/directory")
		}
	}
	for slug, v := range configured {
		if _, ok := v.(cargotoml.Table); ok && slugPattern.MatchString(slug) {
			from[slug] = append(from[slug], "config")
			in.tag("SB-E1/config key")
		}
	}
	slugs := make([]string, 0, len(from))
	for slug := range from {
		slugs = append(slugs, slug)
	}
	sort.Strings(slugs)
	for _, slug := range slugs {
		section, _ := configured[slug].(cargotoml.Table)
		entry := p.Dir + "/functions/" + slug + "/index.ts"
		if v, ok := section["entrypoint"]; ok {
			if s, ok := v.(string); ok && s != "" {
				in.tag("SB-E1/entrypoint")
				entry = path.Join(p.Dir, s)
			}
		}
		attrs := map[string]any{
			"name": slug, "project": p.Dir, "path": "/functions/v1/" + slug, "declared_in": from[slug],
			"entry": entry, "entry_unresolved": false, "enabled": flag(section["enabled"]), "verify_jwt": flag(section["verify_jwt"]),
		}
		if attrs["enabled"] == false {
			in.tag("SB-E1/enabled = false")
			p.Disabled[slug] = true
		}
		file := entry
		source, scanned := in.Sources[entry]
		var span contract.Span
		if scanned {
			span = whole(source)
		} else {
			in.tag("SB-E1/no scanned file")
			attrs["entry_unresolved"] = true
			file, source = p.Config, in.Sources[p.Config]
			span = sectionSpan(source, "functions", slug)
		}
		if testscope.Classify(file, in.Tests) == testscope.Test {
			attrs["scope"] = "test"
		}
		n := node(KindEdgeFunction, file, slug, slug, span, source, attrs)
		p.Functions[slug] = n.Identity
		out.Nodes = append(out.Nodes, n)
		out.Edges = append(out.Edges, contains(file, n))
		if scanned {
			runs(in, entry, n.Identity, out)
		}
	}
}

func flag(v any) any {
	switch v {
	case cargotoml.Scalar("true"):
		return true
	case cargotoml.Scalar("false"):
		return false
	}
	return nil
}

// serveModules are the modules whose serve(handler) starts an edge
// function's server besides the Deno.serve global.
var serveModule = regexp.MustCompile(`^(https://deno\.land/std(@[^/]+)?/http/server\.ts|(jsr:)?@std/http(@[^/]+)?(/server)?)$`)

// runs is row SB-E5's branch: the functions the entry module calls outside
// its own named functions (the inline handler of Deno.serve is such code),
// and a function it hands to Deno.serve or serve. A call inside an inline
// function counts only when each function around it is an argument of a call
// (a handler, a middleware) or is called where it is written: a function
// that is only stored may never run. The target is a function of the file or
// one the module resolver finds; any other callee is left out.
func runs(in Input, entry, id string, out *Output) {
	f, ok := in.TypeScript[entry]
	if !ok || f.Routes == nil || typescript.Rejected(f) {
		return
	}
	fileID, err := contract.Identity("file", entry, entry)
	if err != nil {
		return
	}
	in.tag("SB-E5/runs_module")
	out.Edges = append(out.Edges, contract.Edge{Type: "edge", Kind: EdgeRunsModule, Source: id, Target: fileID, Provenance: "fact", Confidence: 1, Evidence: []contract.Evidence{{File: entry, Span: whole(in.Sources[entry])}}})
	declared := map[string]string{}
	for _, n := range f.Nodes {
		if n.Kind == "function" {
			declared[n.QualifiedName] = n.Identity
		}
	}
	run := runScopes(f)
	found := map[string][]contract.Evidence{}
	add := func(c facts.ClientCall, scope int, e facts.RouteExpr, form string) {
		target := functionOf(in, entry, f, declared, scope, e)
		if target == "" || in.Withheld[target] != "" {
			return
		}
		in.tag("SB-E5/" + form)
		if !strings.HasPrefix(target, "function:"+escaped(entry)+"#") {
			in.tag("SB-E5/imported")
		}
		ev := contract.Evidence{File: entry, Span: c.Span}
		if !slices.Contains(found[target], ev) {
			found[target] = append(found[target], ev)
		}
	}
	for _, c := range f.Routes.Clients {
		if c.Expression.Kind != "call_expression" || c.Expression.Object == nil || !run(c.Scope) {
			continue
		}
		if serves(f, c) {
			for _, a := range c.Expression.Args {
				if a.Kind == "identifier" {
					add(c, c.Scope, a, "Deno.serve")
				}
			}
			continue
		}
		if c.Owner == fileID {
			add(c, c.Scope, *c.Expression.Object, "calls")
		}
	}
	targets := make([]string, 0, len(found))
	for t := range found {
		targets = append(targets, t)
	}
	sort.Strings(targets)
	for _, t := range targets {
		out.Edges = append(out.Edges, contract.Edge{Type: "edge", Kind: EdgeRuns, Source: id, Target: t, Provenance: "fact", Confidence: 1, Evidence: found[t]})
	}
}

// runScopes reports the scopes whose code the module hands on or runs: no
// function around the scope, or only functions that are an argument of a call
// or the callee of one.
func runScopes(f facts.Facts) func(int) bool {
	used := map[int]bool{}
	for _, c := range f.Routes.Clients {
		if c.Expression.Kind != "call_expression" {
			continue
		}
		for _, a := range c.Expression.Args {
			if strings.Contains(a.Kind, "function") {
				used[a.Offset] = true
			}
		}
		if o := c.Expression.Object; o != nil && strings.Contains(o.Kind, "function") {
			used[o.Offset] = true
		}
	}
	scopes := f.Routes.Scopes
	return func(scope int) bool {
		for s := scope; s >= 0 && s < len(scopes); s = scopes[s].Parent {
			if scopes[s].Function && !used[scopes[s].Start] {
				return false
			}
			if scopes[s].Parent == s {
				break
			}
		}
		return true
	}
}

func escaped(file string) string {
	id, _ := contract.Identity("function", file, "x")
	return strings.TrimSuffix(strings.TrimPrefix(id, "function:"), "#x")
}

// serves reports Deno.serve(...) with the global Deno, or serve(...)
// imported from the standard library's HTTP server.
func serves(f facts.Facts, c facts.ClientCall) bool {
	o := *c.Expression.Object
	if o.Kind == "member_expression" && o.Name == "serve" && o.Object != nil && o.Object.Kind == "identifier" && o.Object.Name == "Deno" {
		_, bound := binding(f, c.Scope, "Deno")
		return !bound
	}
	if o.Kind == "identifier" {
		b, ok := binding(f, c.Scope, o.Name)
		return ok && b.Export == "serve" && serveModule.MatchString(b.Module)
	}
	return false
}

func binding(f facts.Facts, scope int, name string) (facts.RouteBinding, bool) {
	scopes := f.Routes.Scopes
	for s := scope; s >= 0 && s < len(scopes); s = scopes[s].Parent {
		if b, ok := scopes[s].Bindings[name]; ok {
			return b, true
		}
		if scopes[s].Parent == s {
			break
		}
	}
	return facts.RouteBinding{}, false
}

// functionOf is the identity of the function an identifier names: a
// function of the file bound at module level, or an imported one.
func functionOf(in Input, file string, f facts.Facts, declared map[string]string, scope int, e facts.RouteExpr) string {
	if e.Kind != "identifier" {
		return ""
	}
	b, ok := binding(f, scope, e.Name)
	if !ok {
		return ""
	}
	if b.Module != "" {
		if in.Modules == nil {
			return ""
		}
		x := in.Modules.ImportBinding(file, b.Module, b.Export, "")
		if x.External || x.Ambiguous || x.Namespace || x.Aliased || !strings.HasPrefix(x.Identity, "function:") {
			return ""
		}
		return x.Identity
	}
	if top, ok := f.Routes.Scopes[0].Bindings[e.Name]; !ok || top.Value.Kind != "function" || b.Value.Kind != "function" || b.ReturnScope != top.ReturnScope {
		return ""
	}
	return declared[e.Name]
}

// configBuckets is the config half of row SB-S1: every
// [storage.buckets.<name>] of config.toml. A bucket the migrations insert
// too keeps its migration record, with "config" added to declared_in.
func configBuckets(in Input, p *Project, config cargotoml.Table, out *Output) {
	storage, _ := config["storage"].(cargotoml.Table)
	buckets, _ := storage["buckets"].(cargotoml.Table)
	names := make([]string, 0, len(buckets))
	for name, v := range buckets {
		if _, ok := v.(cargotoml.Table); ok {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	for _, name := range names {
		section := buckets[name].(cargotoml.Table)
		if id := p.Buckets[name]; id != "" {
			// config.toml declares it whatever the migrations do.
			delete(p.UncertainBuckets, name)
			in.tag("SB-S1/both sources")
			for i := range in.Schema {
				if in.Schema[i].Identity == id {
					in.Schema[i].Attributes["declared_in"] = []string{"migration", "config"}
					in.Schema[i].Attributes["uncertain"] = false
				}
			}
			continue
		}
		in.tag("SB-S1/[storage.buckets.<name>]")
		attrs := map[string]any{"name": name, "display_name": name, "public": flag(section["public"]), "set": p.Set, "tool": Tool, "project": p.Dir, "declared_in": []string{"config"}}
		source := in.Sources[p.Config]
		n := node(KindBucket, p.Config, name, name, sectionSpan(source, "storage.buckets", name), source, attrs)
		p.Buckets[name] = n.Identity
		out.Nodes = append(out.Nodes, n)
		out.Edges = append(out.Edges, contains(p.Config, n))
	}
}

func node(kind, file, qualified, name string, span contract.Span, source []byte, attrs map[string]any) contract.Node {
	id, _ := contract.Identity(kind, file, qualified)
	return contract.Node{Type: "node", Identity: id, Kind: kind, Level: 4, Name: name, QualifiedName: qualified, File: file, Span: &span,
		ContentHash: contract.ContentHash(slice(source, span)), Attributes: attrs}
}

func contains(file string, n contract.Node) contract.Edge {
	id, _ := contract.Identity("file", file, file)
	return contract.Edge{Type: "edge", Kind: "contains", Source: id, Target: n.Identity, Provenance: "fact", Confidence: 1, Evidence: []contract.Evidence{{File: file, Span: *n.Span}}}
}

// whole is the span of a source: line 1 to its end.
func whole(source []byte) contract.Span {
	lines := strings.Split(string(source), "\n")
	return contract.Span{StartLine: 1, EndLine: len(lines), EndColumn: len(lines[len(lines)-1])}
}

var tableHeader = regexp.MustCompile(`^\s*\[\s*([^\]]+?)\s*\]\s*(#.*)?$`)

// sectionSpan is the span of a config table's header to its last line before
// the next header or blank line; the first line when it is written another
// way (dotted or inline).
func sectionSpan(source []byte, parent, name string) contract.Span {
	lines := strings.Split(string(source), "\n")
	for i, line := range lines {
		m := tableHeader.FindStringSubmatch(line)
		if m == nil || m[1] != parent+"."+name && m[1] != parent+`."`+name+`"` && m[1] != parent+`.'`+name+`'` {
			continue
		}
		end := i
		for j := i + 1; j < len(lines) && strings.TrimSpace(lines[j]) != "" && tableHeader.FindString(lines[j]) == ""; j++ {
			end = j
		}
		return contract.Span{StartLine: i + 1, EndLine: end + 1, EndColumn: len(lines[end])}
	}
	return contract.Span{StartLine: 1, EndLine: 1, EndColumn: len(lines[0])}
}

// slice is the source text of a span.
func slice(source []byte, s contract.Span) []byte {
	lines := strings.SplitAfter(string(source), "\n")
	if s.EndLine > len(lines) {
		return source
	}
	text := strings.Join(lines[s.StartLine-1:s.EndLine-1], "")
	last := lines[s.EndLine-1]
	return []byte(text + last[:min(s.EndColumn, len(last))])
}

// ProjectOf finds the project a file's Supabase client talks to (row
// SB-P1): the nearest `supabase` directory at or above the file within its
// package, else the one project inside the package, else the nearest above
// the package. Several candidates give none, with their directories. A
// project elsewhere in the repository (another application's, an example's)
// is never taken.
func ProjectOf(list []*Project, file string, sources map[string][]byte) (*Project, []string) {
	at := func(dir string) *Project {
		for _, p := range list {
			if p.Dir == dir {
				return p
			}
		}
		return nil
	}
	choose := func(candidates []*Project) (*Project, []string) {
		if len(candidates) == 1 {
			return candidates[0], nil
		}
		var dirs []string
		for _, p := range candidates {
			dirs = append(dirs, p.Dir)
		}
		return nil, dirs
	}
	inPackage := true
	for dir := path.Dir(file); ; dir = path.Dir(dir) {
		if path.Base(dir) == "supabase" {
			if p := at(dir); p != nil {
				return p, nil
			}
		}
		if p := at(path.Join(dir, "supabase")); p != nil {
			return p, nil
		}
		if _, ok := sources[path.Join(dir, "package.json")]; ok && inPackage {
			inPackage = false
			var inside []*Project
			for _, p := range list {
				if dir == "." || strings.HasPrefix(p.Dir, dir+"/") {
					inside = append(inside, p)
				}
			}
			if len(inside) > 0 {
				return choose(inside)
			}
		}
		if dir == "." || dir == "/" {
			break
		}
	}
	return nil, nil
}
