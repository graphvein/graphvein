package pages

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"maps"
	"net/url"
	"slices"
	"strings"

	"github.com/graphvein/graphvein/internal/changes"
	"github.com/graphvein/graphvein/internal/contract"
	"github.com/graphvein/graphvein/internal/store"
	"github.com/graphvein/graphvein/internal/testscope"
)

// View reads a view of API v0 in process: the places are made from the answers
// the web page shows, so both say the same.
type View interface {
	Read(ctx context.Context, path string, q url.Values) (json.RawMessage, error)
}

// Source is a repository with an index.
type Source struct {
	View       View
	Store      store.Store
	Repository string
	// Root is the checkout; empty when there is none here. Documents and
	// comments are then left out.
	Root  string
	Tests testscope.Rules
}

// The blocks and their limits. A block is cut from its end, to floor entries
// at the least, when the package gets longer than MaxPackage.
const (
	MaxPackage = 32000

	maxParts     = 12
	maxLinks     = 12
	maxRoutes    = 20
	maxCommands  = 10
	maxTables    = 15
	maxOutside   = 10
	maxCode      = 12
	maxNotRead   = 6
	maxDocuments = 8

	floor = 4
)

// facts are the places of one index, before the limits.
type facts struct {
	src                                                            Source
	places                                                         map[string]*Place // by key
	parts, links, routes, commands, tables, outside, code, notRead []string
	// shape orders the code block, by key.
	shape map[string]callShape
	// calledFrom counts the other files that call a function, by identity.
	calledFrom map[string]int
	// touched are the tables a function uses, calls the functions it calls;
	// both say what a route does with tables.
	touched    map[string][]tableUse
	calls      map[string][]string
	tableNames map[string]string
	// unread are the uses of tables whose table Graphvein could not read.
	unread *changes.UnknownUses
	// folders stand in the code block of a repository without calls.
	folders []string
	// callers are the client calls linked to a route, by key.
	callers map[string]int
	files   []contract.File
	disk    *disk
	// symbols and tableNames are what documents can name.
	nodes []contract.Node
}

// tableUse is one use of a table by a function.
type tableUse struct {
	table        string
	writes, fact bool
}

// tablesOf says what a handler and the functions it calls directly do with
// tables: "writes invitations and team_members (inferred)". The last entry says
// that they may use more, "" when every use was read.
func (f *facts) tablesOf(handler string) []string {
	var out []string
	for _, writes := range []bool{true, false} {
		names, inferred := []string{}, false
		for _, id := range append([]string{handler}, f.calls[handler]...) {
			for _, u := range f.touched[id] {
				name := f.tableNames[u.table]
				if u.writes != writes || name == "" {
					continue
				}
				inferred = inferred || !u.fact
				if !slices.Contains(names, name) {
					names = append(names, name)
				}
			}
		}
		if len(names) == 0 {
			continue
		}
		slices.Sort(names)
		fact := "reads " + some(names, 3)
		if writes {
			fact = "writes " + some(names, 3)
		}
		if inferred {
			fact += " (inferred)"
		}
		out = append(out, fact)
	}
	unread := f.unread.By(handler)
	for _, id := range f.calls[handler] {
		unread += f.unread.By(id)
	}
	return append(out, mayUse(unread, len(out) > 0))
}

// mayUse says that code uses tables whose names Graphvein could not read, ""
// for none; known says that it read others.
func mayUse(unread int, known bool) string {
	if known {
		return unreadUses("may use tables in other ways", unread)
	}
	return unreadUses("may use tables", unread)
}

func unreadUses(may string, unread int) string {
	if unread == 0 {
		return ""
	}
	return may + ": Graphvein couldn't read " + Count(unread, "use")
}

// collect reads the views and the call edges.
func collect(ctx context.Context, src Source) (*facts, error) {
	f := &facts{src: src, places: map[string]*Place{}, callers: map[string]int{}, shape: map[string]callShape{}, calledFrom: map[string]int{}, disk: newDisk(src.Root)}
	var err error
	if f.files, err = src.Store.Files(ctx, src.Repository); err != nil {
		return nil, fmt.Errorf("reading files: %w", err)
	}
	for _, step := range []func(context.Context) error{f.readArchitecture, f.readEndpoints, f.readTables, f.readCode, f.readNotRead} {
		if err := step(ctx); err != nil {
			return nil, err
		}
	}
	return f, nil
}

