package mentions

import (
	"path"
	"regexp"
	"strings"
)

// Reason says why a mention leads to nothing.
type Reason string

// The reasons.
const (
	FileMissing    Reason = "file_missing"
	FileSeveral    Reason = "file_several"
	RouteMissing   Reason = "route_missing"
	RouteSeveral   Reason = "route_several"
	ServiceSeveral Reason = "service_several"
)

// ReasonTexts are the sentences shown to users, one per reason.
var ReasonTexts = map[Reason]string{
	FileMissing:    "No file at this path. It may be planned, generated or an example.",
	FileSeveral:    "Several files match this path.",
	RouteMissing:   "Graphvein found no route with this method and path.",
	RouteSeveral:   "Several routes have this method and path.",
	ServiceSeveral: "Several services have this name.",
}

// Row names one row of docs/contract/claims/mentions.md and its test. The
// rows DR-N1 to DR-N7 stand in the contract of decision records.
type Row struct{ ID, Topic, Test string }

// Rows are the rows of the document, in its order.
var Rows = []Row{
	{"MN-1", "table", "TestTables"},
	{"MN-2", "function, class or command", "TestSymbols"},
	{"MN-D", "everything else", "TestDefault"},
}

// Route is a route of the index that a document can name. Path is complete:
// a route whose prefix is not known is not passed.
type Route struct{ Identity, Method, Path string }

// Service is a service of the index: its name and the folder it is built
// from ("" when not known).
type Service struct{ Identity, Name, Folder string }

// Named is a table, function, class or command: the names it can be called
// by.
type Named struct {
	Identity string
	Names    []string
}

// Records tells which files are decision records, whose mentions have a kind
// of their own.
type Records interface {
	// RecordAt is the record a link in the file from leads to, or "".
	RecordAt(from, target string) string
	IsRecord(path string) bool
	// RecordNamed is the only record with this file name, without its
	// extension, when the name starts with a number or a date; else "".
	RecordNamed(name string) string
	// Near is the folder above the record folder of the record at from.
	Near(from string) string
}

// Input is what a document can name.
type Input struct {
	Files []string
	// Skipped are the paths the scanner saw but did not read: they are not
	// reported as missing.
	Skipped  []string
	Routes   []Route
	Services []Service
	// Tables and Symbols are read by the rows MN-1 and MN-2 only; decision
	// records leave them empty.
	Tables, Symbols []Named
	// Records may be nil.
	Records Records
}

// Names finds files, routes, services, tables and functions by name.
type Names struct {
	records         Records
	files           map[string]bool
	byBase          map[string][]string
	skipped         map[string]bool
	dirs, dirNames  map[string]bool    // every folder with a file, and their names
	routes          map[string][]Route // by path pattern
	services        map[string][]Service
	folders         map[string][]Service
	tables, symbols map[string][]string
}

// New prepares the names of a repository.
func New(in Input) *Names {
	x := &Names{records: in.Records, files: map[string]bool{}, byBase: map[string][]string{}, skipped: map[string]bool{}, dirs: map[string]bool{}, dirNames: map[string]bool{},
		routes: map[string][]Route{}, services: map[string][]Service{}, folders: map[string][]Service{}, tables: named(in.Tables), symbols: named(in.Symbols)}
	for _, p := range in.Files {
		x.files[p] = true
		x.byBase[path.Base(p)] = append(x.byBase[path.Base(p)], p)
		for dir := path.Dir(p); dir != "." && !x.dirs[dir]; dir = path.Dir(dir) {
			x.dirs[dir], x.dirNames[path.Base(dir)] = true, true
		}
	}
	for _, s := range in.Skipped {
		x.skipped[strings.TrimSuffix(s, "/")] = true
	}
	for _, r := range in.Routes {
		p := routePattern(r.Path)
		x.routes[p] = append(x.routes[p], r)
	}
	for _, s := range in.Services {
		x.services[s.Name] = append(x.services[s.Name], s)
		if s.Folder != "" && s.Folder != "." {
			x.folders[s.Folder] = append(x.folders[s.Folder], s)
		}
	}
	return x
}

func named(list []Named) map[string][]string {
	out := map[string][]string{}
	for _, n := range list {
		seen := map[string]bool{}
		for _, name := range n.Names {
			if name != "" && !seen[name] {
				seen[name] = true
				out[name] = append(out[name], n.Identity)
			}
		}
	}
	return out
}

func (x *Names) recordAt(from, target string) string {
	if x.records == nil {
		return ""
	}
	return x.records.RecordAt(from, target)
}

func (x *Names) isRecord(p string) bool { return x.records != nil && x.records.IsRecord(p) }

// near is the folder whose folders a plain name in the document may mean.
func (x *Names) near(from string) string {
	if x.isRecord(from) {
		return x.records.Near(from)
	}
	return path.Dir(from)
}

// inner is a capital after a small letter: a name of code, not a word.
var inner = regexp.MustCompile(`\p{Ll}\p{Lu}`)

// byItsName reads a table (MN-1), else a function, class or command (MN-2). A
// word that is also ordinary English names no function: its form has to show
// that it is one.
func (x *Names) byItsName(name string) *Mention {
	if ids := x.tables[name]; len(ids) == 1 {
		return byName("table", name, AssumptionTable, "MN-1", ids[0])
	}
	bare := strings.TrimSuffix(name, "()")
	if bare == name && !strings.ContainsAny(name, "._") && !inner.MatchString(name) {
		return nil
	}
	if ids := x.symbols[bare]; len(ids) == 1 {
		return byName("symbol", name, AssumptionSymbol, "MN-2", ids[0])
	}
	return nil
}