func (f *facts) read(ctx context.Context, path string, q url.Values, into any) error {
	raw, err := f.src.View.Read(ctx, path, q)
	if err != nil {
		return fmt.Errorf("reading %s: %w", path, err)
	}
	if err := json.Unmarshal(raw, into); err != nil {
		return fmt.Errorf("reading %s: %w", path, err)
	}
	return nil
}

// add keeps a place under its key and returns the key; the first of two places
// with one key stays.
func (f *facts) add(p Place) string {
	p.Name = field(p.Name)
	for i := range p.Facts {
		p.Facts[i] = field(p.Facts[i])
	}
	p.Facts = slices.DeleteFunc(p.Facts, func(s string) bool { return s == "" })
	if f.places[p.Key] == nil {
		f.places[p.Key] = &p
	}
	return p.Key
}

func (f *facts) test(file string) bool {
	return testscope.Classify(file, f.src.Tests) != ""
}

// Words for the component kinds of the architecture view.
var kindWords = map[string]string{
	"server": "server", "tauri_core": "Tauri core", "cli": "command-line program", "mcp_server": "MCP server",
	"client": "client", "schema_source": "database schema", "binary": "program", "docs_site": "documentation site",
	"package": "package", "deploy_service": "service of a Compose file",
}

var familyWords = map[string]string{
	"http": "HTTP", "tauri_ipc": "desktop IPC", "sql": "SQL", "in_process": "in the same process", "server_action": "Next.js server actions",
}

type architecture struct {
	Components []component `json:"components"`
	Links      []partLink  `json:"links"`
	Databases  []struct {
		ID     string  `json:"id"`
		Tool   *string `json:"tool"`
		Tables int     `json:"tables"`
		Engine struct {
			Value string `json:"value"`
			State string `json:"state"`
		} `json:"engine"`
		Accessors []struct {
			Component  string `json:"component"`
			MayAlsoUse int    `json:"may_also_use"`
		} `json:"accessors"`
	} `json:"databases"`
	External []externalSystem `json:"external_systems"`
	NotRead  struct {
		Known      bool    `json:"known"`
		Reason     *string `json:"reason"`
		Frameworks []struct {
			Framework string   `json:"framework"`
			Area      string   `json:"area"`
			Manifests []string `json:"manifests"`
			Evidence  string   `json:"evidence"`
			FileCount int      `json:"file_count"`
		} `json:"frameworks"`
	} `json:"frameworks_not_read"`
}

type partLink struct {
	ID         string         `json:"id"`
	Family     string         `json:"family"`
	Source     string         `json:"source"`
	Target     string         `json:"target"`
	Count      int            `json:"count"`
	Tiers      map[string]int `json:"tiers"`
	Repository string         `json:"repository"`
}

type externalSystem struct {
	ID       string `json:"id"`
	Host     string `json:"host"`
	Calls    int    `json:"calls"`
	Inferred int    `json:"inferred"`
	Callers  []struct {
		Component string `json:"component"`
	} `json:"callers"`
}

type component struct {
	ID         string   `json:"id"`
	Directory  string   `json:"directory"`
	Name       string   `json:"name"`
	State      string   `json:"state"`
	Kinds      []string `json:"kinds"`
	Frameworks []string `json:"frameworks"`
	Visibility string   `json:"visibility"`
	Manifests  []struct {
		File    string  `json:"file"`
		Package *string `json:"package"`
	} `json:"manifests"`
	Role struct {
		ID    string `json:"id"`
		Label string `json:"label"`
	} `json:"role"`
	Technology []string `json:"technology"`
	Counts     struct {
		Files  int `json:"files"`
		Routes int `json:"routes"`
		Tables int `json:"tables"`
	} `json:"counts"`
}

func (f *facts) readArchitecture(ctx context.Context) error {
	var a architecture
	if err := f.read(ctx, "/api/v0/architecture", nil, &a); err != nil {
		return err
	}
	names := map[string]string{}
	rank := func(c component) int {
		switch {
		case c.State == "unassigned":
			return 2
		case c.Visibility == "folded":
			return 1
		}
		return 0
	}
	slices.SortStableFunc(a.Components, func(x, y component) int {
		return cmp.Or(cmp.Compare(rank(x), rank(y)), cmp.Compare(y.Counts.Routes, x.Counts.Routes), cmp.Compare(y.Counts.Files, x.Counts.Files), cmp.Compare(x.ID, y.ID))
	})
	for _, c := range a.Components {
		if c.Name == "" || c.Name == "." {
			c.Name = f.src.Repository
		}
		names[c.ID] = c.Name
		if c.State == "unassigned" {
			names[c.ID] = "files outside every package"
		}
		if c.Visibility == "hidden" {
			continue
		}
		p := Place{Kind: KindPart, Key: "part:" + c.ID, Name: c.Name}
		if c.State == "unassigned" {
			p.Name = "files outside every package"
			p.Facts = []string{Count(c.Counts.Files, "file")}
			f.parts = append(f.parts, f.add(p))
			continue
		}
		// The role as the map names it, then what else its code holds.
		var words []string
		if c.Role.ID != "unknown" && c.Role.Label != "" {
			words = append(words, c.Role.Label)
		}
		for _, k := range c.Kinds {
			if k == "package" || k == "client" {
				// What a component is says its role alone: a manifest makes no
				// package, and one call no client.
				continue
			}
			if w := kindWords[k]; w != "" && !strings.EqualFold(w, c.Role.Label) {
				words = append(words, w)
			}
		}
		folder := "folder " + c.Directory
		if c.Directory == "." {
			folder = "the root folder"
		}
		p.Facts = append(append(words, c.Technology...), folder, Count(c.Counts.Files, "file"))
		if c.Counts.Routes > 0 {
			p.Facts = append(p.Facts, Count(c.Counts.Routes, "route"))
		}
		if c.Counts.Tables > 0 {
			p.Facts = append(p.Facts, Count(c.Counts.Tables, "table"))
		}
		for _, m := range c.Manifests {
			if p.File == "" {
				p.File, p.Line = m.File, 1
			}
			if m.Package != nil {
				p.Anchors = append(p.Anchors, Anchor{Identity: *m.Package, Name: c.Name, File: m.File})
			}
		}
		f.parts = append(f.parts, f.add(p))
	}
	databases := map[string]string{}
	// unread are the uses of a database by a part that no link counts.
	unread := map[[2]string]int{}
	for _, d := range a.Databases {
		set := strings.TrimPrefix(d.ID, "database:")
		if d.Tool != nil {
			set = strings.TrimPrefix(set, "models/"+*d.Tool+"/")
		}
		databases[d.ID] = "database " + set
		for _, a := range d.Accessors {
			unread[[2]string{a.Component, d.ID}] = a.MayAlsoUse
		}
		if set == "." || set == "" {
			databases[d.ID] = "database of " + f.src.Repository
		}
		p := Place{Kind: KindOutside, Key: "outside:" + d.ID, Name: databases[d.ID]}
		if d.Engine.State == "proven" {
			p.Facts = append(p.Facts, d.Engine.Value)
		}
		p.Facts = append(p.Facts, Count(d.Tables, "table"))
		if d.Tool != nil {
			p.Facts = append(p.Facts, "read from "+*d.Tool)
		}
		f.outside = append(f.outside, f.add(p))
	}
	slices.SortStableFunc(a.External, func(x, y externalSystem) int {
		return cmp.Or(cmp.Compare(y.Calls, x.Calls), cmp.Compare(x.Host, y.Host))
	})
	for _, e := range a.External {
		var from []string
		for _, c := range e.Callers {
			from = append(from, cmp.Or(names[c.Component], c.Component))
		}
		p := Place{Kind: KindOutside, Key: "outside:" + e.ID, Name: e.Host, Facts: []string{Count(e.Calls, "call") + someInferred(e.Inferred, e.Calls), "called by " + some(from, 3)}}
		f.outside = append(f.outside, f.add(p))
	}
	slices.SortStableFunc(a.Links, func(x, y partLink) int {
		return cmp.Or(cmp.Compare(y.Count, x.Count), cmp.Compare(x.ID, y.ID))
	})
	for _, l := range a.Links {
		target := cmp.Or(names[l.Target], databases[l.Target], l.Target)
		if l.Repository != "" {
			target += " in the repository " + l.Repository
		}
		noun := "call"
		if l.Family == "sql" || l.Family == "in_process" {
			noun = "use"
		}
		inferred := 0
		for tier, n := range l.Tiers {
			if tier != "fact" {
				inferred += n
			}
		}
		p := Place{Kind: KindLink, Key: "link:" + l.ID, Name: cmp.Or(names[l.Source], l.Source) + " to " + target,
			Facts: []string{familyWords[l.Family], Count(l.Count, noun) + someInferred(inferred, l.Count), unreadUses("there may be more", unread[[2]string{l.Source, l.Target}])}}
		f.links = append(f.links, f.add(p))
	}
	for _, w := range a.NotRead.Frameworks {
		p := Place{Kind: KindNotRead, Key: "not_read:framework:" + w.Framework + ":" + w.Area, Name: w.Framework + " (" + areaWord(w.Area) + ")"}
		if w.Evidence == "code" {
			p.Facts = []string{"found in " + Count(w.FileCount, "file"), "not read by Graphvein"}
		} else {
			p.Facts = []string{"named in " + some(w.Manifests, 1), "not read by Graphvein"}
		}
		f.notRead = append(f.notRead, f.add(p))
	}
	if !a.NotRead.Known {
		f.notRead = append(f.notRead, f.add(Place{Kind: KindNotRead, Key: "not_read:frameworks", Name: "Frameworks that Graphvein does not read: not known for this index"}))
	}
	return nil
}

var areaWords = map[string]string{"http_routes": "HTTP routes", "rpc": "remote calls", "orm": "tables", "cli": "commands", "mcp": "MCP tools"}

func areaWord(area string) string { return cmp.Or(areaWords[area], strings.ReplaceAll(area, "_", " ")) }

// someInferred says how many of a number Graphvein concluded instead of read.
func someInferred(n, all int) string {
	switch {
	case n == 0:
		return ""
	case n == all:
		return " (inferred)"
	}
	return fmt.Sprintf(" (%d inferred)", n)
}

// some names the first few of a list: "a, b and 4 more".
func some(list []string, limit int) string {
	if len(list) <= limit {
		return and(list)
	}
	return strings.Join(list[:limit], ", ") + fmt.Sprintf(" and %d more", len(list)-limit)
}

func and(list []string) string {
	if len(list) < 2 {
		return strings.Join(list, "")
	}
	return strings.Join(list[:len(list)-1], ", ") + " and " + list[len(list)-1]
}

type endpoint struct {
	Framework     *string `json:"framework"`
	ID            string  `json:"id"`
	Name          string  `json:"name"`
	Method        *string `json:"method"`
	Path          any     `json:"path"` // a string of a route, a list of a command
	PathCount     int     `json:"path_count"`
	PrefixUnknown *struct {
		Path string `json:"path"`
	} `json:"prefix_unknown"`
	File               string  `json:"file"`
	Line               *int    `json:"line"`
	CallerCount        int     `json:"caller_count"`
	ProjectCallerCount *int    `json:"project_caller_count"`
	Action             *string `json:"action"`
	Command            *string `json:"command"`
	Program            *string `json:"program"`
	Tool               *string `json:"tool"`
	HandlerID          *string `json:"handler_id"`
	Tier               string  `json:"tier"`
	TestOnly           bool    `json:"test_only"`
}

func (e endpoint) place(kind string) Place {
	p := Place{Kind: kind, Key: kind + ":" + e.ID, Name: e.Name, File: e.File, Anchors: []Anchor{{Identity: e.ID, File: e.File}}}
	if e.Line != nil {
		p.Line = *e.Line
	}
	if e.HandlerID != nil {
		p.handler = *e.HandlerID
	}
	if e.Tier == "inferred" {
		p.Facts = append(p.Facts, "inferred")
	}
	return p
}

func (f *facts) readEndpoints(ctx context.Context) error {
	var a struct {
		Transports []struct {
			Transport string     `json:"transport"`
			Endpoints []endpoint `json:"endpoints"`
		} `json:"transports"`
	}
	if err := f.read(ctx, "/api/v0/api/endpoints", url.Values{"transport": {"all"}, "tier": {"all"}}, &a); err != nil {
		return err
	}
	guessed := map[string]int{}
	for _, kind := range []string{"calls_route", "calls_action"} {
		edges, err := f.src.Store.EdgesOfKind(ctx, f.src.Repository, kind)
		if err != nil {
			return fmt.Errorf("reading %s edges: %w", kind, err)
		}
		for _, e := range edges {
			if e.Provenance != "fact" && !f.test(identityFile(e.Source)) {
				guessed[e.Target]++
			}
		}
	}
	for _, t := range a.Transports {
		for _, e := range t.Endpoints {
			switch t.Transport {
			case "http":
				p := e.place(KindRoute)
				method := "ANY"
				if e.Method != nil {
					method = *e.Method
				}
				path, _ := e.Path.(string)
				switch {
				case path != "":
				case e.PrefixUnknown != nil:
					path = e.PrefixUnknown.Path
				default:
					path = "(path not known)"
				}
				p.Name = method + " " + path
				if e.PathCount > 1 {
					p.Facts = append(p.Facts, Count(e.PathCount, "path"))
				}
				callers, inferred := e.CallerCount, min(guessed[e.ID], e.CallerCount)
				if e.ProjectCallerCount != nil {
					// Links between repositories rest on their matching paths.
					callers, inferred = callers+*e.ProjectCallerCount, inferred+*e.ProjectCallerCount
				}
				if callers > 0 {
					p.Facts = append(p.Facts, "called from "+Count(callers, "place")+someInferred(inferred, callers))
				}
				f.callers[p.Key] = callers
				f.routes = append(f.routes, f.add(p))
			case "server_action":
				p := e.place(KindRoute)
				p.Word = "server action"
				if e.Action != nil {
					p.Name = *e.Action
				}
				f.callers[p.Key] = e.CallerCount
				f.routes = append(f.routes, f.add(p))
			case "tauri_ipc":
				if e.TestOnly {
					continue
				}
				p := e.place(KindCommand)
				p.Word = "Tauri command"
				if e.Framework != nil && *e.Framework == "electron" {
					p.Word = "Electron channel"
				}
				if e.Command != nil {
					p.Name = *e.Command
				}
				f.commands = append(f.commands, f.add(p))
			case "cli":
				p := e.place(KindCommand)
				p.Word = "command"
				if parts := commandPath(e); parts != "" {
					p.Name = parts
				}
				f.commands = append(f.commands, f.add(p))
			case "mcp":
				p := e.place(KindCommand)
				p.Word = "MCP tool"
				if e.Tool != nil {
					p.Name = *e.Tool
				}
				f.commands = append(f.commands, f.add(p))
			}
		}
	}
	f.orderRoutes()
	return nil
}

// commandPath is a command as a user types it: the program and the words
// after it.
func commandPath(e endpoint) string {
	var words []string
	if e.Program != nil {
		words = append(words, *e.Program)
	}
	list, _ := e.Path.([]any)
	for _, w := range list {
		if s, ok := w.(string); ok {
			words = append(words, s)
		}
	}
	return strings.Join(words, " ")
}

// orderRoutes puts the routes with the most linked callers first, then one
// per start of a path that is not among them yet, then the rest: a reader
// sees what the web page uses and every area of the API.
func (f *facts) orderRoutes() {
	slices.SortStableFunc(f.routes, func(a, b string) int {
		return cmp.Or(cmp.Compare(f.callers[b], f.callers[a]), f.compareRoutes(a, b), cmp.Compare(a, b))
	})
	seen := map[string]bool{}
	var first, starts, rest []string
	for _, k := range f.routes {
		start := pathStart(f.places[k].Name)
		switch {
		case f.callers[k] > 0 && len(first) < maxRoutes*3/5:
			first = append(first, k)
		case !seen[start]:
			starts = append(starts, k)
		default:
			rest = append(rest, k)
			continue
		}
		seen[start] = true
	}
	f.routes = slices.Concat(first, starts, rest)
}

// routeMethods is the order of the methods among routes with as many callers:
// what creates something says more about an area than what deletes it.
var routeMethods = []string{"POST", "GET", "PUT", "PATCH"}

// compareRoutes puts a full path before one whose start or whole is not known,
// and then orders by method.
func (f *facts) compareRoutes(a, b string) int {
	rank := func(k string) (unknown, method int) {
		m, path, _ := strings.Cut(f.places[k].Name, " ")
		switch {
		case strings.HasPrefix(path, "…"):
			unknown = 1
		case !strings.HasPrefix(path, "/"):
			unknown = 2
		}
		if method = slices.Index(routeMethods, m); method < 0 {
			method = len(routeMethods)
		}
		return unknown, method
	}
	au, am := rank(a)
	bu, bm := rank(b)
	return cmp.Or(cmp.Compare(au, bu), cmp.Compare(am, bm))
}

// pathStart is the area of the API a path belongs to: its first two parts
// that are no common prefix and no parameter.
func pathStart(name string) string {
	_, path, _ := strings.Cut(name, " ")
	var parts []string
	for _, s := range strings.Split(path, "/") {
		if s == "" || s == "…" || s == "api" || len(s) < 4 && s[0] == 'v' || strings.ContainsAny(s, "{*") {
			continue
		}
		if parts = append(parts, s); len(parts) == 2 {
			break
		}
	}
	return strings.Join(parts, "/")
}

func (f *facts) readTables(ctx context.Context) error {
	var a struct {
		Sets []struct {
			TestOnly *bool `json:"test_only"`
			Tables   []struct {
				Node    contract.Node `json:"node"`
				Columns []tableColumn `json:"columns"`
			} `json:"tables"`
			ForeignKeys []struct {
				SourceTable  string  `json:"source_table"`
				SourceColumn string  `json:"source_column"`
				TargetTable  *string `json:"target_table"`
				TargetColumn string  `json:"target_column"`
			} `json:"foreign_keys"`
		} `json:"sets"`
	}
	if err := f.read(ctx, "/api/v0/schema/sets", nil, &a); err != nil {
		return err
	}
	var err error
	if f.unread, err = changes.ReadUnknownUses(ctx, f.src.Store, f.src.Repository); err != nil {
		return err
	}
	uses, inferred := map[string]map[string]bool{}, map[string]map[string]bool{}
	f.touched = map[string][]tableUse{}
	for _, kind := range []string{"reads_table", "writes_table"} {
		edges, err := f.src.Store.EdgesOfKind(ctx, f.src.Repository, kind)
		if err != nil {
			return fmt.Errorf("reading %s edges: %w", kind, err)
		}
		for _, e := range edges {
			if f.test(identityFile(e.Source)) {
				continue
			}
			f.touched[e.Source] = append(f.touched[e.Source], tableUse{table: e.Target, writes: kind == "writes_table", fact: e.Provenance == "fact"})
			into := uses
			if e.Provenance != "fact" {
				into = inferred
			}
			if into[e.Target] == nil {
				into[e.Target] = map[string]bool{}
			}
			into[e.Target][e.Source] = true
		}
	}
	names := map[string]string{}
	for _, s := range a.Sets {
		for _, t := range s.Tables {
			names[t.Node.Identity] = t.Node.Name
			for _, c := range t.Columns {
				names[c.Node.Identity] = c.Node.Name
			}
		}
	}
	f.tableNames = names
	used := map[string]int{}
	for _, s := range a.Sets {
		if s.TestOnly != nil && *s.TestOnly {
			continue
		}
		for _, t := range s.Tables {
			n := t.Node
			if state, _ := n.Attributes["state"].(string); state == "dropped" || f.test(n.File) {
				continue
			}
			p := Place{Kind: KindTable, Key: "table:" + n.Identity, Name: n.Name, File: n.File, Anchors: []Anchor{{Identity: n.Identity, Name: n.Name, File: n.File}}}
			if n.Span != nil {
				p.Line = n.Span.StartLine
			}
			// In the order of the schema, which says more than the alphabet.
			at := func(n contract.Node) (float64, int) {
				position, _ := n.Attributes["position"].(float64)
				line := 0
				if n.Span != nil {
					line = n.Span.StartLine
				}
				return position, line
			}
			slices.SortStableFunc(t.Columns, func(a, b tableColumn) int {
				ap, al := at(a.Node)
				bp, bl := at(b.Node)
				return cmp.Or(cmp.Compare(ap, bp), cmp.Compare(al, bl))
			})
			var columns []string
			for _, c := range t.Columns {
				columns = append(columns, c.Node.Name)
			}
			fact := Count(len(columns), "column")
			if len(columns) > 0 {
				fact += ": " + some(columns, 6)
			}
			p.Facts = append(p.Facts, fact)
			if keys := texts(n.Attributes["primary_key"]); len(keys) > 0 {
				p.Facts = append(p.Facts, "primary key "+and(keys))
			}
			var refs []string
			for _, k := range s.ForeignKeys {
				if k.SourceTable == n.Identity && k.TargetTable != nil && names[*k.TargetTable] != "" && names[k.SourceColumn] != "" {
					refs = append(refs, names[k.SourceColumn]+" refers to "+names[*k.TargetTable])
				}
			}
			slices.Sort(refs)
			refs = slices.Compact(refs)
			if len(refs) > 0 {
				p.Facts = append(p.Facts, some(refs, 3))
			}
			found := maps.Clone(uses[n.Identity])
			if found == nil {
				found = map[string]bool{}
			}
			certain, guessed := len(found), 0
			for id := range inferred[n.Identity] {
				if !found[id] {
					found[id] = true
					guessed++
				}
			}
			used[p.Key] = certain + guessed
			if certain+guessed > 0 {
				p.Facts = append(p.Facts, "used at "+Count(certain+guessed, "place")+someInferred(guessed, certain+guessed))
				unread := slices.DeleteFunc(f.unread.MayAlsoUse(&n, found), func(u changes.UnknownUse) bool { return f.test(identityFile(u.Owner)) })
				p.Facts = append(p.Facts, unreadUses("may be used at more places", len(unread)))
			}
			f.tables = append(f.tables, f.add(p))
			f.nodes = append(f.nodes, n)
		}
	}
	slices.SortStableFunc(f.tables, func(a, b string) int {
		return cmp.Or(cmp.Compare(used[b], used[a]), cmp.Compare(f.places[a].Name, f.places[b].Name), cmp.Compare(a, b))
	})
	return nil
}

func texts(v any) []string {
	list, _ := v.([]any)
	var out []string
	for _, x := range list {
		if s, ok := x.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

type tableColumn struct {
	Node contract.Node `json:"node"`
}

// identityFile is the file part of a node identity.
func identityFile(id string) string {
	_, rest, _ := strings.Cut(id, ":")
	file, _, _ := strings.Cut(rest, "#")
	if s, err := url.PathUnescape(file); err == nil {
		return s
	}
	return file
}

// readCode ranks the functions by the other files that call them, then by all
// calls to and from them. Only calls Graphvein read as facts count, so every
// number is true and may be low.
func (f *facts) readCode(ctx context.Context) error {
	edges, err := f.src.Store.EdgesOfKind(ctx, f.src.Repository, "calls")
	if err != nil {
		return fmt.Errorf("reading calls edges: %w", err)
	}
	type calls struct {
		files, in map[string]bool
		out       []string
	}
	by := map[string]*calls{}
	at := func(id string) *calls {
		if by[id] == nil {
			by[id] = &calls{files: map[string]bool{}, in: map[string]bool{}}
		}
		return by[id]
	}
	for _, e := range edges {
		from, to := identityFile(e.Source), identityFile(e.Target)
		if e.Provenance != "fact" || f.test(from) || f.test(to) || e.Source == e.Target {
			continue
		}
		at(e.Target).in[e.Source] = true
		if from != to {
			at(e.Target).files[from] = true
			f.shapeOf(e.Source).calls[e.Target] = true
			if folderOf(from) != folderOf(to) {
				f.shapeOf(e.Target).folders[folderOf(from)] = true
			}
		}
		if out := at(e.Source); !slices.Contains(out.out, e.Target) {
			out.out = append(out.out, e.Target)
		}
	}
	for id, c := range by {
		f.calledFrom[id] = len(c.files)
	}
	defer f.noCalls(len(by))
	f.calls = map[string][]string{}
	for id, c := range by {
		f.calls[id] = c.out
	}
	names := map[string]string{}
	for _, kind := range []string{"function", "method", "class"} {
		nodes, err := f.src.Store.Nodes(ctx, f.src.Repository, store.Query{Kind: kind})
		if err != nil {
			return fmt.Errorf("reading %s nodes: %w", kind, err)
		}
		for _, n := range nodes {
			names[n.Identity] = cmp.Or(n.QualifiedName, n.Name)
			f.nodes = append(f.nodes, n)
		}
	}
	for _, n := range f.nodes {
		if n.Kind != "function" && n.Kind != "method" || f.test(n.File) || generated(n.File) {
			continue
		}
		p := Place{Kind: KindCode, Key: "code:" + n.Identity, Word: n.Kind, Name: names[n.Identity], File: n.File, Anchors: []Anchor{{Identity: n.Identity, Name: names[n.Identity], File: n.File}}}
		if n.Span != nil {
			p.Line, p.End = n.Span.StartLine, n.Span.EndLine
		}
		if c := by[n.Identity]; c != nil {
			if len(c.files) > 0 {
				p.Facts = append(p.Facts, "called from "+Count(len(c.files), "other file"))
			}
			var out []string
			for _, id := range c.out {
				if names[id] != "" {
					out = append(out, names[id])
				}
			}
			slices.Sort(out)
			if len(out) > 0 {
				p.Facts = append(p.Facts, "calls "+some(out, 3))
			}
			f.code = append(f.code, p.Key)
		}
		p.Facts = append(p.Facts, mayUse(f.unread.By(n.Identity), len(f.touched[n.Identity]) > 0))
		f.add(p)
	}
	rank := func(k string) (int, int, int) {
		c := by[strings.TrimPrefix(k, "code:")]
		return len(c.files), len(c.in), len(c.out)
	}
	slices.SortStableFunc(f.code, func(a, b string) int {
		af, ai, ao := rank(a)
		bf, bi, bo := rank(b)
		return cmp.Or(cmp.Compare(bf, af), cmp.Compare(bi, ai), cmp.Compare(bo, ao), cmp.Compare(a, b))
	})
	return nil
}

// noCalls says that a repository with functions has no calls read as facts, so
// that an agent knows why no function is listed.
func (f *facts) noCalls(functions int) {
	if functions > 0 {
		return
	}
	in, folders := map[string]int{}, map[string]map[string]int{}
	total := 0
	for _, n := range f.nodes {
		if n.Kind == "table" || f.test(n.File) || generated(n.File) {
			continue
		}
		total++
		folder := folderOf(n.File)
		in[folder]++
		if folders[folder] == nil {
			folders[folder] = map[string]int{}
		}
		folders[folder][n.Kind]++
	}
	if total == 0 {
		return
	}
	f.notRead = append(f.notRead, f.add(Place{Kind: KindNotRead, Key: "not_read:calls", Name: "Calls between functions: Graphvein read none for certain"}))
	list := make([]string, 0, len(in))
	for folder := range in {
		list = append(list, folder)
	}
	slices.SortFunc(list, func(a, b string) int { return cmp.Or(cmp.Compare(in[b], in[a]), cmp.Compare(a, b)) })
	for _, folder := range list {
		p := Place{Kind: KindCode, Key: "folder:" + folder, Word: "folder", Name: folder}
		for _, k := range []struct{ kind, noun string }{{"class", "class"}, {"function", "function"}, {"method", "method"}} {
			if n := folders[folder][k.kind]; n > 0 {
				p.Facts = append(p.Facts, Count(n, k.noun))
			}
		}
		f.folders = append(f.folders, f.add(p))
	}
}

func (f *facts) shapeOf(id string) callShape {
	k := "code:" + id
	if f.shape[k].calls == nil {
		f.shape[k] = callShape{calls: map[string]bool{}, folders: map[string]bool{}}
	}
	return f.shape[k]
}

func (f *facts) readNotRead(ctx context.Context) error {
	var s struct {
		Found       string `json:"found"`
		ModelGroups *int   `json:"model_groups"`
		UnreadTools []struct {
			Tool string `json:"tool"`
		} `json:"unread_tools"`
	}
	if err := f.read(ctx, "/api/v0/schema/summary", nil, &s); err != nil {
		return err
	}
	switch s.Found {
	case "none":
		f.notRead = append(f.notRead, f.add(Place{Kind: KindNotRead, Key: "not_read:tables", Name: "Tables: no migration set or model that Graphvein reads was found"}))
	case "sets":
	default:
		f.notRead = append(f.notRead, f.add(Place{Kind: KindNotRead, Key: "not_read:tables", Name: "Tables: not known for this index"}))
	}
	for _, t := range s.UnreadTools {
		if t.Tool != "" {
			name, facts := "Tables of "+t.Tool, []string{"not read by Graphvein"}
			if s.ModelGroups != nil && *s.ModelGroups > 0 {
				name, facts = "Migrations of "+t.Tool, []string{"not read by Graphvein", "the tables come from the models"}
			}
			f.notRead = append(f.notRead, f.add(Place{Kind: KindNotRead, Key: "not_read:tool:" + t.Tool, Name: name, Facts: facts}))
		}
	}
	var u struct {
		Counts map[string]*int `json:"counts"`
	}
	if err := f.read(ctx, "/api/v0/unread", url.Values{"limit": {"1"}}, &u); err != nil {
		return err
	}
	for _, c := range []struct{ name, noun, says string }{
		{"files_not_read", "file", "Files that could not be read"},
		{"files_syntax_errors", "file", "Files with syntax that Graphvein can't read yet"},
		{"unplaced_routes", "route", "Routes without a full path"},
		{"dynamic_calls", "call", "Client calls with an address built at run time"},
	} {
		if n := u.Counts[c.name]; n != nil && *n > 0 {
			f.notRead = append(f.notRead, f.add(Place{Kind: KindNotRead, Key: "not_read:" + c.name, Name: c.says, Facts: []string{Count(*n, c.noun)}}))
		}
	}
	return nil
}
